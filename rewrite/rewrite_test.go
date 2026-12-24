package rewrite

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// program uses every construct the rewriter changes and prints one line. It
// must print the same line before and after rewriting.
const program = `package main

import (
	"fmt"
	"sync"
	"time"
)

type token struct{}

func square(in <-chan int, out chan<- int, wg *sync.WaitGroup) {
	defer wg.Done()
	for v := range in {
		out <- v * v
	}
}

func body() string {
	in, out := make(chan int), make(chan int, 4)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go square(in, out, &wg)
	}
	go func() {
		defer close(out)
		for i := 1; i <= 5; i++ {
			in <- i
		}
		close(in)
		wg.Wait()
	}()
	sum := 0
	for v := range out {
		sum += v
	}
	stop, n := make(chan token), 0
	time.AfterFunc(35*time.Millisecond, func() { close(stop) })
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
loop:
	for {
		select {
		case <-tick.C:
			n++
		case _, ok := <-stop:
			if ok {
				panic("closed channel gave a value")
			}
			break loop
		}
	}
	var none chan int
	select {
	case v := <-none:
		sum += v
	default:
		sum += 100
	}
	keys := 0
	pairs := map[int]int{1: 2, 3: 4}
	for k, v := range pairs {
		keys += k * v
	}
	return fmt.Sprint(sum, n, keys, len(out), cap(out))
}
`

func goRun(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod", "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProgramKeepsItsMeaning(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mod := "module prog\n\ngo 1.26\n"
	write(t, dir, "go.mod", mod)
	write(t, dir, "body.go", program)
	write(t, dir, "main.go", "package main\n\nfunc main() { println(body()) }\n")
	want := goRun(t, dir)
	if want != "155 3 14 0 4" {
		t.Fatalf("the program itself printed %q", want)
	}

	os.Remove(filepath.Join(dir, "main.go"))
	write(t, dir, "stub.go", "package main\n\nfunc main() { body() }\n")
	if err := Dir(dir, Options{}); err != nil {
		t.Fatal(err)
	}
	src, _ := os.ReadFile(filepath.Join(dir, "body.go"))
	for _, left := range []string{"go func", "select {", "chan ", "<-"} {
		if strings.Contains(string(src), left) {
			t.Errorf("rewritten source still has %q", left)
		}
	}
	write(t, dir, "go.mod", mod+"\nrequire raftsim v0.0.0\n\nreplace raftsim => "+strconv.Quote(root)+"\n")
	write(t, dir, "stub.go", `package main

import "raftsim/detrt"

func main() {
	var first string
	for seed := range uint64(50) {
		r := detrt.Run(detrt.Options{Seed: seed, SwitchEvery: 3}, func() {
			if got := body(); first == "" {
				first = got
			} else if got != first {
				panic(got)
			}
		})
		if r.Deadlock {
			panic("deadlock")
		}
	}
	println(first)
}
`)
	if got := goRun(t, dir); got != want {
		t.Errorf("printed %q after rewriting, %q before", got, want)
	}
}
