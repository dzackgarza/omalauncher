package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestA01A07(t *testing.T) {
	f := setup(t)
	for i, dir := range paths {
		f.write(dir+"/order.service", "[Service]\nType=oneshot\nExecStart=/bin/sh -c 'printf "+string(rune('a'+i))+" >> @ROOT@/order'")
	}
	for i, dir := range paths {
		f.ctlRun(0, "daemon-reload")
		f.ctlRun(0, "restart", "order")
		if f.file("order") != "abcd"[:i+1] {
			t.Fatal(f.file("order"))
		}
		if e := os.Remove(f.root + "/" + dir + "/order.service"); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.Symlink("/dev/null", f.root+"/"+etc+"/order.service"); e != nil {
		t.Fatal(e)
	}
	f.ctlRun(0, "daemon-reload")
	f.ctlRun(1, "start", "order")
	has(t, f.ctlRun(1, "is-enabled", "order"), "masked")
	f.unit("edit.service", "[Service]\nExecStart=sh -c 'printf A >> @ROOT@/edit; exec sleep infinity'")
	f.ctlRun(0, "start", "edit")
	f.marker("edit", "A")
	f.unit("edit.service", "[Service]\nExecStart=sh -c 'printf B >> @ROOT@/edit; exec sleep infinity'")
	f.ctlRun(0, "restart", "edit")
	f.marker("edit", "AA")
	pid := mainPID(t, f.ctlRun(0, "status", "edit"))
	f.ctlRun(0, "daemon-reload")
	if mainPID(t, f.ctlRun(0, "status", "edit")) != pid {
		t.Fatal("reload replaced active process")
	}
	f.ctlRun(0, "restart", "edit")
	f.marker("edit", "AAB")
	f.unit("edit.service", "[Service]\nExecStart=/bin/true\nUser=root")
	f.ctlRun(0, "daemon-reload")
	has(t, f.ctlRun(0, "status", "edit"), "LoadError", "User")
	f.ctlRun(0, "stop", "edit")
	f.ctlRun(1, "start", "edit")
}
func TestA02A03A04A05A06A08(t *testing.T) {
	f := setup(t)
	const n = "server.service"
	f.write(paths[3]+"/"+n, "[Service]\nExecStart=sleep infinity\n[Install]\nWantedBy=multi-user.target")
	f.write(paths[3]+"/multi-user.target", "[Unit]\nDescription=fixture")
	f.unit("static.service", "[Service]\nExecStart=true")
	f.ctlRun(4, "is-active", "absent")
	f.ctlRun(4, "is-enabled", "absent")
	has(t, f.ctlRun(0, "is-enabled", "static"), "static")
	has(t, f.ctlRun(1, "is-enabled", n), "disabled")
	f.ctlRun(3, "is-active", n)
	native := func(code int, action string) {
		t.Helper()
		got, s := run("/usr/bin/systemctl", "--root="+f.root, action, n)
		if got != code {
			t.Fatalf("native %s %d %s", action, got, s)
		}
	}
	native(1, "is-enabled")
	native(0, "enable")
	link := f.root + "/" + wants(targets[0], n)
	expected, e := os.Readlink(link)
	if e != nil {
		t.Fatal(e)
	}
	native(0, "disable")
	for range 2 {
		f.ctlRun(0, "enable", n)
	}
	if actual, e := os.Readlink(link); e != nil || actual != expected {
		t.Fatal(actual, expected, e)
	}
	native(0, "is-enabled")
	f.ctlRun(3, "is-active", n)
	f.ctlRun(0, "start", n)
	pid := mainPID(t, f.ctlRun(0, "status", n))
	f.ctlRun(0, "is-active", "absent", n)
	f.ctlRun(0, "is-enabled", "absent", n)
	has(t, f.ctlRun(0, "list-unit-files"), n+" enabled", "static.service static")
	has(t, f.ctlRun(0, "list-units"), n+" active running")
	has(t, f.ctlRun(0, "list-units", "--all"), "static.service inactive")
	if e := os.MkdirAll(f.root+"/"+wants(targets[1], ""), 0755); e != nil {
		t.Fatal(e)
	}
	manual := f.root + "/" + wants(targets[1], n)
	if e := os.Symlink(expected, manual); e != nil {
		t.Fatal(e)
	}
	f.ctlRun(0, "disable", n)
	native(1, "is-enabled")
	if _, e := os.Lstat(manual); !os.IsNotExist(e) {
		t.Fatal("manual symlink survived")
	}
	if mainPID(t, f.ctlRun(0, "status", n)) != pid {
		t.Fatal("disable stopped service")
	}
	f.ctlRun(0, "stop", n)
	f.ctlRun(0, "enable", "--now", n)
	f.ctlRun(0, "is-active", n)
	if b, e := exec.Command(f.bin, "--mode=finite", "--boot-id=1").CombinedOutput(); e == nil || !strings.Contains(string(b), "manager lock") {
		t.Fatal("second owner", string(b), e)
	}
	f.end("kill")
	f.launch("finite", "1")
	f.ctlRun(3, "is-active", n)
	f.send("mode", "continuous")
	if f.event.Pending != 0 {
		t.Fatal("continuous counted as finite")
	}
	f.status(n, "SubState=running")
	f.end("shutdown")
	f.launch("continuous", "1")
	f.status(n, "SubState=running")
	f.ctlRun(0, "disable", "--now", n)
	f.ctlRun(3, "is-active", n)
	f.unit("fail.service", "[Service]\nType=oneshot\nExecStart=false\n[Install]\nWantedBy=multi-user.target")
	f.ctlRun(1, "enable", "--now", "fail")
	f.ctlRun(0, "is-enabled", "fail")
}
func TestS11ManualLimits(t *testing.T) {
	f := setup(t)
	f.unit("limit.service", "[Unit]\nStartLimitBurst=2\nStartLimitIntervalSec=5s\n[Service]\nType=oneshot\nExecStart=true")
	for range 2 {
		f.ctlRun(0, "start", "limit")
	}
	f.ctlRun(1, "start", "limit")
	time.Sleep(5100 * time.Millisecond)
	has(t, f.ctlRun(3, "status", "limit"), "start-limit-hit")
	f.ctlRun(0, "start", "limit")
	f.unit("free.service", "[Unit]\nStartLimitIntervalSec=0\n[Service]\nType=oneshot\nExecStart=true")
	for range 7 {
		f.ctlRun(0, "start", "free")
	}
}
