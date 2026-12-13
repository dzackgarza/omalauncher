package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func signalChildren(sig syscall.Signal) error {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return err
	}
	self := os.Getpid()
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 1 {
			continue
		}
		data, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if os.IsNotExist(err) || os.IsPermission(err) {
			continue
		}
		if err != nil {
			return err
		}
		end := strings.LastIndexByte(string(data), ')')
		if end < 0 {
			continue
		}
		fields := strings.Fields(string(data[end+1:]))
		if len(fields) < 2 {
			continue
		}
		parent, err := strconv.Atoi(fields[1])
		if err != nil || parent != self {
			continue
		}
		if err := syscall.Kill(pid, sig); err != nil && err != syscall.ESRCH {
			return err
		}
	}
	return nil
}

func superviseTree(args []string) error {
	control := os.NewFile(3, "manager")
	defer control.Close()
	unix.CloseOnExec(3)
	unix.CloseOnExec(4)
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		return err
	}
	exits := make(chan os.Signal, 1)
	signal.Notify(exits, syscall.SIGCHLD)
	inherited := make(chan os.Signal, 1)
	for _, sig := range []syscall.Signal{
		syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM,
		syscall.SIGUSR1, syscall.SIGUSR2,
		syscall.SIGTSTP, syscall.SIGTTIN, syscall.SIGTTOU,
	} {
		if signal.Ignored(sig) {
			signal.Notify(inherited, sig)
		}
	}
	signal.Ignore(syscall.SIGPIPE)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer cmd.Process.Release()
	mainPID := cmd.Process.Pid
	fmt.Fprintln(control, mainPID)
	requests := make(chan syscall.Signal, 2)
	go func() {
		var buf [1]byte
		if _, err := control.Read(buf[:]); err == nil {
			requests <- syscall.SIGTERM
			control.Read(buf[:])
		}
		requests <- syscall.SIGKILL
	}()
	var sig syscall.Signal
	var scan <-chan time.Time
	for {
		select {
		case sig = <-requests:
			scan = time.After(50 * time.Millisecond)
		case <-exits:
		case <-scan:
			scan = time.After(50 * time.Millisecond)
		}
		for {
			var status syscall.WaitStatus
			pid, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
			if err == syscall.EINTR {
				continue
			}
			if err == syscall.ECHILD {
				return nil
			}
			if err != nil {
				return err
			}
			if pid == 0 {
				break
			}
			if pid == mainPID {
				fmt.Fprintln(control, uint32(status))
				mainPID = 0
			}
		}
		if sig != 0 {
			if mainPID > 0 {
				if err := syscall.Kill(-mainPID, sig); err != nil && err != syscall.ESRCH {
					return err
				}
			}
			if mainPID == 0 {
				if err := signalChildren(sig); err != nil {
					return err
				}
			}
		}
	}
}
