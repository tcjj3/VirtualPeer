package main

import (
	"context"
	"fmt"
	"golang.org/x/sys/windows"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func powershell(script string) error { return runPS(script, nil) }
func runPS(script string, life *os.File) error {
	sys, e := windows.GetSystemDirectory()
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", "try { & ([scriptblock]::Create([Console]::In.ReadToEnd())) } catch { [Console]::Error.WriteLine($_); exit 1 }")
	cmd.Stdin = strings.NewReader(script)
	cmd.Dir = sys
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if life != nil {
		h := windows.Handle(life.Fd())
		if err := windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
			return err
		}
		defer windows.SetHandleInformation(h, windows.HANDLE_FLAG_INHERIT, 0)
		cmd.SysProcAttr.AdditionalInheritedHandles = []syscall.Handle{syscall.Handle(h)}
	}
	out, e := cmd.CombinedOutput()
	if len(out) > 0 {
		log.Println(strings.TrimSpace(string(out)))
	}
	if e != nil {
		return fmt.Errorf("firewall PowerShell: %w", e)
	}
	return nil
}
func clearRule() error {
	if err := powershell(preamble + "\nClearVP\nexit 0\n"); err != nil {
		return fmt.Errorf("%w; retry elevated with -cleanup-firewall", err)
	}
	log.Println("Managed firewall rule cleared")
	return nil
}
