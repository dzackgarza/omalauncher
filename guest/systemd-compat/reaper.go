package main

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
)

type ProcessReaper struct {
	mu       *sync.Mutex
	handlers map[int]func(syscall.WaitStatus)
}

func NewProcessReaper(mu *sync.Mutex) *ProcessReaper {
	return &ProcessReaper{
		mu: mu, handlers: make(map[int]func(syscall.WaitStatus)),
	}
}

func (r *ProcessReaper) Register(pid int, handler func(syscall.WaitStatus)) {
	if pid <= 0 || handler == nil {
		return
	}
	r.handlers[pid] = handler
}

func (r *ProcessReaper) Start() {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGCHLD)
	go func() {
		for range ch {
			r.mu.Lock()
			for {
				var status syscall.WaitStatus
				pid, err := syscall.Wait4(-1, &status, syscall.WNOHANG, nil)
				if pid <= 0 {
					if err == syscall.EINTR {
						continue
					}
					break
				}
				r.handleExit(pid, status)
			}
			r.mu.Unlock()
		}
	}()
}

func (r *ProcessReaper) handleExit(pid int, status syscall.WaitStatus) {
	handler := r.handlers[pid]
	delete(r.handlers, pid)
	if handler != nil {
		handler(status)
	}
}
