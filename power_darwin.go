package main

import (
	"golang.org/x/sys/unix"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

const suffix = ""

func awake() (func(), error) {
	c := exec.Command("/usr/bin/caffeinate", "-di", "-w", strconv.Itoa(os.Getpid()))
	if err := c.Start(); err != nil {
		return nil, err
	}
	pulse := func() {
		p := exec.Command("/usr/bin/caffeinate", "-u", "-t", "1")
		if p.Start() == nil {
			go p.Wait()
		}
	}
	pulse()
	return func() { pulse(); _ = c.Process.Kill(); _ = c.Wait() }, nil
}
func detach(c *exec.Cmd) error { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}; return c.Start() }
func owner() int {
	p := os.Getppid()
	for i := 0; i < 6 && p > 1; i++ {
		b, e := exec.Command("/bin/ps", "-p", strconv.Itoa(p), "-o", "ppid=,comm=").Output()
		if e != nil {
			break
		}
		s := strings.TrimSpace(string(b))
		k := strings.IndexAny(s, " \t")
		if k < 0 || !skip(strings.TrimSpace(s[k:])) {
			return p
		}
		p, _ = strconv.Atoi(s[:k])
	}
	return 0
}
func exited(pid int) <-chan struct{} {
	if pid <= 1 {
		return nil
	}
	ch := make(chan struct{})
	q, e := unix.Kqueue()
	if e != nil {
		return nil
	}
	go func() {
		defer unix.Close(q)
		defer close(ch)
		change := []unix.Kevent_t{{Ident: uint64(pid), Filter: unix.EVFILT_PROC, Flags: unix.EV_ADD, Fflags: unix.NOTE_EXIT}}
		for {
			_, e := unix.Kevent(q, change, make([]unix.Kevent_t, 1), nil)
			if e != unix.EINTR {
				return
			}
		}
	}()
	return ch
}
func alive(pid int) bool { return unix.Kill(pid, 0) == nil }
