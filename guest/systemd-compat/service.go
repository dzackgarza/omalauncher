package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type job struct {
	done chan struct{}
	err  error
}

func newJob() *job { return &job{done: make(chan struct{})} }
func (j *job) finish(e error) {
	select {
	case <-j.done:
		return
	default:
		j.err = e
		close(j.done)
	}
}
func (m *Manager) wait(j *job) error {
	m.mu.Unlock()
	<-j.done
	m.mu.Lock()
	return j.err
}

type Unit struct {
	name                           string
	config                         *Config
	loadErr                        error
	state, sub, result, invocation string
	pid, code, status, restarts    int
	window                         time.Time
	attempts                       int
	startJob, stopJob              *job
	cancel                         chan struct{}
	finite, auto                   bool
	anchor, last, next             int64
}

func id() string { var b [16]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }
func (u *Unit) active() bool {
	return u.state == "active" || u.state == "activating" || u.state == "deactivating"
}
func (u *Unit) set(state, sub string) { u.state = state; u.sub = sub }
func (u *Unit) publicSub() string {
	if u.sub == "stopped" {
		return "dead"
	}
	return u.sub
}

func (u *Unit) stopping() bool {
	select {
	case <-u.cancel:
		return true
	default:
		return false
	}
}
func (u *Unit) logPath() string { return "var/log/oma-initd/" + u.name + ".log" }
func (u *Unit) limit(c *Config) bool {
	if c.interval == 0 || c.burst == 0 {
		return false
	}
	if time.Since(u.window) > c.interval {
		u.attempts = 0
		u.window = time.Now()
	}
	u.attempts++
	return u.attempts > c.burst
}
func (m *Manager) startService(u *Unit, finite bool) *job {
	if u.active() {
		return u.startJob
	}
	u.cancel = make(chan struct{})
	u.startJob = newJob()
	u.stopJob = newJob()
	u.finite = finite
	u.auto = false
	u.restarts = 0
	u.set("activating", "start")
	go m.supervise(u)
	return u.startJob
}
func (m *Manager) supervise(u *Unit) {
	m.mu.Lock()
	defer m.mu.Unlock()
	log, e := m.fs.OpenFile(u.logPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if e == nil {
		defer log.Close()
		for !u.stopping() {
			c := u.config
			if u.loadErr != nil {
				e = u.loadErr
				u.result = "resources"
				break
			}
			if u.limit(c) {
				u.result = "start-limit-hit"
				e = errors.New(u.result)
				break
			}
			u.invocation = id()
			u.result = "success"
			u.set("activating", "start")
			KernelPrintf(log, u.name, 0, "InvocationID=%s starting", u.invocation)
			e = m.invoke(u, c, log)
			KernelPrintf(log, u.name, 0, "InvocationID=%s Result=%s ExecMainCode=%d ExecMainStatus=%d", u.invocation, u.result, u.code, u.status)
			u.startJob.finish(e)
			if e == errTree || u.stopping() || c.restart == "no" || c.restart == "on-failure" && e == nil {
				break
			}
			u.set("activating", "auto-restart")
			m.mu.Unlock()
			select {
			case <-time.After(c.delay):
			case <-u.cancel:
			}
			m.mu.Lock()
			if !u.stopping() {
				u.restarts++
			}
		}
	} else {
		u.result = "resources"
	}
	if u.stopping() {
		u.startJob.finish(errors.New("start cancelled"))
	}
	u.startJob.finish(e)
	if e != nil {
		u.set("failed", "failed")
	} else {
		u.set("inactive", "dead")
	}
	u.finite = false
	if e == errTree {
		u.stopJob.finish(e)
	} else {
		u.stopJob.finish(nil)
	}
	m.reconcile()
}

var errTree = errors.New("process tree cleanup failed")

type process struct {
	pid      int
	done     chan struct{}
	status   syscall.WaitStatus
	reported bool
	control  *os.File
	tree     chan syscall.WaitStatus
}

func (m *Manager) spawn(u *Unit, c *Config, argv []string, log *os.File) (*process, error) {
	env := map[string]string{"PATH": servicePath, "HOME": os.Getenv("HOME"), "INVOCATION_ID": u.invocation}
	if u.pid > 0 {
		env["MAINPID"] = fmt.Sprint(u.pid)
	}
	for _, s := range c.env {
		k, v, _ := strings.Cut(s, "=")
		env[k] = v
	}
	var envList []string
	for k, v := range env {
		envList = append(envList, k+"="+v)
	}
	args, e := expand(argv, envList)
	if e != nil {
		return nil, e
	}
	dir := c.dir
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		if !c.optional {
			return nil, fmt.Errorf("CHDIR: %s", dir)
		}
		dir = "/"
	}
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	pair, e := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if e != nil {
		return nil, e
	}
	control := os.NewFile(uintptr(pair[0]), "tree")
	child := os.NewFile(uintptr(pair[1]), "manager")
	cmd := exec.Command(exe, append([]string{"--subreaper"}, args...)...)
	cmd.ExtraFiles = []*os.File{child, m.lock}
	cmd.Dir = dir
	cmd.Env = envList
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout = log
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		child.Close()
		control.Close()
		return nil, err
	}
	child.Close()
	p := &process{control: control, done: make(chan struct{}), tree: make(chan syscall.WaitStatus, 1)}
	m.reaper.Register(cmd.Process.Pid, func(status syscall.WaitStatus) { p.tree <- status; cmd.Process.Release() })
	if _, err := fmt.Fscan(control, &p.pid); err != nil {
		control.Close()
		return nil, fmt.Errorf("start %s: %w", args[0], err)
	}
	go func() {
		_, err := fmt.Fscan(control, &p.status)
		p.reported = err == nil
		close(p.done)
	}()
	KernelPrintf(log, u.name, p.pid, "started %s", argv[0])
	return p, nil
}
func timeout(d time.Duration) <-chan time.Time {
	if d == 0 {
		return nil
	}
	return time.After(d)
}
func (m *Manager) terminate(u *Unit, p *process, d time.Duration) error {
	m.mu.Unlock()
	defer p.control.Close()
	p.control.Write([]byte{1})
	var tree syscall.WaitStatus
	var expired bool
	select {
	case tree = <-p.tree:
	case <-timeout(d):
		expired = true
		p.control.Write([]byte{2})
		tree = <-p.tree
	}
	<-p.done
	m.mu.Lock()
	if tree != 0 || !p.reported {
		u.result = "resources"
		return errTree
	}
	if expired {
		u.result = "timeout"
		return errors.New("stop timeout")
	}
	return nil
}
func (m *Manager) execStop(u *Unit, c *Config, log *os.File) error {
	u.set("deactivating", "stop")
	for _, argv := range c.stop {
		p, e := m.spawn(u, c, argv, log)
		if e != nil {
			u.result = "exit-code"
			return e
		}
		m.mu.Unlock()
		select {
		case <-p.done:
			m.mu.Lock()
			if err := m.terminate(u, p, c.stopTimeout); err != nil {
				return err
			}
			if p.status != 0 {
				u.result = "exit-code"
				if p.status.Signaled() {
					u.result = "signal"
				}
				return fmt.Errorf("ExecStop status %d", p.status)
			}
		case <-timeout(c.stopTimeout):
			m.mu.Lock()
			if err := m.terminate(u, p, c.stopTimeout); err != nil {
				return err
			}
			u.result = "timeout"
			return errors.New("ExecStop timeout")
		}
	}
	return nil
}
func (u *Unit) record(s syscall.WaitStatus, simple bool) error {
	u.code = 1
	u.status = s.ExitStatus()
	if s.Signaled() {
		u.code = 2
		u.status = int(s.Signal())
		switch s.Signal() {
		case syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT, syscall.SIGPIPE:
			if simple {
				return nil
			}
		}
		u.result = "signal"
	} else if u.status != 0 {
		u.result = "exit-code"
	} else {
		return nil
	}
	return fmt.Errorf("%s %d", u.result, u.status)
}
func (m *Manager) invoke(u *Unit, c *Config, log *os.File) error {
	simple := c.kind == "simple"
	for _, argv := range c.start {
		p, e := m.spawn(u, c, argv, log)
		if simple {
			u.startJob.finish(nil)
		}
		if e != nil {
			u.result = "exit-code"
			u.code = 1
			u.status = 203
			if strings.HasPrefix(e.Error(), "CHDIR:") {
				u.status = 200
			}
			KernelPrintf(log, u.name, 0, "%v", e)
			return e
		}
		u.pid = p.pid
		var deadline <-chan time.Time
		if simple {
			u.set("active", "running")
			if u.finite {
				u.finite = false
				m.reconcile()
			}
		} else {
			deadline = timeout(c.startTimeout)
		}
		m.mu.Unlock()
		select {
		case <-p.done:
			m.mu.Lock()
			u.pid = 0
			if !p.reported {
				return m.terminate(u, p, c.stopTimeout)
			}
			e = u.record(p.status, simple)
			if simple && (e != nil || !c.remain) {
				if stopErr := m.execStop(u, c, log); stopErr != nil && e == nil {
					e = stopErr
				}
			}
			if err := m.terminate(u, p, c.stopTimeout); err != nil {
				return err
			}
			if e != nil {
				return e
			}
		case <-u.cancel:
			m.mu.Lock()
			if simple {
				e = m.execStop(u, c, log)
			}
			cleanup := m.terminate(u, p, c.stopTimeout)
			u.pid = 0
			result := u.result
			var exit error
			if p.reported {
				exit = u.record(p.status, simple)
			}
			if cleanup != nil {
				u.result = result
				return cleanup
			}
			if e != nil {
				u.result = result
			} else if simple {
				e = exit
			}
			if !simple {
				u.result = "interrupted"
				u.startJob.finish(errors.New(u.result))
			}
			return e
		case <-deadline:
			m.mu.Lock()
			cleanup := m.terminate(u, p, c.stopTimeout)
			u.pid = 0
			if p.reported {
				u.record(p.status, simple)
			}
			if cleanup == errTree {
				u.result = "resources"
				return cleanup
			}
			u.result = "timeout"
			return errors.New("start timeout")
		}
	}
	if !simple && !c.remain {
		return m.execStop(u, c, log)
	}
	if c.remain {
		u.set("active", "exited")
		u.startJob.finish(nil)
		u.finite = false
		m.reconcile()
		m.mu.Unlock()
		<-u.cancel
		m.mu.Lock()
		return m.execStop(u, c, log)
	}
	return nil
}
func (m *Manager) stopService(u *Unit) error {
	if !u.active() {
		if u.stopJob != nil && u.stopJob.err == errTree {
			return errTree
		}
		u.set("inactive", "dead")
		return nil
	}
	if !u.stopping() {
		close(u.cancel)
		u.set("deactivating", "stop")
	}
	return m.wait(u.stopJob)
}
