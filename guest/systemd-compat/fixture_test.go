package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	t              *testing.T
	root, bin, ctl string
	cmd            *exec.Cmd
	in             io.WriteCloser
	out            io.ReadCloser
	activation     string
	events         chan Event
	event          Event
	seq            int64
	hostWake       bool
	ignoreSignals  bool
}

func setup(t *testing.T) *fixture { return setupWake(t, false) }
func setupWake(t *testing.T, wake bool) *fixture {
	root, e := os.MkdirTemp("", "oma-")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if t.Failed() {
			logs, _ := filepath.Glob(root + "/var/log/oma-initd/*.log")
			for _, log := range logs {
				data, _ := os.ReadFile(log)
				t.Logf("%s: %s", filepath.Base(log), data)
			}
		}
		os.RemoveAll(root)
	})
	f := &fixture{root: root, t: t, bin: build(t, runtime.GOARCH), ctl: root + "/systemctl", hostWake: wake}
	if e = os.Symlink(f.bin, f.ctl); e != nil {
		t.Fatal(e)
	}
	t.Setenv("OMA_ROOT", root)
	t.Setenv("ANDROID_HOST_SECRET", "not-for-child")
	t.Cleanup(func() {
		if f.cmd != nil {
			f.end("shutdown")
		}
	})
	f.launch("finite", "1")
	return f
}
func (f *fixture) launch(mode, boot string) {
	cmd := exec.Command(f.bin, "--mode="+mode, "--boot-id="+boot, fmt.Sprintf("--host-wake=%t", f.hostWake))
	if f.activation != "" {
		cmd.Args = append(cmd.Args, "--activation-id="+f.activation)
	}
	if f.ignoreSignals {
		cmd = exec.Command("/usr/bin/env", append([]string{"--ignore-signal=HUP,INT,PIPE", f.bin}, cmd.Args[1:]...)...)
	}
	cmd.Stderr = os.Stderr
	p, e := cmd.StdoutPipe()
	f.out = p
	if e != nil {
		f.t.Fatal(e)
	}
	f.in, e = cmd.StdinPipe()
	if e != nil {
		f.t.Fatal(e)
	}
	if e = cmd.Start(); e != nil {
		f.t.Fatal(e)
	}
	f.cmd = cmd
	f.events = make(chan Event, 512)
	go func(events chan Event) {
		defer close(events)
		scanner := bufio.NewScanner(p)
		for scanner.Scan() {
			var ev Event
			if e := json.Unmarshal(scanner.Bytes(), &ev); e != nil {
				return
			}
			events <- ev
		}
	}(f.events)
	f.event = Event{}
	f.read()
}
func (f *fixture) read() {
	f.t.Helper()
	select {
	case ev, ok := <-f.events:
		if !ok || ev.V != 1 || ev.Generation == "" || ev.Revision <= f.event.Revision || f.event.Generation != "" && ev.Generation != f.event.Generation || !f.hostWake && ev.Wake != nil {
			f.t.Fatalf("invalid event %+v after %+v", ev, f.event)
		}
		f.event = ev
	case <-time.After(12 * time.Second):
		f.t.Fatal("event timeout", f.event)
	}
}
func (f *fixture) send(action, mode string) {
	f.t.Helper()
	f.seq++
	e := json.NewEncoder(f.in).Encode(Request{V: 1, Generation: f.event.Generation, Action: action, ID: f.seq, Mode: mode})
	if e != nil {
		f.t.Fatal(e)
	}
	if action == "shutdown" || action == "sleep" {
		return
	}
	for f.event.Ack != f.seq {
		f.read()
	}
}
func (f *fixture) end(action string) {
	f.t.Helper()
	if action == "kill" {
		f.cmd.Process.Kill()
	} else {
		f.send(action, "")
	}
	e := f.cmd.Wait()
	f.cmd = nil
	f.in.Close()
	if action != "kill" && e != nil {
		f.t.Fatal(e)
	}
}
func (f *fixture) write(path, s string) {
	f.t.Helper()
	path = f.root + "/" + path
	if e := os.MkdirAll(filepath.Dir(path), 0755); e != nil {
		f.t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte(strings.ReplaceAll(s, "@ROOT@", f.root)), 0644); e != nil {
		f.t.Fatal(e)
	}
}
func (f *fixture) unit(n, s string)     { f.write(etc+"/"+n, s) }
func (f *fixture) file(n string) string { b, _ := os.ReadFile(f.root + "/" + n); return string(b) }
func run(name string, args ...string) (int, string) {
	cmd := exec.Command(name, args...)
	b, e := cmd.CombinedOutput()
	if e == nil {
		return 0, string(b)
	}
	if cmd.ProcessState == nil {
		return -1, e.Error()
	}
	return cmd.ProcessState.ExitCode(), string(b)
}
func (f *fixture) ctlRun(code int, args ...string) string {
	f.t.Helper()
	got, s := run(f.ctl, args...)
	if got != code {
		f.t.Fatalf("%s: expected %d got %d: %s", args, code, got, s)
	}
	return s
}
func has(t *testing.T, s string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(s, p) {
			t.Fatalf("missing %q in %q", p, s)
		}
	}
}
func wait(t *testing.T, cond func() bool) {
	t.Helper()
	until := time.Now().Add(12 * time.Second)
	for !cond() {
		if time.Now().After(until) {
			t.Fatal("condition timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func (f *fixture) marker(n, want string) {
	f.t.Helper()
	wait(f.t, func() bool { return f.file(n) == want })
}
func (f *fixture) status(n, part string) string {
	f.t.Helper()
	var out string
	wait(f.t, func() bool {
		_, out = run(f.ctl, "status", n)
		return strings.Contains(strings.Split(out, "\n")[0], part)
	})
	return out
}
func (f *fixture) oneshot(n, cmd string) {
	f.unit(n+".service", fmt.Sprintf("[Service]\nType=oneshot\nExecStart=/bin/sh -c \"%s\"\n", cmd))
}
