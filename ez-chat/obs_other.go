//go:build !windows

package main

import "os/exec"

func waitForOBSGone() {}

func obsRunning() bool { return false }

func gpuNames() []string { return nil }

func openBrowser(url string) error {
	return exec.Command("xdg-open", url).Start()
}
