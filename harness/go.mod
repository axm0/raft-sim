// Keeps this folder out of "go test ./...". It compiles only against a chosen version of raft:
// build/ copies it next to that version and replaces this file.
module raftharness

go 1.26
