package main

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

func TestSystemManagerParity(t *testing.T) {
	expected, err := os.ReadFile("acceptance/systemd-262.2.out")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("acceptance/parity.sh", "candidate", build(t, runtime.GOARCH))
	cmd.Env = append(os.Environ(), "OMA_PARITY_EXTENDED=1")
	cmd.Stderr = os.Stderr
	got, err := cmd.Output()
	if err != nil || string(got) != string(expected) {
		t.Fatalf("candidate %v\n%s\nsystemd 262.2\n%s", err, got, expected)
	}
}
