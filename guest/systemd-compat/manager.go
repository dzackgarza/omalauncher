package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Manager struct {
	mu          sync.Mutex
	fs          *os.Root
	lock        *os.File
	boot        string
	activation  string
	hostWake    bool
	units       map[string]*Unit
	reaper      *ProcessReaper
	alarm       *os.File
	closing     bool
	shutdownErr error
	done        chan struct{}
	event       Event
	subscribers map[*subscriber]bool
}

func (m *Manager) unit(n string) *Unit {
	u := m.units[n]
	if u == nil {
		u = &Unit{name: n, state: "inactive", sub: "dead", result: "success"}
		m.units[n] = u
	}
	if u.config == nil && u.loadErr == nil {
		u.config, u.loadErr = load(m.fs, n, m.hostWake)
	}
	return u
}
func (m *Manager) reload() {
	for _, u := range m.units {
		u.config, u.loadErr = load(m.fs, u.name, m.hostWake)
		if u.loadErr != nil {
			fmt.Fprintln(os.Stderr, u.name, u.loadErr)
		}
	}
	for _, u := range m.units {
		if !timer(u.name) || !u.active() {
			continue
		}
		if u.loadErr != nil || m.unit(u.config.target).loadErr != nil {
			u.set("failed", "failed")
			u.next = 0
			continue
		}
		if u.sub == "waiting" {
			if e := u.schedule(time.Now().UnixMicro()); e != nil {
				fmt.Fprintln(os.Stderr, e)
			}
		}
	}
}
func wants(target, n string) string { return etc + "/" + target + ".wants/" + n }
func (m *Manager) linked(target, n string) bool {
	link, e := m.fs.Readlink(wants(target, n))
	if e != nil {
		return false
	}
	if !filepath.IsAbs(link) {
		link = filepath.Join("/", filepath.Dir(wants(target, n)), link)
	}
	for _, dir := range paths {
		if filepath.Clean(link) == "/"+dir+"/"+n {
			return true
		}
	}
	return false
}
func (m *Manager) enabled(u *Unit) (string, int) {
	if errors.Is(u.loadErr, masked) {
		return "masked", 1
	}
	if os.IsNotExist(u.loadErr) {
		return "not-found", 4
	}
	for _, t := range targets {
		if m.linked(t, u.name) {
			return "enabled", 0
		}
	}
	if u.loadErr != nil {
		return "bad", 1
	}
	if len(u.config.wanted) == 0 {
		return "static", 0
	}
	return "disabled", 1
}
func (m *Manager) install(n string, enable bool) error {
	if !enable {
		for _, t := range targets {
			if m.linked(t, n) {
				if e := m.fs.Remove(wants(t, n)); e != nil {
					return e
				}
			}
		}
		return nil
	}
	c, e := load(m.fs, n, m.hostWake)
	if e != nil {
		return e
	}
	if timer(n) {
		if _, e := load(m.fs, c.target, m.hostWake); e != nil {
			return fmt.Errorf("%s: %w", c.target, e)
		}
	}
	for _, t := range c.wanted {
		if m.linked(t, n) {
			continue
		}
		p := wants(t, n)
		if e := m.fs.MkdirAll(filepath.Dir(p), 0755); e != nil {
			return e
		}
		if e := m.fs.Symlink("/"+c.path, p); e != nil {
			return e
		}
	}
	return nil
}
func (m *Manager) names(dirs ...string) []string {
	seen := map[string]bool{}
	if len(dirs) == 0 {
		for n := range m.units {
			seen[n] = true
		}
	}
	for _, dir := range dirs {
		d, e := m.fs.Open(dir)
		if e != nil {
			if !os.IsNotExist(e) {
				fmt.Fprintln(os.Stderr, e)
			}
			continue
		}
		names, e := d.Readdirnames(-1)
		d.Close()
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			continue
		}
		for _, n := range names {
			if valid(n) {
				seen[n] = true
			}
		}
	}
	var result []string
	for n := range seen {
		result = append(result, n)
	}
	sort.Strings(result)
	return result
}
func (m *Manager) autostart(timers bool) {
	for _, t := range targets {
		for _, n := range m.names(etc + "/" + t + ".wants") {
			if !m.linked(t, n) {
				fmt.Fprintln(os.Stderr, n, "unsupported enablement")
				continue
			}
			if !timer(n) && m.event.Mode != "continuous" || timer(n) && !timers {
				continue
			}
			u := m.unit(n)
			if u.loadErr != nil {
				fmt.Fprintln(os.Stderr, n, u.loadErr)
				continue
			}
			if timer(n) {
				if u.sub != "stopped" {
					if e := m.arm(u); e != nil {
						fmt.Fprintln(os.Stderr, n, e)
					}
				}
			} else if !u.active() {
				m.startService(u, false)
				u.auto = true
			}
		}
	}
}
func (m *Manager) list(action string, all bool) string {
	var out strings.Builder
	names := m.names()
	if action == "list-unit-files" {
		names = m.names(paths...)
	}
	for _, n := range names {
		if action == "list-unit-files" {
			c, e := load(m.fs, n, m.hostWake)
			label, _ := m.enabled(&Unit{name: n, config: c, loadErr: e})
			fmt.Fprintln(&out, n, label)
			continue
		}
		u := m.units[n]
		if !all && u.state == "inactive" {
			continue
		}
		if action == "list-timers" {
			if timer(n) && u.config != nil {
				fmt.Fprintf(&out, "NEXT=%d LAST=%d %s %s\n", u.next, u.last, n, u.config.target)
			}
		} else {
			fmt.Fprintln(&out, n, u.state, u.publicSub())
		}
	}
	return out.String()
}
func (m *Manager) status(u *Unit) (string, int) {
	state, code := u.state, 3
	if state == "active" {
		code = 0
	}
	if u.loadErr != nil && !u.active() && !errors.Is(u.loadErr, masked) {
		return fmt.Sprintf("%s: %v", u.name, u.loadErr), 4
	}
	return state, code
}
func (m *Manager) describe(u *Unit) string {
	label, _ := m.enabled(u)
	desc := ""
	if u.config != nil {
		desc = u.config.description
	}
	s := fmt.Sprintf("%s %s UnitFileState=%s ActiveState=%s SubState=%s MainPID=%d Result=%s ExecMainCode=%d ExecMainStatus=%d NRestarts=%d InvocationID=%s", u.name, desc, label, u.state, u.publicSub(), u.pid, u.result, u.code, u.status, u.restarts, u.invocation)
	if u.loadErr != nil {
		s += fmt.Sprintf(" LoadError=%v", u.loadErr)
	}
	if timer(u.name) {
		return fmt.Sprintf("%s NextElapseUSecRealtime=%d LastTriggerUSec=%d", s, u.next, u.last)
	}
	if f, e := m.fs.Open(u.logPath()); e == nil {
		defer f.Close()
		b := make([]byte, 4096)
		if st, e := f.Stat(); e == nil {
			n, _ := f.ReadAt(b, max(0, st.Size()-4096))
			s += "\n" + string(b[:n])
		}
	}
	return s
}
func (m *Manager) change(u *Unit, action string) error {
	if action == "clean" {
		if !timer(u.name) || u.active() || u.loadErr != nil || !u.config.persistent {
			return errors.New("state unavailable or unit busy")
		}
		e := m.fs.Remove(u.stamp())
		if os.IsNotExist(e) {
			return nil
		}
		return e
	}
	if action == "stop" || action == "restart" {
		if timer(u.name) {
			u.set("inactive", "stopped")
			u.anchor = 0
			u.next = 0
		} else {
			if err := m.stopService(u); err != nil {
				return err
			}
		}
		if action == "stop" {
			return nil
		}
	}
	if m.closing {
		return errors.New("manager stopping")
	}
	if u.loadErr != nil {
		return u.loadErr
	}
	if timer(u.name) {
		return m.arm(u)
	}
	return m.wait(m.startService(u, false))
}

type Response struct {
	Code    int
	Message string
}

func fail(s string) Response { return Response{1, s} }
func (m *Manager) dispatch(args []string) Response {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return fail("manager stopping")
	}
	var now, all, clean bool
	var names []string
	for _, s := range args {
		switch s {
		case "--now":
			now = true
		case "--all":
			all = true
		case "--what=state":
			clean = true
		default:
			if strings.HasPrefix(s, "-") {
				return fail("unsupported flag " + s)
			}
			names = append(names, s)
		}
	}
	if len(names) == 0 {
		return fail("missing command")
	}
	action, names := names[0], names[1:]
	install := action == "enable" || action == "disable"
	list := action == "list-units" || action == "list-unit-files" || action == "list-timers"
	if now && !install || all && !list || clean != (action == "clean") {
		return fail("unsupported flag combination")
	}
	if action == "daemon-reload" || list {
		if len(names) > 0 {
			return fail("unexpected arguments")
		}
		if list {
			return Response{0, m.list(action, all)}
		}
		m.reload()
		m.reconcile()
		return Response{}
	}
	switch action {
	case "enable", "disable", "start", "stop", "restart", "clean", "status", "is-active", "is-enabled":
	default:
		return fail("unsupported command " + action)
	}
	if len(names) == 0 {
		return fail("missing unit")
	}
	for i, n := range names {
		if !strings.Contains(n, ".") {
			n += ".service"
		}
		if !valid(n) {
			return fail("unsupported unit " + n)
		}
		names[i] = n
	}
	if install {
		for _, n := range names {
			if e := m.install(n, action == "enable"); e != nil {
				return fail(n + ": " + e.Error())
			}
		}
		m.reload()
		m.reconcile()
		if !now {
			return Response{}
		}
		if action == "enable" {
			action = "start"
		} else {
			action = "stop"
		}
	}
	var out strings.Builder
	result := 0
	query := action == "is-active" || action == "is-enabled" || action == "status"
	if query {
		result = 4
	}
	for _, n := range names {
		u := m.unit(n)
		if !u.active() && u.state == "inactive" && !timer(n) && action != "restart" {
			u.config, u.loadErr = load(m.fs, n, m.hostWake)
		}
		if u.loadErr != nil && os.IsNotExist(u.loadErr) {
			u.config, u.loadErr = load(m.fs, n, m.hostWake)
		}
		if query {
			s, code := m.status(u)
			if action == "is-enabled" {
				s, code = m.enabled(u)
			}
			if action == "status" {
				s = m.describe(u)
			}
			fmt.Fprintln(&out, s)
			result = min(result, code)
			continue
		}
		if e := m.change(u, action); e != nil {
			fmt.Fprintln(&out, n, e)
			result = 1
		}
		m.reconcile()
	}
	return Response{result, out.String()}
}
