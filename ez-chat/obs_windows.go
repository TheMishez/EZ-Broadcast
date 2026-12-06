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
	for {
		cmd := exec.Command("tasklist", "/FI", "IMAGENAME eq obs64.exe", "/NH", "/FO", "CSV")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		out, err := cmd.Output()
		if err != nil || !strings.Contains(strings.ToLower(string(out)), "obs64.exe") {
			return
		}
		time.Sleep(5 * time.Second)
	}
}

// openBrowser opens a web page in the user's default browser.
func openBrowser(url string) error {
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return cmd.Start()
}
