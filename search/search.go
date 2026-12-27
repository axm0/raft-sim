// Package search spends a CPU budget running harness binaries over many seeds.
package search

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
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
	Set    string `json:"set"`    // tuned or heldout
	Hinted bool   `json:"hinted"` // part of the harness goes straight to it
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
	Root    string
	Dir     string
	Seeds   int // per job
	Workers int // processes at a time, one core each
}

const (
	// maxWorkers leaves most of a laptop to other work.
	maxWorkers = 5
	batch      = 40              // seeds per process, which bounds memory
	timeout    = 5 * time.Minute // wall-clock limit per process, ample on a busy machine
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
	for range min(cfg.Workers, maxWorkers) {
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
	var used time.Duration
	for next, end := j.firstSeed(), j.firstSeed()+uint64(cfg.Seeds); next < end; {
		n := min(batch, int(end-next))
		out, cpu, fault := Exec(bin, next, n)
		if fault == hang && len(out) < n {
			// The machine may just be busy. Give the seed a process of its own.
			var more []Seed
			var extra time.Duration
			more, extra, fault = Exec(bin, next+uint64(len(out)), 1)
			for _, s := range more {
				s.CPUMS += float64(cpu.Milliseconds())
				out = append(out, s)
			}
			cpu += extra
		}
		for _, s := range out {
			s.CPUMS += float64(used.Milliseconds())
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

const hang = "hang"

// Exec runs count seeds in one process, on one core and at low priority. fault
// says why it ended early, if so.
func Exec(bin string, from uint64, count int) (out []Seed, cpu time.Duration, fault string) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "nice", "-n", "10", bin, "-from", fmt.Sprint(from), "-count", fmt.Sprint(count))
	// Fewer garbage collections save about 15% of the CPU time of either tool.
	cmd.Env = append(os.Environ(), "GOGC=400", "GOMAXPROCS=1")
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
		return out, cpu, hang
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
	for {
		var s Seed
		// Read through the gzip footer so a truncated archive cannot score.
		err := dec.Decode(&s)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}
