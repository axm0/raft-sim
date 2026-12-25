// Package build compiles the test harness against one commit of hashicorp/raft.
//
// The raft source is fetched, never vendored. A simulated build rewrites both
// raft and the harness onto detrt; a native build leaves scheduling to Go.
package build

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"raftsim/rewrite"
)

const upstream = "https://github.com/hashicorp/raft.git"

// Mode selects who controls goroutine scheduling.
type Mode string

const (
	Sim    Mode = "sim"
	Native Mode = "native"
)

// Builder compiles the harness in the project directory Root, which contains
// harness/ and detrt/.
type Builder struct {
	Root string
	// Plant, when set, replaces the first string by the second in raft.go. Tests
	// use it to check that the checkers notice a known bug.
	Plant [2]string
}

func run(dir string, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off", "GOTOOLCHAIN=local", "GOMAXPROCS=1")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %v\n%s", name, strings.Join(args, " "), err, errb.String())
	}
	return out.String(), nil
}

func (b Builder) work() string { return filepath.Join(b.Root, ".work") }

func (b Builder) git(args ...string) (string, error) {
	repo := filepath.Join(b.work(), "raft.git")
	if _, err := os.Stat(repo); err != nil {
		if _, err := run(b.Root, "git", "clone", "-q", "--bare", upstream, repo); err != nil {
			return "", err
		}
	}
	return run(repo, "git", args...)
}

// Resolve turns any git revision into a full commit id. It downloads a commit
// that the clone lacks. The fixes for 695, 696 and 697 always need that, since
// they are only in pull requests. Asking for the commit and not for the pull
// request still works when the pull request has changed.
func (b Builder) Resolve(rev string) (string, error) {
	out, err := b.git("rev-parse", "--verify", "-q", rev+"^{commit}")
	if err != nil {
		if _, err := b.git("fetch", "-q", upstream, rev); err != nil {
			return "", fmt.Errorf("cannot find raft commit %s: %w", rev, err)
		}
		out, err = b.git("rev-parse", "--verify", rev+"^{commit}")
	}
	return strings.TrimSpace(out), err
}

// fingerprint identifies the harness and runtime sources, so that a stale
// binary is never reused.
func (b Builder) fingerprint() (string, error) {
	h := sha256.New()
	for _, dir := range []string{"harness", "rt", "nrt", "detrt", "rewrite", "build", "patches"} {
		err := filepath.WalkDir(filepath.Join(b.Root, dir), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(p, "_test.go") {
				if os.IsNotExist(err) {
					return nil
				}
				return err
			}
			data, err := os.ReadFile(p)
			fmt.Fprintf(h, "%s %d\n", d.Name(), len(data))
			h.Write(data)
			return err
		})
		if err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))[:10], nil
}

var goDirective = regexp.MustCompile(`(?m)^go (\d+)\.(\d+).*$`)

// Build returns the path of the harness binary for rev, compiling it if needed.
func (b Builder) Build(rev string, mode Mode) (string, error) {
	commit, err := b.Resolve(rev)
	if err != nil {
		return "", err
	}
	print, err := b.fingerprint()
	if err != nil {
		return "", err
	}
	name := fmt.Sprintf("%s-%s-%s", commit[:10], mode, print)
	if b.Plant[0] != "" {
		name += fmt.Sprintf("-%x", sha256.Sum256([]byte(b.Plant[0]+b.Plant[1])))[:7]
	}
	bin := filepath.Join(b.Root, "bin", name)
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	dir := filepath.Join(b.work(), name)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	raft, main := filepath.Join(dir, "raft"), filepath.Join(dir, "main")
	if err := b.checkout(commit, raft); err != nil {
		return "", err
	}
	if b.Plant[0] != "" {
		if err := b.plant(filepath.Join(raft, "raft.go")); err != nil {
			return "", err
		}
	}
	if err := os.CopyFS(main, os.DirFS(filepath.Join(b.Root, "harness"))); err != nil {
		return "", err
	}
	for _, f := range glob(main, "*_test.go") {
		os.Remove(f)
	}
	mod := fmt.Sprintf("module raftharness\n\ngo 1.26\n\nrequire (\n\tgithub.com/hashicorp/raft v0.0.0\n\traftsim v0.0.0\n)\n\nreplace github.com/hashicorp/raft => ../raft\n\nreplace raftsim => %q\n", b.Root)
	if err := os.WriteFile(filepath.Join(main, "go.mod"), []byte(mod), 0o644); err != nil {
		return "", err
	}
	if err := writeFeatures(raft, main); err != nil {
		return "", err
	}
	tags := string(mode) + apiTag(raft)
	for _, d := range []string{raft, main} {
		if _, err := run(d, "go", "mod", "tidy", "-e"); err != nil {
			return "", err
		}
	}
	if mode == Sim {
		if err := rewrite.Dir(main, rewrite.Options{Harness: true, Tags: tags}); err != nil {
			return "", err
		}
		if err := rewrite.Dir(raft, rewrite.Options{Tags: tags}); err != nil {
			return "", err
		}
	} else if err := rewrite.Dir(raft, rewrite.Options{GoOnly: "raftsim/nrt", Tags: tags}); err != nil {
		return "", err
	}
	if _, err := run(raft, "go", "mod", "edit", "-require=raftsim@v0.0.0", "-replace=raftsim="+b.Root); err != nil {
		return "", err
	}
	if _, err := run(main, "go", "build", "-tags="+tags, "-o", bin, "."); err != nil {
		return "", err
	}
	return bin, nil
}

func (b Builder) plant(path string) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Contains(src, []byte(b.Plant[0])) {
		return fmt.Errorf("nothing to replace in %s", path)
	}
	return os.WriteFile(path, bytes.Replace(src, []byte(b.Plant[0]), []byte(b.Plant[1]), 1), 0o644)
}

// optional lists parts of raft's API that came later. The harness uses one
// only when the version under test declares it.
var optional = []string{"MonotonicLogStore", "LeadershipTransfer"}

func writeFeatures(raft, main string) error {
	var src []byte
	for _, f := range glob(raft, "*.go") {
		b, err := os.ReadFile(f)
		if err != nil {
			return err
		}
		src = append(src, b...)
	}
	out := "package main\n\nvar features = map[string]bool{\n"
	for _, name := range optional {
		out += fmt.Sprintf("\t%q: %v,\n", name, bytes.Contains(src, []byte(name)))
	}
	return os.WriteFile(filepath.Join(main, "features.go"), []byte(out+"}\n"), 0o644)
}

// apiTag returns the build tag for the part of the harness that fits this
// version's API.
func apiTag(raft string) string {
	if _, err := os.Stat(filepath.Join(raft, "configuration.go")); err != nil {
		return ",raftv0" // before server IDs
	}
	src, _ := os.ReadFile(filepath.Join(raft, "transport.go"))
	if bytes.Contains(src, []byte("AppendEntriesPipeline(target ServerAddress)")) {
		return ",raftaddr"
	}
	return ""
}

func glob(dir, pattern string) []string {
	m, _ := filepath.Glob(filepath.Join(dir, pattern))
	return m
}

// checkout exports one commit and makes it a module that can be compiled today.
func (b Builder) checkout(commit, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tar := dir + ".tar"
	if _, err := b.git("archive", "-o", tar, commit); err != nil {
		return err
	}
	if _, err := run(dir, "tar", "xf", tar); err != nil {
		return err
	}
	os.Remove(tar)
	drop := append(glob(dir, "*_test.go"), glob(dir, "testing*.go")...)
	for _, sub := range []string{"bench", "fuzzy", "raft-compat", "docs", ".github", ".circleci"} {
		drop = append(drop, filepath.Join(dir, sub))
	}
	for _, f := range drop {
		if err := os.RemoveAll(f); err != nil {
			return err
		}
	}
	probe, err := os.ReadFile(filepath.Join(b.Root, "harness", "probe.go.txt"))
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "zz_probe.go"), probe, 0o644); err != nil {
		return err
	}
	path := filepath.Join(dir, "go.mod")
	mod, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		mod = []byte("module github.com/hashicorp/raft\n\ngo 1.21\n\nrequire (\n" +
			"\tgithub.com/armon/go-metrics v0.0.0-20190430140413-ec5e00d3c878\n" +
			"\tgithub.com/hashicorp/go-msgpack v0.5.5\n)\n")
	} else if err != nil {
		return err
	}
	// Generated calls need Go 1.21. Later versions change loop variables, so
	// old code must not be raised further than that.
	mod = goDirective.ReplaceAllFunc(mod, func(line []byte) []byte {
		m := goDirective.FindSubmatch(line)
		if minor, _ := strconv.Atoi(string(m[2])); minor < 21 {
			return []byte("go 1.21")
		}
		return line
	})
	if !goDirective.Match(mod) {
		mod = append(mod, "\ngo 1.21\n"...)
	}
	return os.WriteFile(path, mod, 0o644)
}
