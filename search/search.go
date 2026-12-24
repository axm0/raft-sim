// Package search spends a CPU budget running harness binaries over many seeds.
package search

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"raftsim/build"
)

// Bug is one entry of bugs.json.
type Bug struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Set    string `json:"set"` // tuned or heldout
	Before string `json:"before"`
	After  string `json:"after"`
}

// Rev is the version for one side. Side "control" is the version before the
// fix, run again on seeds of its own.
func (b Bug) Rev(side string) string {
	if side == "after" {
		return b.After
	}
	return b.Before
}

// Load reads bugs.json and keeps the entries of one set, or the ones named.
func Load(root, set string) ([]Bug, error) {
	data, err := os.ReadFile(filepath.Join(root, "bugs.json"))
	if err != nil {
		return nil, err
	}
	var all, out []Bug
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, err
	}
	names := strings.Split(set, ",")
	for _, b := range all {
		if b.Set == set || slices.Contains(names, b.ID) {
			out = append(out, b)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no bugs match %q", set)
	}
	return out, nil
}

// Seed is one line of harness output, plus the CPU time used up to it in its
// repetition.
type Seed struct {
	Seed      uint64 `json:"seed"`
	Violation *struct {
		Kind   string `json:"kind"`
		Detail string `json:"detail"`
	} `json:"violation,omitempty"`
	Tags  []string `json:"tags"`
	Hash  string   `json:"hash,omitempty"`
	CPUMS float64  `json:"cpu_ms"`
	Lost  string   `json:"lost,omitempty"` // the process died or hung on this seed
}

// Signature identifies a failure across versions, or is "".
func (s Seed) Signature() string {
	if s.Violation == nil {
		return ""
	}
	return strings.TrimSuffix(s.Violation.Kind+": "+s.Violation.Detail, ": ")
}

// Job is one repetition of one bug on one side with one tool.
type Job struct {
	Bug  Bug
	Side string
	Tool build.Mode
	Rep  int
}

func (j Job) Path(dir string) string {
	return filepath.Join(dir, fmt.Sprintf("%s-%s-%s-%d.jsonl.gz", j.Bug.ID, j.Side, j.Tool, j.Rep))
}

// firstSeed gives every repetition seeds of its own. Both sides of a bug share
// them, except the control.
func (j Job) firstSeed() uint64 {
	n := uint64(j.Rep)
	if j.Side == "control" {
		n += 50
	}
	return n*1_000_000 + 1
}

// Config fixes the budget.
type Config struct {
	Root       string
	Dir        string
	Budget     time.Duration // CPU time per job
	Workers    int
	NativeProc int // GOMAXPROCS for the baseline
}

const (
	batch   = 40              // seeds per process, which bounds memory
	timeout = 5 * time.Minute // wall-clock limit per process, ample on a busy machine
)

// Run does every job whose result file does not exist yet.
func Run(cfg Config, jobs []Job) error {
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return err
	}
	b := build.Builder{Root: cfg.Root}
	bins := map[string]string{}
	for _, j := range jobs {
		key := j.Bug.Rev(j.Side) + string(j.Tool)
		if _, ok := bins[key]; ok {
			continue
		}
		bin, err := b.Build(j.Bug.Rev(j.Side), j.Tool)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s %s %s does not build: %v\n", j.Bug.ID, j.Side, j.Tool, err)
		}
		bins[key] = bin
	}
	queue := make(chan Job)
	var wg sync.WaitGroup
	for range cfg.Workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range queue {
				bin := bins[j.Bug.Rev(j.Side)+string(j.Tool)]
				if bin == "" {
					continue
				}
				n, bad, err := one(cfg, j, bin)
				fmt.Printf("%s %s %s rep %d: %d seeds, %d failing, err %v\n", j.Bug.ID, j.Side, j.Tool, j.Rep, n, bad, err)
			}
		}()
	}
	for _, j := range jobs {
		if _, err := os.Stat(j.Path(cfg.Dir)); err != nil {
			queue <- j
		}
	}
	close(queue)
	wg.Wait()
	return nil
}

func one(cfg Config, j Job, bin string) (seeds, failing int, err error) {
	tmp := j.Path(cfg.Dir) + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	z := gzip.NewWriter(f)
	enc := json.NewEncoder(z)
	procs := 1
	if j.Tool == build.Native {
		procs = cfg.NativeProc
	}
	var used time.Duration
	for next := j.firstSeed(); used < cfg.Budget; {
		out, cpu, fault := Exec(bin, next, batch, procs)
		for _, s := range out {
			s.CPUMS += float64(used.Milliseconds())
			if s.CPUMS > float64(cfg.Budget.Milliseconds()) {
				break
			}
			seeds++
			if s.Violation != nil {
				failing++
			}
			if err := enc.Encode(s); err != nil {
				return seeds, failing, err
			}
		}
		used += cpu
		next += uint64(len(out))
		if fault != "" {
			enc.Encode(Seed{Seed: next, CPUMS: float64(used.Milliseconds()), Lost: fault})
			next++
		}
	}
	if err := z.Close(); err != nil {
		return seeds, failing, err
	}
	return seeds, failing, os.Rename(tmp, j.Path(cfg.Dir))
}

// Exec runs count seeds in one process. fault says why it ended early, if so.
func Exec(bin string, from uint64, count, procs int) (out []Seed, cpu time.Duration, fault string) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "-from", fmt.Sprint(from), "-count", fmt.Sprint(count))
	// Fewer garbage collections save about 15% of the CPU time of either tool.
	cmd.Env = append(os.Environ(), "GOGC=400", fmt.Sprintf("GOMAXPROCS=%d", procs))
	var errText strings.Builder
	cmd.Stderr = &errText
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, 0, err.Error()
	}
	if err := cmd.Start(); err != nil {
		return nil, 0, err.Error()
	}
	sc := bufio.NewScanner(pipe)
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		var s Seed
		if json.Unmarshal(sc.Bytes(), &s) == nil {
			out = append(out, s)
		}
	}
	err = cmd.Wait()
	cpu = cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()
	if ctx.Err() != nil {
		return out, cpu, "hang"
	}
	if err != nil {
		line, _, _ := strings.Cut(errText.String(), "\n")
		return out, cpu, line
	}
	return out, cpu, ""
}

// Read loads a job's result file.
func Read(dir string, j Job) ([]Seed, error) {
	f, err := os.Open(j.Path(dir))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(z)
	var out []Seed
	for dec.More() {
		var s Seed
		if err := dec.Decode(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
