// Command raftsim builds, searches, replays and reports.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"raftsim/build"
	"raftsim/search"
)

const usage = `usage: raftsim <command> [flags]

  build   compile the harness for one version of hashicorp/raft
  search  run a set of bugs and save every seed's result
  report  judge saved results
  pairs   compare simulator signatures by matching seed across revisions
  replay  run one seed again, with its events
  verify  run the seeds behind the report again and compare trace hashes
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "raftsim:", err)
		os.Exit(1)
	}
}

func run(cmd string, args []string) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	set := fs.String("set", "tuned", "tuned, heldout, or bug ids separated by commas")
	rev := fs.String("rev", "", "hashicorp/raft revision, instead of a bug")
	side := fs.String("side", "before", "before or after the fix")
	tool := fs.String("tool", "sim", "sim (the simulator) or native (the baseline)")
	seed := fs.Uint64("seed", 1, "seed to replay")
	logs := fs.Bool("log", false, "include raft's own log")
	out := fs.String("out", "results/tuned", "directory for results")
	seeds := fs.Int("seeds", 500, "seeds per repetition")
	reps := fs.Int("reps", 5, "repetitions")
	workers := fs.Int("workers", 5, "processes at a time, at most 5")
	control := fs.Bool("control", false, "compare the version before the fix with itself")
	fs.Parse(args)
	b := build.Builder{Root: root}
	dir := *out
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}

	switch cmd {
	case "build":
		bin, err := b.Build(*rev, build.Mode(*tool))
		if err == nil {
			fmt.Println(bin)
		}
		return err
	case "search":
		bugs, err := search.Load(root, *set)
		if err != nil {
			return err
		}
		sides := []string{"before", "after"}
		if *control {
			sides = []string{"control"}
		}
		var jobs []search.Job
		for _, bug := range bugs {
			for r := range *reps {
				for _, s := range sides {
					for _, t := range strings.Split(*tool, ",") {
						jobs = append(jobs, search.Job{Bug: bug, Side: s, Tool: build.Mode(t), Rep: r})
					}
				}
			}
		}
		return search.Run(search.Config{Root: root, Dir: dir, Seeds: *seeds, Workers: *workers}, jobs)
	case "report", "verify":
		bugs, err := search.Load(root, *set)
		if err != nil {
			return err
		}
		other := "after"
		if *control {
			other = "control"
		}
		if cmd == "verify" {
			return verify(b, dir, bugs, *reps)
		}
		return report(dir, bugs, strings.Split(*tool, ","), other, *reps)
	case "pairs":
		bugs, err := search.Load(root, *set)
		if err != nil {
			return err
		}
		return pairs(dir, bugs, *reps)
	case "replay":
		if *rev == "" {
			bugs, err := search.Load(root, *set)
			if err != nil {
				return err
			}
			*rev = bugs[0].Rev(*side)
		}
		bin, err := b.Build(*rev, build.Sim)
		if err != nil {
			return err
		}
		c := exec.Command(bin, "-from", fmt.Sprint(*seed), "-events", fmt.Sprintf("-log=%v", *logs))
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		return c.Run()
	}
	fmt.Fprint(os.Stderr, usage)
	return fmt.Errorf("unknown command %q", cmd)
}
