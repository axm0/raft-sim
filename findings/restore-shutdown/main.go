// Shutdown during a user Restore crashes the process. This uses unmodified
// hashicorp/raft and no simulator: one server, a state machine whose Restore
// takes a second, and a Shutdown half a second in.
package main

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/hashicorp/raft"
)

type slow struct{}

func (slow) Apply(*raft.Log) any                 { return nil }
func (slow) Snapshot() (raft.FSMSnapshot, error) { return nil, fmt.Errorf("not used") }
func (slow) Restore(r io.ReadCloser) error       { time.Sleep(time.Second); return r.Close() }

func main() {
	conf := raft.DefaultConfig()
	conf.LocalID = "a"
	conf.LogOutput = io.Discard
	store, snaps := raft.NewInmemStore(), raft.NewInmemSnapshotStore()
	addr, trans := raft.NewInmemTransport("a")
	r, err := raft.NewRaft(conf, slow{}, store, store, snaps, trans)
	if err != nil {
		panic(err)
	}
	r.BootstrapCluster(raft.Configuration{Servers: []raft.Server{{ID: "a", Address: addr}}})
	for r.State() != raft.Leader {
		time.Sleep(10 * time.Millisecond)
	}
	go func() {
		time.Sleep(500 * time.Millisecond)
		fmt.Println("shutdown:", r.Shutdown().Error())
	}()
	fmt.Println("restore:", r.Restore(&raft.SnapshotMeta{Version: 1, Size: 1}, strings.NewReader("x"), 0))
	time.Sleep(time.Second)
}
