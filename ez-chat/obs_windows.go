//go:build windows

package main

import (
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const createNoWindow = 0x08000000

// waitForOBSGone keeps EZ Chat alive while any OBS process is running. OBS
// relaunches itself after some settings changes, so the process we started
// can exit while OBS is still open.
func waitForOBSGone() {
	for obsRunning() {
		time.Sleep(5 * time.Second)
	}
}

func obsRunning() bool {
	cmd := exec.Command("tasklist", "/FI", "IMAGENAME eq obs64.exe", "/NH", "/FO", "CSV")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.Output()
	return err == nil && strings.Contains(strings.ToLower(string(out)), "obs64.exe")
}

// gpuNames lists the graphics cards, for picking the stream encoder.
func gpuNames() []string {
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		"Get-CimInstance Win32_VideoController | ForEach-Object { $_.Name }")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var names []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			names = append(names, l)
		}
	}
	return names
}

// openBrowser opens a web page in the user's default browser.
func openBrowser(url string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd.Start()
}
