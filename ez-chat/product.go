package main

// Which product this EZ Chat ships in. The default is EZGG Live (the portable
// OBS bundle). The standalone OBS plugin builds with
// -ldflags "-X main.product=plugin": its settings live in the user's AppData
// (the plugin is installed under Program Files), updates come from the
// plugin's own releases, and the EZGG Live setup wizard is left out.

import (
	"os"
	"path/filepath"
)

var product = "live"

func pluginBuild() bool { return product == "plugin" }

func productName() string {
	switch {
	case !pluginBuild():
		return "EZGG Live"
	case lite:
		return "EZGG Multi-Stream Chat Lite"
	}
	return "EZGG Multi-Stream Chat"
}

// releasesRepo is the GitHub repo whose releases bring updates.
func releasesRepo() string {
	if pluginBuild() {
		return "TheMishez/EZGG-Multi-Stream-Chat-Plugin"
	}
	return "TheMishez/EZ-Broadcast"
}

// installerPrefix is the start of this product's installer's file name in a
// release (lowercase).
func installerPrefix() string {
	switch {
	case !pluginBuild():
		return "ezgg-live-setup"
	case lite:
		return "ezgg-multi-stream-chat-lite-setup"
	}
	return "ezgg-multi-stream-chat-setup"
}

// dataDir is where settings, events, goals and uploads are kept: next to the
// exe in EZGG Live, %APPDATA%\EZGG Multi-Stream Chat for the plugin (Full and
// Lite share it, so switching keeps your settings).
func dataDir(exeDir string) string {
	if !pluginBuild() {
		return exeDir
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return exeDir
	}
	d := filepath.Join(base, "EZGG Multi-Stream Chat")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return exeDir
	}
	return d
}
