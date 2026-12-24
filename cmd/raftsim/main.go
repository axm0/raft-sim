// Command raftsim builds and runs the simulator.
package main

import (
	"fmt"
	"os"

	"raftsim/build"
)

func main() {
	root, _ := os.Getwd()
	bin, err := build.Builder{Root: root}.Build(os.Args[1], build.Mode(os.Args[2]))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(bin)
}
