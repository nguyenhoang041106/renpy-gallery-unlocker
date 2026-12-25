//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
)

// runningIn names the programs started from a folder. On Linux a game made
// for Windows or run by a shared Ren'Py is seen by its command line.
func runningIn(folder string) ([]string, error) {
	list, err := filepath.Glob("/proc/[0-9]*")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range list {
		exe, _ := os.Readlink(filepath.Join(p, "exe"))
		if inside(folder, exe) {
			out = append(out, filepath.Base(exe))
			continue
		}
		line, _ := os.ReadFile(filepath.Join(p, "cmdline"))
		for _, arg := range strings.Split(string(line), "\x00") {
			if filepath.IsAbs(arg) && (arg == folder || inside(folder, arg)) && strings.Contains(string(line), "renpy") {
				out = append(out, filepath.Base(exe))
				break
			}
		}
	}
	return out, nil
}
