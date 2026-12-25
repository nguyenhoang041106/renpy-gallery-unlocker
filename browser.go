package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// showWindow opens the page. On Windows it prefers Edge's app mode, which has
// no address bar or tabs, and otherwise uses the default browser.
func showWindow(address string) error {
	if runtime.GOOS != "windows" {
		return exec.Command("xdg-open", address).Start()
	}
	for _, dir := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if os.Getenv(dir) == "" {
			continue
		}
		edge := filepath.Join(os.Getenv(dir), "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(edge); err == nil {
			if exec.Command(edge, "--app="+address).Start() == nil {
				return nil
			}
		}
	}
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", address).Start()
}

// showFolder opens a folder in the file manager.
func showFolder(path string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("explorer", path).Start()
	}
	return exec.Command("xdg-open", path).Start()
}
