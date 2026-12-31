package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Use the lifetime of the kernel object, not ownership by a Go OS thread.
// Both processes hold a reference so a rapid restart can't race an old cleanup.
func instanceLock() (windows.Handle, error) {
	name := windows.StringToUTF16Ptr(`Global\VirtualPeer.29bdfe36938b.Instance`)
	for i := 0; i < 60; i++ {
		h, e := windows.CreateMutex(nil, false, name)
		if e == nil {
			return h, nil
		}
		if h != 0 {
			windows.CloseHandle(h)
		}
		if e != windows.ERROR_ALREADY_EXISTS {
			return 0, e
		}
		time.Sleep(250 * time.Millisecond)
	}
	return 0, fmt.Errorf("VirtualPeer is already running or still cleaning up")
}

// Fast hint only. Deletion always goes through NetSecurity with both the
// exact managed name pattern and a matching description.
func hasManagedRules() bool {
	k, e := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules`, registry.QUERY_VALUE)
	if e != nil {
		return true
	}
	defer k.Close()
	names, e := k.ReadValueNames(-1)
	if e != nil {
		return true
	}
	for _, n := range names {
		n = strings.ToLower(n)
		if n == "virtualpeer.managed.tcp.29bdfe36938b" || strings.HasPrefix(n, "virtualpeer.managed.29bdfe36938b.") {
			return true
		}
	}
	return false
}

const guardArg = "--internal-firewall-guard"

type cleanupGuard struct {
	child *exec.Cmd
	pipe  *os.File
}

// The guard has no console and no listening socket. Its stdin reaches EOF
// even on TerminateProcess. The installer inherits the same write handle so
// cleanup cannot run while it is still adding firewall rules.
func startGuard(lock windows.Handle) (*cleanupGuard, error) {
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	read, write, e := os.Pipe()
	if e != nil {
		return nil, e
	}
	defer read.Close()
	readyR, readyW, e := os.Pipe()
	if e != nil {
		write.Close()
		return nil, e
	}
	defer readyR.Close()
	defer readyW.Close()
	if e = windows.SetHandleInformation(lock, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); e != nil {
		write.Close()
		return nil, e
	}
	defer windows.SetHandleInformation(lock, windows.HANDLE_FLAG_INHERIT, 0)
	cmd := exec.Command(exe, guardArg)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW, AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(lock)}}
	cmd.Stdin = read
	cmd.Stdout = readyW
	if e = cmd.Start(); e != nil {
		write.Close()
		return nil, e
	}
	readyW.Close()
	var ack [1]byte
	if _, e = io.ReadFull(readyR, ack[:]); e != nil || ack[0] != 1 {
		write.Close()
		cmd.Wait()
		return nil, fmt.Errorf("firewall guard did not start")
	}
	log.Printf("Firewall guard PID %d", cmd.Process.Pid)
	return &cleanupGuard{cmd, write}, nil
}
func (g *cleanupGuard) finish() error {
	g.pipe.Close()
	if e := g.child.Wait(); e != nil {
		log.Printf("Guard unavailable (%v), retrying cleanup", e)
		return clearRule()
	}
	log.Print("Managed firewall rules cleared")
	return nil
}
func guardMain() int {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return 2
	}
	st, e := os.Stdin.Stat()
	if e != nil || st.Mode()&os.ModeNamedPipe == 0 {
		return 2
	}
	if _, e = os.Stdout.Write([]byte{1}); e != nil {
		return 2
	}
	os.Stdout.Close()
	io.Copy(io.Discard, os.Stdin)
	for i := 0; i < 3; i++ {
		if clearRule() == nil {
			return 0
		}
		time.Sleep(time.Second)
	}
	return 1
}
