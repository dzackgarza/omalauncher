package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"time"
)

const intentFile = "var/lib/oma-initd/intent"

type intent struct {
	Active             bool
	Elapsed            bool
	Anchor, Last, Next int64
}
type saved struct {
	Boot       string
	Activation string
	Timers     map[string]intent
	Jobs       map[string]string
}

func (u *Unit) stamp() string { return "var/lib/systemd/timers/stamp-" + u.name }
func (m *Manager) save() error {
	s := saved{m.boot, m.activation, map[string]intent{}, map[string]string{}}
	for _, u := range m.units {
		if timer(u.name) {
			if u.active() {
				s.Timers[u.name] = intent{true, u.sub == "elapsed", u.anchor, u.last, u.next}
			} else if u.sub == "stopped" {
				s.Timers[u.name] = intent{}
			}
		} else if u.active() && u.sub != "exited" {
			s.Jobs[u.name] = u.invocation
		}
	}
	f, e := m.fs.OpenFile(intentFile+".new", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if e != nil {
		return e
	}
	e = json.NewEncoder(f).Encode(s)
	if e == nil {
		e = f.Sync()
	}
	if err := f.Close(); e == nil {
		e = err
	}
	if e != nil {
		return e
	}
	if e = m.fs.Rename(intentFile+".new", intentFile); e != nil {
		return e
	}
	dir, e := m.fs.Open("var/lib/oma-initd")
	if e != nil {
		return e
	}
	defer dir.Close()
	return dir.Sync()
}
func (m *Manager) restore() error {
	var s saved
	b, e := m.fs.ReadFile(intentFile)
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	if e == nil {
		if e = json.Unmarshal(b, &s); e != nil {
			return e
		}
	}
	for n, inv := range s.Jobs {
		if !valid(n) || timer(n) {
			return fmt.Errorf("invalid saved service %q", n)
		}
		u := m.unit(n)
		f, e := m.fs.OpenFile(u.logPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			return e
		}
		KernelPrintf(f, n, 0, "InvocationID=%s interrupted manager loss", inv)
		f.Close()
		u.result = "interrupted"
	}
	if s.Boot == m.boot && s.Activation == m.activation {
		for n, t := range s.Timers {
			if !valid(n) || !timer(n) {
				return fmt.Errorf("invalid saved timer %q", n)
			}
			u := m.unit(n)
			if !t.Active {
				u.sub = "stopped"
				continue
			}
			u.anchor, u.last = t.Anchor, t.Last
			if err := m.arm(u); err != nil {
				fmt.Fprintln(os.Stderr, n, err)
			} else if t.Elapsed {
				u.sub, u.next = "elapsed", 0
			}
		}
	}
	m.autostart(true)
	return nil
}
func (m *Manager) arm(u *Unit) error {
	if u.loadErr != nil {
		return u.loadErr
	}
	if u.active() {
		return nil
	}
	c := u.config
	target := m.unit(c.target)
	if target.loadErr != nil {
		return fmt.Errorf("%s: %w", c.target, target.loadErr)
	}
	now := time.Now().UnixMicro()
	if u.anchor == 0 {
		u.anchor = now
	}
	if c.persistent {
		st, e := m.fs.Lstat(u.stamp())
		if os.IsNotExist(e) {
			f, e := m.fs.OpenFile(u.stamp(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if e != nil {
				return e
			}
			f.Close()
		} else if e != nil {
			return e
		} else if !st.Mode().IsRegular() {
			return fmt.Errorf("invalid stamp %s", u.name)
		} else if ts := st.ModTime().UnixMicro(); ts < now {
			u.last = ts
		}
	}
	u.invocation = id()
	u.set("active", "waiting")
	u.result = "success"
	return u.schedule(now)
}
func (u *Unit) timeChange(now int64) error {
	if u.sub != "waiting" {
		return nil
	}
	u.last = min(u.last, now)
	return u.schedule(now)
}
func (u *Unit) schedule(now int64) error {
	base := u.anchor
	if u.last > 0 {
		base = u.last
	}
	if base > now {
		base = now
	}
	u.next = 0
	for _, s := range u.config.cal {
		_, next, e := calendar(s, base)
		if e != nil {
			u.set("failed", "failed")
			u.result = "resources"
			return e
		}
		if next > 0 && (u.next == 0 || next < u.next) {
			u.next = next
		}
	}
	if u.next == 0 {
		u.sub = "elapsed"
	} else {
		u.sub = "waiting"
	}
	return nil
}
func (m *Manager) due(now int64) (int64, int64) {
	var deferred, wake int64
	for _, u := range m.units {
		if !timer(u.name) || !u.active() {
			continue
		}
		c := u.config
		target := m.unit(c.target)
		if target.loadErr != nil {
			u.set("failed", "failed")
			u.next = 0
			continue
		}
		if u.sub == "running" {
			if target.active() {
				continue
			}
			if e := u.schedule(now); e != nil {
				fmt.Fprintln(os.Stderr, u.name, e)
				continue
			}
		}
		if u.next == 0 {
			continue
		}
		if u.next > now {
			earliest := &deferred
			if c.wake {
				earliest = &wake
			}
			if *earliest == 0 || u.next < *earliest {
				*earliest = u.next
			}
			continue
		}
		u.last = now
		u.next = 0
		u.sub = "running"
		if !target.active() {
			m.startService(target, true)
		}
		if c.persistent {
			ts := time.UnixMicro(now)
			if e := m.fs.Chtimes(u.stamp(), ts, ts); e != nil {
				fmt.Fprintln(os.Stderr, u.name, e)
			}
		}
	}
	return deferred, wake
}
func (m *Manager) reconcile() {
	if m.closing {
		return
	}
	for {
		now := time.Now().UnixMicro()
		deferred, wake := m.due(now)
		next := deferred
		if wake > 0 && (next == 0 || wake < next) {
			next = wake
		}
		m.event.Deferred, m.event.Wake = nil, nil
		if deferred > 0 {
			m.event.Deferred = &deferred
		}
		if wake > 0 {
			m.event.Wake = &wake
		}
		if m.armClock(next) {
			break
		}
		m.timeChange()
	}
	m.event.Pending = 0
	for _, u := range m.units {
		if u.finite {
			m.event.Pending++
		}
	}
	if e := m.save(); e != nil {
		panic(e)
	}
	m.publish()
}

func (m *Manager) armClock(next int64) bool {
	if m.alarm == nil {
		return true
	}
	var spec unix.ItimerSpec
	if next > 0 {
		spec.Value = unix.NsecToTimespec(next * 1000)
	}
	err := unix.TimerfdSettime(int(m.alarm.Fd()), unix.TFD_TIMER_ABSTIME|unix.TFD_TIMER_CANCEL_ON_SET, &spec, nil)
	if err == unix.ECANCELED {
		return false
	}
	if err != nil {
		panic(err)
	}
	return true
}
func (m *Manager) timeChange() {
	refreshTimezone()
	now := time.Now().UnixMicro()
	for _, u := range m.units {
		if timer(u.name) && u.active() {
			if err := u.timeChange(now); err != nil {
				fmt.Fprintln(os.Stderr, u.name, err)
			}
		}
	}
}
func (m *Manager) watchClock() {
	var buf [8]byte
	for {
		_, err := unix.Read(int(m.alarm.Fd()), buf[:])
		if err == unix.EINTR {
			continue
		}
		m.mu.Lock()
		if m.closing {
			m.mu.Unlock()
			return
		}
		if err == unix.ECANCELED {
			m.timeChange()
		} else if err != nil {
			m.mu.Unlock()
			panic(err)
		}
		m.reconcile()
		m.mu.Unlock()
	}
}

func (m *Manager) watchZone(fd int) {
	var buf [4096]byte
	for {
		n, err := unix.Read(fd, buf[:])
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			m.mu.Lock()
			closing := m.closing
			m.mu.Unlock()
			if !closing {
				panic(err)
			}
			return
		}
		changed := false
		for i := 0; i+unix.SizeofInotifyEvent <= n; {
			count := int(binary.NativeEndian.Uint32(buf[i+12 : i+16]))
			if i+unix.SizeofInotifyEvent+count > n {
				break
			}
			mask := binary.NativeEndian.Uint32(buf[i+4 : i+8])
			name := bytes.TrimRight(buf[i+unix.SizeofInotifyEvent:i+unix.SizeofInotifyEvent+count], "\x00")
			if mask&unix.IN_Q_OVERFLOW != 0 || bytes.Equal(name, []byte("localtime")) {
				changed = true
			}
			i += unix.SizeofInotifyEvent + count
		}
		if changed {
			m.mu.Lock()
			if !m.closing {
				m.timeChange()
				m.reconcile()
			}
			m.mu.Unlock()
		}
	}
}
