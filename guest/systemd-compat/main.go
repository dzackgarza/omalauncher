package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"golang.org/x/sys/unix"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const socketDir = "run/oma-initd"

type Request struct {
	V          int      `json:"v"`
	Generation string   `json:"generation"`
	ID         int64    `json:"id"`
	Action     string   `json:"action"`
	Mode       string   `json:"mode"`
	Args       []string `json:"args"`
}
type Event struct {
	V          int    `json:"v"`
	Generation string `json:"generation"`
	Revision   uint64 `json:"revision"`
	Mode       string `json:"mode"`
	Deferred   *int64 `json:"deferredUsec"`
	Wake       *int64 `json:"wakeUsec"`
	Pending    int    `json:"pending"`
	Ack        int64  `json:"ack"`
}
type subscriber struct {
	events    chan Event
	last, ack int64
}

func (m *Manager) publish() {
	m.event.Revision++
	for sub := range m.subscribers {
		e := m.event
		e.Ack = sub.ack
		sub.ack = 0
		select {
		case sub.events <- e:
		default:
			delete(m.subscribers, sub)
			close(sub.events)
		}
	}
}
func (m *Manager) subscribe(w io.Writer) *subscriber {
	s := &subscriber{events: make(chan Event, 64)}
	m.subscribers[s] = true
	go func() {
		if m.hostWake && w == os.Stdout {
			defer m.hostLost()
		}
		enc := json.NewEncoder(w)
		for e := range s.events {
			if err := enc.Encode(e); err != nil {
				fmt.Fprintln(os.Stderr, err)
				break
			}
		}
	}()
	return s
}
func modeOK(s string) bool { return s == "finite" || s == "continuous" }
func (m *Manager) control(s *subscriber, r Request) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing && r.Action != "shutdown" || !m.subscribers[s] || r.V != 1 || r.Generation != m.event.Generation || r.ID <= s.last || r.Args != nil || r.Action != "mode" && r.Mode != "" {
		return false
	}
	switch r.Action {
	case "mode":
		if !modeOK(r.Mode) {
			return false
		}
		if m.event.Mode != r.Mode {
			m.event.Mode = r.Mode
			if r.Mode == "finite" {
				for _, u := range m.units {
					if !timer(u.name) && u.auto && u.active() {
						if !u.stopping() {
							close(u.cancel)
							u.set("deactivating", "stop")
						}
					}
				}
				for _, u := range m.units {
					if u.auto && u.stopJob != nil {
						if err := m.wait(u.stopJob); err != nil {
							fmt.Fprintln(os.Stderr, u.name, err)
							m.shutdownErr = err
							m.shutdown(true)
							return true
						}
						u.auto = false
					}
				}
			} else {
				m.autostart(false)
			}
		}
	case "clock":
		m.timeChange()
	case "reconcile":
	case "cancel":
		for _, u := range m.units {
			if u.finite && !u.stopping() {
				close(u.cancel)
			}
		}
	case "shutdown", "sleep":
		m.shutdown(r.Action == "sleep")
		return true
	default:
		return false
	}
	s.last = r.ID
	s.ack = r.ID
	m.reconcile()
	return true
}
func (m *Manager) hostLost() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.shutdown(true)
}

type hostInput struct{}

func (hostInput) Read(buf []byte) (int, error) {
	p := []unix.PollFd{{Fd: int32(os.Stdin.Fd()), Events: unix.POLLIN}, {Fd: int32(os.Stdout.Fd())}}
	for {
		_, err := unix.Poll(p, -1)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return 0, err
		}
		if p[0].Revents&unix.POLLIN == 0 {
			return 0, io.EOF
		}
		return os.Stdin.Read(buf)
	}
}
func (m *Manager) shutdown(sleep bool) {
	if !sleep {
		for _, u := range m.units {
			if timer(u.name) {
				u.set("inactive", "dead")
			}
		}
		if err := m.save(); err != nil {
			panic(err)
		}
	}
	if m.closing {
		return
	}
	m.closing = true
	if m.alarm != nil {
		m.armClock(0)
	}
	for _, u := range m.units {
		if !timer(u.name) && u.active() && !u.stopping() {
			close(u.cancel)
		}
	}
	for _, u := range m.units {
		if !timer(u.name) && u.stopJob != nil {
			if err := m.wait(u.stopJob); err != nil {
				m.shutdownErr = fmt.Errorf("%s: %w", u.name, err)
			}
		}
	}
	if e := m.save(); e != nil {
		panic(e)
	}
	close(m.done)
}
func kernelUID() (uint32, error) {
	if data, err := os.ReadFile("/proc/self/status"); err == nil {
		for _, line := range strings.Split(string(data), "\n") {
			if rest, ok := strings.CutPrefix(line, "Uid:"); ok {
				fields := strings.Fields(rest)
				if len(fields) >= 2 {
					realUID, err1 := strconv.ParseUint(fields[0], 10, 32)
					effUID, err2 := strconv.ParseUint(fields[1], 10, 32)
					if err1 == nil && err2 == nil {
						if realUID != effUID {
							return 0, errors.New("mismatched kernel UID")
						}
						return uint32(realUID), nil
					}
				}
			}
		}
	}
	pair, e := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if e != nil {
		return 0, e
	}
	defer unix.Close(pair[0])
	defer unix.Close(pair[1])
	cred, e := unix.GetsockoptUcred(pair[0], unix.SOL_SOCKET, unix.SO_PEERCRED)
	if e != nil {
		return 0, e
	}
	return cred.Uid, nil
}
func peer(c *net.UnixConn) error {
	raw, e := c.SyscallConn()
	if e != nil {
		return e
	}
	var cred *unix.Ucred
	var err error
	if e = raw.Control(func(fd uintptr) { cred, err = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED) }); e != nil {
		return e
	}
	if err != nil {
		return err
	}
	uid, err := kernelUID()
	if err != nil {
		return err
	}
	if cred.Uid != uid {
		return errors.New("foreign UID")
	}
	return nil
}
func decode(line []byte) (Request, error) {
	var r Request
	dec := json.NewDecoder(bytes.NewReader(line))
	dec.DisallowUnknownFields()
	e := dec.Decode(&r)
	if e == nil && dec.Decode(&struct{}{}) != io.EOF {
		e = errors.New("trailing input")
	}
	return r, e
}
func (m *Manager) readCommands(scanner *bufio.Scanner, s *subscriber) {
	for scanner.Scan() {
		r, e := decode(scanner.Bytes())
		if e != nil || !m.control(s, r) {
			fmt.Fprintln(os.Stderr, "rejected host request")
			continue
		}
	}
}
func (m *Manager) handleConn(c *net.UnixConn) {
	defer c.Close()
	if peer(c) != nil {
		return
	}
	scanner := bufio.NewScanner(c)
	if !scanner.Scan() {
		return
	}
	req, e := decode(scanner.Bytes())
	if e != nil || req.V != 1 {
		return
	}
	switch req.Action {
	case "command":
		json.NewEncoder(c).Encode(m.dispatch(req.Args))
	case "subscribe":
		m.mu.Lock()
		s := m.subscribe(c)
		s.events <- m.event
		m.mu.Unlock()
		m.readCommands(scanner, s)
		m.mu.Lock()
		if m.subscribers[s] {
			delete(m.subscribers, s)
			close(s.events)
		}
		m.mu.Unlock()
	}
}
func serve(root, socket, mode, boot, activation string, hostWake bool) error {
	initNative()
	if !modeOK(mode) || boot == "" {
		return errors.New("require --mode=finite|continuous and --boot-id")
	}
	fs, e := os.OpenRoot(root)
	if e != nil {
		return e
	}
	defer fs.Close()
	for _, dir := range []string{socketDir, "var/lib/oma-initd", "var/lib/systemd/timers", "var/log/oma-initd"} {
		if e := fs.MkdirAll(dir, 0700); e != nil {
			return e
		}
	}
	st, e := fs.Lstat(socketDir)
	if e != nil || !st.IsDir() || st.Mode().Perm() != 0700 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return errors.New("unsafe socket directory")
	}
	lock, e := fs.OpenFile(socketDir+"/lock", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	until := time.Now().Add(500 * time.Millisecond)
	for {
		e = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if e == nil {
			break
		}
		if e != unix.EWOULDBLOCK || time.Now().After(until) {
			return fmt.Errorf("manager lock: %w", e)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if e = unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); e != nil {
		return e
	}
	if st, e := os.Lstat(socket); e == nil {
		if st.Mode()&os.ModeSocket == 0 {
			return errors.New("control path occupied")
		}
		if e = os.Remove(socket); e != nil {
			return e
		}
	}
	listener, e := net.ListenUnix("unix", &net.UnixAddr{Name: socket, Net: "unix"})
	if e != nil {
		return e
	}
	defer listener.Close()
	if e = os.Chmod(socket, 0600); e != nil {
		return e
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	if hostWake {
		signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	}
	m := &Manager{fs: fs, units: map[string]*Unit{}, done: make(chan struct{}), boot: boot, activation: activation, hostWake: hostWake, event: Event{V: 1, Generation: id(), Mode: mode}, subscribers: map[*subscriber]bool{}}
	m.lock = lock
	fd, e := unix.TimerfdCreate(unix.CLOCK_REALTIME, unix.TFD_CLOEXEC)
	if e != nil {
		return e
	}
	m.alarm = os.NewFile(uintptr(fd), "calendar-clock")
	defer m.alarm.Close()
	zoneFD := -1
	if !hostWake {
		zoneFD, e = unix.InotifyInit1(unix.IN_CLOEXEC)
		if e != nil {
			return e
		}
		defer unix.Close(zoneFD)
		if _, e = unix.InotifyAddWatch(zoneFD, "/etc", unix.IN_CREATE|unix.IN_DELETE|unix.IN_MOVED_TO|unix.IN_MOVED_FROM|unix.IN_CLOSE_WRITE|unix.IN_ATTRIB); e != nil {
			return e
		}
	}
	m.mu.Lock()
	m.reaper = NewProcessReaper(&m.mu)
	m.reaper.Start()
	s := m.subscribe(os.Stdout)
	if e = m.restore(); e != nil {
		return e
	}
	m.reconcile()
	m.mu.Unlock()
	go m.watchClock()
	if zoneFD >= 0 {
		go m.watchZone(zoneFD)
	}
	if hostWake {
		go func() {
			m.readCommands(bufio.NewScanner(hostInput{}), s)
			m.hostLost()
		}()
	} else {
		go m.readCommands(bufio.NewScanner(os.Stdin), s)
	}
	go func() {
		for {
			c, e := listener.AcceptUnix()
			if e != nil {
				return
			}
			go m.handleConn(c)
		}
	}()
	select {
	case <-signals:
		m.mu.Lock()
		m.shutdown(false)
		m.mu.Unlock()
		<-m.done
	case <-m.done:
	}
	return m.shutdownErr
}
func client(socket string, args []string) (int, error) {
	c, e := net.DialUnix("unix", nil, &net.UnixAddr{Name: socket, Net: "unix"})
	if e != nil {
		return 1, e
	}
	defer c.Close()
	if e = peer(c); e != nil {
		return 1, e
	}
	if e = json.NewEncoder(c).Encode(Request{V: 1, Action: "command", Args: args}); e != nil {
		return 1, e
	}
	var r Response
	if e = json.NewDecoder(c).Decode(&r); e != nil {
		return 1, e
	}
	if r.Message != "" {
		fmt.Println(strings.TrimSuffix(r.Message, "\n"))
	}
	return r.Code, nil
}
func main() {
	root, fixture := os.LookupEnv("OMA_ROOT")
	if !fixture {
		root = "/"
	}
	isClient := filepath.Base(os.Args[0]) == "systemctl"
	uid, uidErr := kernelUID()
	if uidErr != nil || uid == 0 || !isClient && (uint32(os.Getuid()) != uid || os.Getuid() != os.Geteuid()) || !filepath.IsAbs(root) || fixture && filepath.Clean(root) == "/" {
		fmt.Fprintln(os.Stderr, "require real unprivileged UID and private absolute fixture root")
		os.Exit(1)
	}
	if !isClient && len(os.Args) == 2 && os.Args[1] == "--validate-migration" {
		if err := validateMigration(root); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if !isClient && len(os.Args) > 2 && os.Args[1] == "--subreaper" {
		if err := superviseTree(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	socket := filepath.Join(root, socketDir, "control")
	var e error
	code := 1
	if isClient {
		code, e = client(socket, os.Args[1:])
	} else {
		mode := flag.String("mode", "", "finite or continuous")
		boot := flag.String("boot-id", "", "host boot identifier")
		activation := flag.String("activation-id", "", "host activation identifier")
		hostWake := flag.Bool("host-wake", false, "internal host wake adapter available")
		flag.Parse()
		if flag.NArg() != 0 {
			flag.Usage()
			os.Exit(2)
		}
		os.Setenv("PATH", servicePath)
		e = serve(root, socket, *mode, *boot, *activation, *hostWake)
		if e == nil {
			code = 0
		}
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
	}
	os.Exit(code)
}
