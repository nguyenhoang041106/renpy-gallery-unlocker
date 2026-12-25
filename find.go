package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// commonPlaces lists folders in which games are often kept.
func commonPlaces(goos string, env func(string) string) []string {
	home := env("USERPROFILE")
	if goos != "windows" {
		home = env("HOME")
	}
	out := []string{filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop"), filepath.Join(home, "Documents"), filepath.Join(home, "Games")}
	if goos != "windows" {
		return append(out, filepath.Join(home, ".local", "share", "Steam", "steamapps", "common"), filepath.Join(home, ".config", "itch", "apps"))
	}
	if d := env("OneDrive"); d != "" {
		out = append(out, filepath.Join(d, "Desktop"), filepath.Join(d, "Documents"))
	}
	out = append(out, filepath.Join(env("APPDATA"), "itch", "apps"))
	steam := filepath.Join(env("ProgramFiles(x86)"), "Steam")
	libraries, _ := os.ReadFile(filepath.Join(steam, "steamapps", "libraryfolders.vdf"))
	for _, dir := range append(steamLibraries(string(libraries)), steam) {
		out = append(out, filepath.Join(dir, "steamapps", "common"))
	}
	for _, d := range drives() {
		out = append(out, filepath.Join(d, "Games"), filepath.Join(d, "SteamLibrary", "steamapps", "common"))
	}
	return out
}

// drives lists the disks of a Windows PC, like C:\.
func drives() []string {
	var out []string
	for c := 'C'; c <= 'Z'; c++ {
		if _, err := os.Stat(string(c) + `:\`); err == nil {
			out = append(out, string(c)+`:\`)
		}
	}
	return out
}

var steamPath = regexp.MustCompile(`"path"\s+"([^"]+)"`)

func steamLibraries(text string) []string {
	var out []string
	for _, m := range steamPath.FindAllStringSubmatch(text, -1) {
		out = append(out, strings.ReplaceAll(m[1], `\\`, `\`))
	}
	return out
}

// FindGames looks for Ren'Py games a few folders deep.
func FindGames(places []string) []string {
	seen := map[string]bool{}
	out := []string{}
	left := 20000 // folders to look into, so that a large disk is no problem
	var look func(dir string, depth int)
	look = func(dir string, depth int) {
		if id := strings.ToLower(dir); seen[id] || left == 0 {
			return
		} else {
			seen[id] = true
		}
		left--
		if isGame(dir) {
			out = append(out, dir)
			return
		}
		if depth == 0 {
			return
		}
		list, _ := os.ReadDir(dir)
		for _, e := range list {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && e.Name() != "node_modules" {
				look(filepath.Join(dir, e.Name()), depth-1)
			}
		}
	}
	for _, p := range places {
		if filepath.IsAbs(p) {
			look(filepath.Clean(p), 3)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := strings.ToLower(filepath.Base(out[i])), strings.ToLower(filepath.Base(out[j]))
		return a < b || a == b && out[i] < out[j]
	})
	return out
}
