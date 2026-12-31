package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const childMarker = "--vp-uac-child"

func launchAdmin(config string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	args := []string{childMarker}
	for _, arg := range os.Args[1:] {
		args = append(args, windows.EscapeArg(arg))
	}
	if config != "" {
		args = append(args, windows.EscapeArg("-config="+config))
	}
	ptr := windows.StringToUTF16Ptr
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED|windows.COINIT_DISABLE_OLE1DDE); err == nil {
		defer windows.CoUninitialize()
	}
	err = windows.ShellExecute(0, ptr("runas"), ptr(exe), ptr(strings.Join(args, " ")), ptr(filepath.Dir(exe)), windows.SW_SHOWNORMAL)
	if err != nil {
		return fmt.Errorf("UAC cancelled or launch failed: %w", err)
	}
	fmt.Println("VirtualPeer launched in a separate administrator window. Check there for Ready and use Ctrl+C there to stop.")
	return nil
}
