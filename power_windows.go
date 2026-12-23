package main

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"unsafe"
)

const suffix = ".exe"

func awake() (func(), error) {
	fn := windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")
	runtime.LockOSThread()
	if r, _, err := fn.Call(0x80000003); r == 0 {
		runtime.UnlockOSThread()
		return nil, err
	}
	return func() { fn.Call(3); fn.Call(0x80000000); runtime.UnlockOSThread() }, nil
}
func detach(c *exec.Cmd) error {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
	return c.Start()
}
func owner() int {
	h, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return os.Getppid()
	}
	defer windows.CloseHandle(h)
	p := windows.ProcessEntry32{}
	p.Size = uint32(unsafe.Sizeof(p))
	table := map[uint32]windows.ProcessEntry32{}
	for e = windows.Process32First(h, &p); e == nil; e = windows.Process32Next(h, &p) {
		table[p.ProcessID] = p
	}
	id := uint32(os.Getppid())
	for i := 0; i < 6 && id > 1; i++ {
		x, ok := table[id]
		if !ok {
			break
		}
		if !skip(windows.UTF16ToString(x.ExeFile[:])) {
			return int(id)
		}
		id = x.ParentProcessID
	}
	return 0
}
func exited(pid int) <-chan struct{} {
	if pid <= 1 {
		return nil
	}
	ch := make(chan struct{})
	h, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if e != nil {
		if e == windows.ERROR_INVALID_PARAMETER {
			close(ch)
			return ch
		}
		return nil
	}
	go func() { defer windows.CloseHandle(h); windows.WaitForSingleObject(h, windows.INFINITE); close(ch) }()
	return ch
}
func alive(pid int) bool {
	h, e := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if e != nil {
		return false
	}
	defer windows.CloseHandle(h)
	r, e := windows.WaitForSingleObject(h, 0)
	return e == nil && r == uint32(windows.WAIT_TIMEOUT)
}
