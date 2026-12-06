//go:build !windows

package main

import "os/exec"

func waitForOBSGone() {}

func openBrowser(url string) error {
	return exec.Command("xdg-open", url).Start()
}
