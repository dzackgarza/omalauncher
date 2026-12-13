package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func at(d time.Time) string { return d.UTC().Format("2006-01-02 15:04:05.000000 UTC") }
func (f *fixture) timer(n string, d time.Time, extra string) {
	f.unit(n+".timer", "[Timer]\nOnCalendar="+at(d)+"\n"+extra+"\n[Install]\nWantedBy=timers.target")
}
func (f *fixture) idle() {
	f.t.Helper()
	f.send("reconcile", "")
	for f.event.Pending > 0 {
		f.read()
	}
}
func TestC02C03C04C05C10C16(t *testing.T) {
	f := setup(t)
	f.oneshot("other", "printf x >> @ROOT@/fired")
	f.oneshot("job", "printf BAD >> @ROOT@/fired")
	now := time.Now()
	a, b := now.Add(1500*time.Millisecond), now.Add(2500*time.Millisecond)
	f.timer("job", now.Add(time.Second), "OnCalendar=\nOnCalendar="+at(a)+"\nOnCalendar="+at(a)+"\nOnCalendar="+at(b)+"\nAccuracySec=1us\nUnit=other.service\nWakeSystem=false\nRandomizedDelaySec=0")
	f.ctlRun(0, "enable", "--now", "job.timer")
	f.send("reconcile", "")
	if f.event.Deferred == nil || *f.event.Deferred != a.UnixMicro() {
		t.Fatal(f.event)
	}
	has(t, f.ctlRun(0, "list-timers", "--all"), "job.timer other.service", fmt.Sprint(a.UnixMicro()), "LAST=0")
	f.marker("fired", "x")
	if time.Now().Before(a) {
		t.Fatal("early")
	}
	f.marker("fired", "xx")
	if time.Now().Before(b) {
		t.Fatal("early")
	}
	f.idle()
	s := f.ctlRun(0, "status", "job.timer")
	has(t, s, "SubState=elapsed", "NextElapseUSecRealtime=0")
	last := strings.Split(s, "LastTriggerUSec=")[1]
	prev := f.ctlRun(3, "status", "other")
	f.ctlRun(0, "restart", "job.timer")
	f.timer("job", now.Add(-time.Hour), "Unit=other.service")
	f.ctlRun(0, "daemon-reload")
	f.ctlRun(0, "restart", "job.timer")
	f.idle()
	has(t, f.ctlRun(0, "status", "job.timer"), "LastTriggerUSec="+last)
	if f.file("fired") != "xx" || prev != f.ctlRun(3, "status", "other") {
		t.Fatal("replay")
	}
	for i, line := range []string{"WakeSystem=true", "RandomizedDelaySec=1s", "OnBootSec=10", "DeferReactivation=true", "OnClockChange=yes", "Unit=bad.target", "Unit=missing.service", "OnCalendar=", "OnCalendar=\nOnCalendar=invalid"} {
		n := fmt.Sprintf("bad%d", i)
		f.timer(n, b, "Unit=other.service\n"+line)
		f.ctlRun(1, "start", n+".timer")
	}
}
func TestC06C07C08C09(t *testing.T) {
	f := setup(t)
	d := time.Now().Add(1500 * time.Millisecond)
	for _, n := range []string{"p", "n"} {
		f.oneshot(n, "printf "+n+" >> @ROOT@/"+n)
		f.timer(n, d, fmt.Sprintf("Persistent=%t\nAccuracySec=1ms", n == "p"))
		f.ctlRun(0, "start", n+".timer")
		f.ctlRun(0, "stop", n+".timer")
	}
	time.Sleep(time.Until(d) + 20*time.Millisecond)
	f.ctlRun(0, "start", "p.timer", "n.timer")
	f.idle()
	if f.file("p") != "p" || f.file("n") != "" {
		t.Fatal("inactive catch-up")
	}
	stamp := f.root + "/var/lib/systemd/timers/stamp-p.timer"
	st, e := os.Stat(stamp)
	if e != nil {
		t.Fatal(e)
	}
	has(t, f.ctlRun(0, "status", "p.timer"), "LastTriggerUSec="+fmt.Sprint(st.ModTime().UnixMicro()))
	f.ctlRun(1, "clean", "--what=state", "p.timer")
	f.ctlRun(0, "restart", "p.timer")
	f.ctlRun(0, "stop", "p.timer")
	f.ctlRun(0, "clean", "--what=state", "p.timer")
	if _, e = os.Stat(stamp); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	f.end("shutdown")
	f.launch("finite", "1")
	f.ctlRun(0, "start", "p.timer")
	f.idle()
	if f.file("p") != "p" {
		t.Fatal("past date replayed")
	}
	f.oneshot("fail", "printf f >> @ROOT@/fail; exit 7")
	f.timer("fail", time.Now().Add(1500*time.Millisecond), "Persistent=yes")
	f.write("var/lib/systemd/timers/stamp-fail.timer", "")
	future := time.Now().Add(time.Hour)
	if e = os.Chtimes(f.root+"/var/lib/systemd/timers/stamp-fail.timer", future, future); e != nil {
		t.Fatal(e)
	}
	f.ctlRun(0, "start", "fail.timer")
	f.marker("fail", "f")
	f.idle()
	has(t, f.ctlRun(3, "status", "fail"), "ExecMainStatus=7")
	f.ctlRun(0, "restart", "fail.timer")
	f.idle()
	if f.file("fail") != "f" {
		t.Fatal("failed payload replayed")
	}
}
func TestC07Retained(t *testing.T) {
	f := setup(t)
	f.oneshot("retained", "echo ran >> @ROOT@/markers")
	d := time.Now().Add(2500 * time.Millisecond)
	f.timer("retained", time.Now().Add(time.Second), "OnCalendar="+at(d)+"\nAccuracySec=1ms\nPersistent=false")
	f.ctlRun(0, "start", "retained.timer")
	f.marker("markers", "ran\n")
	f.idle()
	f.ctlRun(0, "stop", "retained.timer")
	if strings.Contains(f.ctlRun(3, "status", "retained.timer"), "LastTriggerUSec=0") {
		t.Fatal("lost retained history")
	}
	time.Sleep(time.Until(d) + time.Millisecond)
	f.ctlRun(0, "start", "retained.timer")
	f.idle()
	if f.file("markers") != "ran\nran\n" {
		t.Fatal(f.file("markers"))
	}
	has(t, f.ctlRun(0, "status", "retained.timer"), "SubState=elapsed")
	if _, e := os.Stat(f.root + "/var/lib/systemd/timers/stamp-retained.timer"); !os.IsNotExist(e) {
		t.Fatal("unexpected stamp")
	}
}
func TestC11C12C13(t *testing.T) {
	f := setup(t)
	f.oneshot("long", "printf a >> @ROOT@/markers; while ! test -e @ROOT@/release; do sleep .02; done; printf b >> @ROOT@/markers")
	d := time.Now().Add(3 * time.Second)
	f.timer("long", time.Now().Add(1500*time.Millisecond), "OnCalendar="+at(d))
	f.ctlRun(0, "enable", "--now", "long.timer")
	f.marker("markers", "a")
	time.Sleep(time.Until(d) + time.Millisecond)
	f.send("reconcile", "")
	if f.event.Pending != 1 || f.file("markers") != "a" {
		t.Fatal("overlap", f.event)
	}
	f.write("release", "")
	f.marker("markers", "abab")
	f.idle()
	if e := os.Remove(f.root + "/release"); e != nil {
		t.Fatal(e)
	}
	f.timer("long", time.Now().Add(1500*time.Millisecond), "")
	f.ctlRun(0, "daemon-reload")
	has(t, f.ctlRun(0, "status", "long.timer"), "SubState=elapsed", "NextElapseUSecRealtime=0")
	f.ctlRun(0, "restart", "long.timer")
	f.marker("markers", "ababa")
	f.timer("long", time.Now().Add(time.Hour), "")
	f.ctlRun(0, "daemon-reload")
	f.ctlRun(0, "disable", "--now", "long.timer")
	f.send("reconcile", "")
	if f.event.Pending != 1 || f.event.Deferred != nil {
		t.Fatal(f.event)
	}
	f.write("release", "")
	f.idle()
	if f.file("markers") != "ababab" {
		t.Fatal("interrupted")
	}
}
func TestC13C14DeadlineEvents(t *testing.T) {
	f := setup(t)
	f.oneshot("a", "printf a >> @ROOT@/marker")
	a := time.Now().Add(1500 * time.Millisecond)
	b := a.Add(time.Hour)
	f.timer("a", a, "")
	f.ctlRun(0, "enable", "--now", "a.timer")
	c, e := net.Dial("unix", f.root+"/"+socketDir+"/control")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	enc, dec := json.NewEncoder(c), json.NewDecoder(c)
	enc.Encode(Request{V: 1, Action: "subscribe"})
	var event Event
	if e = dec.Decode(&event); e != nil || event.Deferred == nil || *event.Deferred != a.UnixMicro() {
		t.Fatal(event, e)
	}
	enc.Encode(Request{V: 1, Action: "shutdown", Generation: "foreign", ID: 2})
	enc.Encode(Request{V: 1, Action: "clock", Generation: event.Generation, ID: 1})
	if e = dec.Decode(&event); e != nil || event.Ack != 1 {
		t.Fatal(event, e)
	}
	enc.Encode(Request{V: 1, Action: "shutdown", Generation: event.Generation, ID: 1})
	f.timer("a", b, "")
	f.ctlRun(0, "daemon-reload")
	f.ctlRun(0, "disable", "a.timer")
	time.Sleep(time.Until(a) + time.Millisecond)
	f.send("reconcile", "")
	if f.event.Deferred == nil || *f.event.Deferred != b.UnixMicro() || f.file("marker") != "" {
		t.Fatal("stale deadline", f.event)
	}
	f.ctlRun(0, "stop", "a.timer")
	f.idle()
	if f.event.Deferred != nil {
		t.Fatal("stale registration")
	}
}
func TestC15ColdWakeAndCancel(t *testing.T) {
	f := setup(t)
	for i, exit := range []string{"sleep", "kill", "shutdown", "sleep"} {
		n := fmt.Sprintf("cold%d", i)
		f.oneshot(n, "printf x >> @ROOT@/"+n)
		d := time.Now().Add(time.Second)
		f.timer(n, d, "")
		f.ctlRun(0, "enable", "--now", n+".timer")
		f.end(exit)
		time.Sleep(time.Until(d) + time.Millisecond)
		boot := "1"
		if i == 3 {
			boot = "2"
		}
		f.launch("finite", boot)
		f.idle()
		want := "x"
		if i >= 2 {
			want = ""
		}
		if f.file(n) != want {
			t.Fatal(n, f.file(n))
		}
	}
	f.oneshot("cancel", "echo start >> @ROOT@/cancel; exec sleep infinity")
	f.timer("cancel", time.Now().Add(1500*time.Millisecond), "Persistent=true")
	f.ctlRun(0, "start", "cancel.timer")
	f.marker("cancel", "start\n")
	f.send("cancel", "")
	f.idle()
	has(t, f.ctlRun(3, "status", "cancel"), "interrupted")
}

func TestHostWakeClasses(t *testing.T) {
	f := setupWake(t, true)
	f.oneshot("deferred", "printf d >> @ROOT@/done")
	f.oneshot("exact", "printf e >> @ROOT@/done")
	now := time.Now()
	d, e := now.Add(2*time.Second), now.Add(time.Second)
	f.timer("deferred", d, "WakeSystem=false\nAccuracySec=1us")
	f.timer("exact", e, "WakeSystem=true\nAccuracySec=1us")
	f.ctlRun(0, "enable", "--now", "deferred.timer", "exact.timer")
	f.send("reconcile", "")
	if f.event.Deferred == nil || *f.event.Deferred != d.UnixMicro() || f.event.Wake == nil || *f.event.Wake != e.UnixMicro() {
		t.Fatal(f.event)
	}
	f.marker("done", "e")
	if time.Now().Before(e) {
		t.Fatal("early wake")
	}
	f.marker("done", "ed")
	if time.Now().Before(d) {
		t.Fatal("early deferred activation")
	}
	f.idle()
	if f.event.Deferred != nil || f.event.Wake != nil {
		t.Fatal(f.event)
	}
}
