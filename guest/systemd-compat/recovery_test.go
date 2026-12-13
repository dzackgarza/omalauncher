package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestFreshActivation(t *testing.T) {
	f := setupWake(t, true)
	f.end("shutdown")
	f.activation = "first"
	f.launch("finite", "1")
	d := time.Now().Add(time.Second)
	for _, n := range []string{"cold", "saved"} {
		f.oneshot(n, "printf x >> @ROOT@/"+n)
		f.timer(n, d, fmt.Sprintf("Persistent=%t", n == "saved"))
		f.ctlRun(0, "enable", "--now", n+".timer")
	}
	f.end("sleep")
	time.Sleep(time.Until(d) + time.Millisecond)
	f.activation = "second"
	f.launch("finite", "1")
	f.idle()
	if f.file("cold") != "" || f.file("saved") != "x" {
		t.Fatal(f.file("cold"), f.file("saved"))
	}
	has(t, f.ctlRun(0, "status", "cold.timer"), "LastTriggerUSec=0")
	f.end("shutdown")
	var state saved
	if err := json.Unmarshal([]byte(f.file(intentFile)), &state); err != nil || len(state.Timers) != 0 || state.Boot != "1" || state.Activation != "second" {
		t.Fatal(f.file(intentFile))
	}
	if _, err := os.Stat(f.root + "/var/lib/systemd/timers/stamp-saved.timer"); err != nil {
		t.Fatal(err)
	}
}

func TestHostDisconnect(t *testing.T) {
	f := setupWake(t, true)
	f.oneshot("future", "true")
	f.timer("future", time.Now().Add(time.Hour), "")
	f.ctlRun(0, "start", "future.timer")
	f.unit("server.service", "[Service]\nExecStart=sleep infinity\n[Install]\nWantedBy=multi-user.target")
	f.ctlRun(0, "enable", "--now", "server")
	for _, loss := range []string{"input", "output", "stop"} {
		pid := mainPID(t, f.status("server", "SubState=running"))
		if loss == "stop" {
			f.send("shutdown", "")
		}
		if loss != "input" {
			f.out.Close()
		} else {
			f.in.Close()
		}
		cmd := f.cmd
		f.cmd = nil
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(2 * time.Second):
			cmd.Process.Signal(syscall.SIGTERM)
			<-done
			t.Fatal("manager retained ownership", loss)
		}
		if syscall.Kill(pid, 0) != syscall.ESRCH {
			t.Fatal("orphan", pid)
		}
		f.launch("finite", "1")
		f.ctlRun(3, "is-active", "server")
		if loss == "stop" {
			f.ctlRun(3, "is-active", "future.timer")
			break
		}
		f.ctlRun(0, "is-active", "future.timer")
		f.send("mode", "continuous")
	}
}

func TestSimpleTimerTransaction(t *testing.T) {
	f := setupWake(t, true)
	f.unit("daemon.service", "[Service]\nExecStart=sh -c 'printf x >> @ROOT@/starts; exec sleep infinity'")
	d := time.Now().Add(time.Second)
	f.timer("daemon", d, "OnCalendar="+at(d.Add(150*time.Millisecond))+"\nOnCalendar="+at(d.Add(300*time.Millisecond)))
	f.ctlRun(0, "start", "daemon.timer")
	f.marker("starts", "x")
	pid := mainPID(t, f.ctlRun(0, "status", "daemon"))
	time.Sleep(time.Until(d.Add(350 * time.Millisecond)))
	f.send("reconcile", "")
	if f.event.Pending != 0 || f.file("starts") != "x" || mainPID(t, f.ctlRun(0, "status", "daemon")) != pid {
		t.Fatal(f.event)
	}
	f.ctlRun(0, "stop", "daemon")
	f.marker("starts", "xx")
	f.ctlRun(0, "stop", "daemon")
	has(t, f.ctlRun(0, "status", "daemon.timer"), "SubState=elapsed")
	if f.file("starts") != "xx" {
		t.Fatal(f.file("starts"))
	}
}

func TestSessionCleanup(t *testing.T) {
	f := setup(t)
	for _, n := range []string{"alpha", "beta"} {
		f.write(n+".sh", "trap '' TERM\necho $$ > @ROOT@/"+n+"\nexec sleep 20")
		f.unit(n+".service", "[Service]\nTimeoutStopSec=150ms\nExecStart=sh -c 'setsid sh @ROOT@/"+n+".sh & wait'")
		f.ctlRun(0, "start", n)
	}
	child := func(n string) int {
		wait(t, func() bool { return f.file(n) != "" })
		pid, e := strconv.Atoi(strings.TrimSpace(f.file(n)))
		if e != nil || pid <= 1 || syscall.Kill(pid, 0) != nil {
			t.Fatal(n, pid, e)
		}
		return pid
	}
	a, b := child("alpha"), child("beta")
	f.ctlRun(0, "stop", "alpha")
	if syscall.Kill(a, 0) != syscall.ESRCH || syscall.Kill(b, 0) != nil {
		t.Error("session ownership", a, b)
	}
	has(t, f.ctlRun(3, "status", "alpha"), "MainPID=0 Result=timeout")
	f.end("kill")
	f.launch("finite", "1")
	if syscall.Kill(b, 0) != syscall.ESRCH {
		t.Fatal("survivor", b)
	}
	has(t, f.ctlRun(3, "status", "beta"), "MainPID=0 Result=interrupted")
}

func TestStopResult(t *testing.T) {
	f := setup(t)
	for _, tc := range []struct {
		name, main, stop, result string
		sig                      int
	}{
		{"error", "sleep infinity", "false", "exit-code", 15},
		{"timeout", "sh -c 'trap \"\" TERM; touch @ROOT@/ready; exec sleep infinity'", "sleep infinity", "timeout", 9},
	} {
		f.unit(tc.name+".service", "[Service]\nExecStart="+tc.main+"\nExecStop="+tc.stop+"\nTimeoutStopSec=150ms")
		f.ctlRun(0, "start", tc.name)
		if tc.sig == 9 {
			wait(t, func() bool { _, e := os.Stat(f.root + "/ready"); return e == nil })
		}
		f.ctlRun(0, "stop", tc.name)
		has(t, f.ctlRun(3, "status", tc.name), "ActiveState=failed SubState=failed MainPID=0 Result="+tc.result+" ExecMainCode=2 ExecMainStatus="+strconv.Itoa(tc.sig)+" ")
	}
}

func TestTimerTimeChange(t *testing.T) {
	now := time.Date(2026, 1, 1, 19, 0, 0, 0, time.UTC)
	u := Unit{sub: "waiting", config: &Config{cal: []string{"*-*-* *:00/15:00 UTC"}}, anchor: now.AddDate(0, 0, 3).UnixMicro()}
	check := func(at time.Time, last, next int64) {
		t.Helper()
		if err := u.timeChange(at.UnixMicro()); err != nil || u.last != last || u.next != next {
			t.Fatal(err, u.last, u.next, last, next)
		}
	}
	next := now.Add(15 * time.Minute).UnixMicro()
	check(now, 0, next)
	u.last = u.anchor
	check(now, now.UnixMicro(), next)
	check(now.Add(3*time.Hour), now.UnixMicro(), next)
	u.sub = "elapsed"
	u.next = 0
	check(now.Add(-time.Hour), now.UnixMicro(), 0)
}

func TestStampReplacement(t *testing.T) {
	f := setup(t)
	f.oneshot("stamp", "printf x >> @ROOT@/stamp")
	f.timer("stamp", time.Now().Add(time.Second), "Persistent=yes")
	f.ctlRun(0, "start", "stamp.timer")
	f.marker("stamp", "x")
	f.idle()
	for _, offset := range []time.Duration{time.Hour, -time.Hour} {
		f.ctlRun(0, "stop", "stamp.timer")
		ts := time.Now().Add(offset)
		if err := os.Chtimes(f.root+"/var/lib/systemd/timers/stamp-stamp.timer", ts, ts); err != nil {
			t.Fatal(err)
		}
		f.ctlRun(0, "start", "stamp.timer")
		f.idle()
		if offset > 0 && f.file("stamp") != "x" || offset < 0 && f.file("stamp") != "xx" {
			t.Fatal(offset, f.file("stamp"))
		}
	}
}

func TestFiniteModeKeepsTimerActivatedService(t *testing.T) {
	f := setupWake(t, true)
	f.unit("server.service", "[Service]\nExecStart=sleep infinity\n[Install]\nWantedBy=multi-user.target")
	f.unit("daemon.service", "[Service]\nExecStart=sh -c 'printf x >> @ROOT@/starts; exec sleep infinity'")
	f.ctlRun(0, "enable", "server")
	f.send("mode", "continuous")
	server := mainPID(t, f.status("server", "SubState=running"))
	f.timer("daemon", time.Now().Add(time.Second), "")
	f.ctlRun(0, "start", "daemon.timer")
	f.marker("starts", "x")
	daemon := mainPID(t, f.status("daemon", "SubState=running"))
	f.idle()
	f.send("mode", "finite")
	f.ctlRun(3, "is-active", "server")
	if syscall.Kill(server, 0) != syscall.ESRCH || syscall.Kill(daemon, 0) != nil ||
		mainPID(t, f.ctlRun(0, "status", "daemon")) != daemon || f.event.Pending != 0 {
		t.Fatal("mode transition lost finite activation or retained continuous server")
	}
	f.ctlRun(0, "is-enabled", "server")
	f.send("mode", "continuous")
	f.status("server", "SubState=running")
	if f.file("starts") != "x" {
		t.Fatal(f.file("starts"))
	}
}
