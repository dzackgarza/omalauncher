package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestS01S02S03(t *testing.T) {
	f := setup(t)
	f.unit("a.service", "[Service]\nExecStart=sleep infinity")
	f.ctlRun(0, "start", "a")
	s := f.ctlRun(0, "status", "a")
	has(t, s, "active", "SubState=running")
	f.ctlRun(0, "start", "a")
	if f.ctlRun(0, "status", "a") != s {
		t.Fatal("duplicate activation")
	}
	pid := mainPID(t, s)
	f.ctlRun(0, "stop", "a")
	if syscall.Kill(pid, 0) != syscall.ESRCH {
		t.Fatal("process left alive")
	}
	f.ctlRun(0, "restart", "a")
	f.unit("absent.service", "[Service]\nExecStart=/nonexistent/oma")
	f.ctlRun(0, "start", "absent")
	f.status("absent", "ExecMainStatus=203")
	f.unit("bad.service", "[Service]\nType=oneshot\nExecStart=/nonexistent/oma")
	f.ctlRun(1, "start", "bad")
	f.oneshot("block", "echo started > @ROOT@/barrier; while ! test -f @ROOT@/release; do sleep .02; done")
	done := make(chan int, 1)
	go func() { rc, _ := run(f.ctl, "start", "block"); done <- rc }()
	f.marker("barrier", "started\n")
	has(t, f.ctlRun(3, "status", "block"), "activating")
	select {
	case <-done:
		t.Fatal("early return")
	default:
	}
	f.write("release", "")
	if <-done != 0 {
		t.Fatal("failed")
	}
	has(t, f.ctlRun(3, "status", "block"), "inactive", "success")
}
func mainPID(t *testing.T, s string) int {
	t.Helper()
	pid, e := strconv.Atoi(strings.Fields(strings.Split(s, "MainPID=")[1])[0])
	if e != nil || pid <= 1 {
		t.Fatal(s)
	}
	return pid
}
func TestS04S05S11S14Reference(t *testing.T) {
	f := setup(t)
	f.unit("one.service", `[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/bin/sh -c "printf a >> @ROOT@/one"
`)
	for range 2 {
		f.ctlRun(0, "start", "one")
	}
	if f.file("one") != "a" {
		t.Fatal(f.file("one"))
	}
	one := f.ctlRun(0, "status", "one")
	has(t, one, "ActiveState=active", "SubState=exited", "MainPID=0", "Result=success", "ExecMainStatus=0")
	f.ctlRun(0, "restart", "one")
	if f.file("one") != "aa" {
		t.Fatal(f.file("one"))
	}
	f.unit("retry.service", `[Unit]
StartLimitBurst=3
StartLimitIntervalSec=30s
[Service]
Type=oneshot
Restart=on-failure
RestartSec=100ms
ExecStart=/bin/false
ExecStart=
ExecStart=/bin/sh -c 'printf a >> @ROOT@/retry'
ExecStart=/bin/sh -c 'echo STDOUT; echo STDERR >&2; exit 1'
ExecStart=/bin/sh -c 'printf C >> @ROOT@/retry'
`)
	f.ctlRun(1, "start", "retry")
	retry := f.status("retry", "Result=start-limit-hit")
	has(t, retry, "ActiveState=failed", "SubState=failed", "NRestarts=3", "ExecMainStatus=1", "STDOUT", "STDERR")
	if f.file("retry") != "aaa" {
		t.Fatal(f.file("retry"))
	}
	f.end("shutdown")
	f.launch("finite", "1")
	has(t, f.ctlRun(3, "status", "retry"), "STDOUT", "STDERR", "ExecMainStatus=1")
}
func TestS06S07S08(t *testing.T) {
	f := setup(t)
	f.write("some dir/probe", `printf '<%s>\n' "$@" > "$OUT"
pwd >> "$OUT"
echo "$A|$B|$OLD|$ANDROID_HOST_SECRET" >> "$OUT"`)
	f.unit("argv.service", `[Service]
Type=oneshot
Environment=OLD=bad
Environment=
Environment="A=one two" B=three
Environment=B=four OUT=@ROOT@/args
WorkingDirectory=@ROOT@/some dir
ExecStart=sh probe 'a b' "" c\sd '\\' | '>' * \
 ${A} $A $$ ${NONE} $NONE
`)
	f.ctlRun(0, "start", "argv")
	if s := f.file("args"); s != "<a b>\n<>\n<c d>\n<\\>\n<|>\n<>>\n<*>\n<one two>\n<one>\n<two>\n<$>\n<>\n"+f.root+"/some dir\none two|four||\n" {
		t.Fatalf("%q", s)
	}
	for i, dir := range []string{"~", "-/no/such/oma", "/no/such/oma"} {
		n := fmt.Sprintf("dir%d.service", i)
		f.unit(n, "[Service]\nType=oneshot\nExecStart=/bin/pwd\nWorkingDirectory="+dir)
		if i == 2 {
			f.ctlRun(1, "start", n)
			has(t, f.ctlRun(3, "status", n), "ExecMainStatus=200")
		} else {
			f.ctlRun(0, "start", n)
			if i == 0 {
				has(t, f.ctlRun(3, "status", n), os.Getenv("HOME"))
			}
		}
	}
}
func TestS09S10Signals(t *testing.T) {
	f := setup(t)
	f.end("shutdown")
	f.ignoreSignals = true
	f.launch("finite", "1")
	for _, policy := range []string{"no", "on-failure", "always"} {
		for i, sig := range []syscall.Signal{0, 0, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE, syscall.SIGKILL} {
			n := fmt.Sprintf("sig-%s-%d.service", policy, i)
			cmd := "/bin/sleep infinity"
			if sig == syscall.SIGPIPE {
				cmd = "/usr/bin/env --default-signal=PIPE /bin/sleep infinity"
			}
			if i == 0 {
				cmd = "/bin/true"
			} else if i == 1 {
				cmd = "/bin/sh -c 'exit 7'"
			}
			f.unit(n, "[Unit]\nStartLimitBurst=1\n[Service]\nRestart="+policy+"\nRestartSec=20ms\nExecStart="+cmd)
			f.ctlRun(0, "start", n)
			if sig != 0 {
				pid := mainPID(t, f.ctlRun(0, "status", n))
				wait(t, func() bool {
					b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
					return strings.TrimSpace(string(b)) == "sleep"
				})
				if e := syscall.Kill(pid, sig); e != nil {
					t.Fatal(e)
				}
			}
			bad := i == 1 || sig == syscall.SIGKILL
			want := "ActiveState=inactive"
			if policy == "always" || policy == "on-failure" && bad {
				want = "Result=start-limit-hit"
			} else if bad {
				want = "ActiveState=failed"
			}
			s := f.status(n, want)
			if i == 1 {
				has(t, s, "ExecMainStatus=7")
			}
		}
	}
	f.unit("ignore-pipe.service", "[Service]\nExecStart=/bin/sleep infinity")
	f.ctlRun(0, "start", "ignore-pipe")
	pipePID := mainPID(t, f.ctlRun(0, "status", "ignore-pipe"))
	wait(t, func() bool {
		b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pipePID))
		return strings.TrimSpace(string(b)) == "sleep"
	})
	if err := syscall.Kill(pipePID, syscall.SIGPIPE); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if mainPID(t, f.ctlRun(0, "status", "ignore-pipe")) != pipePID {
		t.Fatal("default SIGPIPE disposition")
	}
	f.ctlRun(0, "stop", "ignore-pipe")
	f.unit("delay.service", `[Service]
Restart=on-failure
RestartSec=2s
ExecStart=/bin/sh -c "if test -e @ROOT@/first; then exec sleep infinity; fi; touch @ROOT@/first; exit 7"`)
	f.ctlRun(0, "start", "delay")
	f.status("delay", "SubState=auto-restart")
	start := time.Now()
	f.status("delay", "SubState=running")
	if time.Since(start) < 1900*time.Millisecond {
		t.Fatal("early restart")
	}
	f.ctlRun(0, "stop", "delay")
}
func TestS12S13(t *testing.T) {
	f := setup(t)
	f.unit("tree.service", `[Service]
ExecStart=/bin/sh -c 'trap "" TERM; sleep infinity & echo $! > @ROOT@/child; wait'
ExecStop=/bin/false
ExecStop=
ExecStop=/bin/sh -c 'printf S >> @ROOT@/stop'
ExecStop=/bin/false
TimeoutStopSec=1s
Restart=always`)
	f.ctlRun(0, "start", "tree")
	wait(t, func() bool { return f.file("child") != "" })
	child, e := strconv.Atoi(strings.TrimSpace(f.file("child")))
	if e != nil {
		t.Fatal(e)
	}
	pid := mainPID(t, f.ctlRun(0, "status", "tree"))
	f.ctlRun(0, "stop", "tree")
	if syscall.Kill(pid, 0) != syscall.ESRCH || syscall.Kill(child, 0) != syscall.ESRCH || f.file("stop") != "S" {
		t.Fatal("cleanup", pid, child)
	}
	f.unit("timeout.service", "[Service]\nType=oneshot\nTimeoutStartSec=1s\nExecStart=sleep infinity\nExecStop=touch @ROOT@/wrong")
	f.ctlRun(1, "start", "timeout")
	has(t, f.ctlRun(3, "status", "timeout"), "Result=timeout")
	if _, e := os.Stat(f.root + "/wrong"); !os.IsNotExist(e) {
		t.Fatal("ExecStop on failed start")
	}
}
func TestS15(t *testing.T) {
	f := setup(t)
	for i, d := range []string{"Type=notify", "Type=forking", "User=root", "ProtectSystem=yes", "PrivateTmp=yes", "RestartMode=direct", "ExecStart=+true", "ExecStart=/bad/", "ExecStart='unterminated", "ExecStart=/bin/true", "ExecStart=%i", "[Unit]\nRequires=x.service", "Type=oneshot\nRestart=always", "Type=oneshot\nRestart=on-success", "CapabilityBoundingSet=CAP_KILL", "ExecStart=\nExecStart=/usr/bin/reboot"} {
		n := fmt.Sprintf("negative%d.service", i)
		f.unit(n, "[Service]\nExecStart=touch @ROOT@/bad\n"+d)
		has(t, f.ctlRun(1, "start", n), n)
	}
	if _, e := os.Stat(f.root + "/bad"); !os.IsNotExist(e) {
		t.Fatal("unsafe activation")
	}
	f.ctlRun(1, "show", "negative0")
	f.ctlRun(1, "--user", "start", "negative0")
}
