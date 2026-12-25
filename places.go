package main

import (
	"os"
	"path/filepath"
)

// Places knows where Ren'Py keeps saves on each system.
type Places struct {
	GOOS string
	Env  func(string) string
}

// root is the folder with one save folder for each game.
func (p Places) root(g *Game) string {
	if dir := p.Env("RENPY_PATH_TO_SAVES"); dir != "" {
		return dir
	}
	for dir := g.Folder; ; dir = filepath.Dir(dir) {
		portable := filepath.Join(dir, "Ren'Py Data")
		if st, err := os.Stat(portable); err == nil && st.IsDir() {
			return portable
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	switch p.GOOS {
	case "windows":
		if dir := p.Env("APPDATA"); dir != "" {
			return filepath.Join(dir, "RenPy")
		}
		return filepath.Join(p.Env("USERPROFILE"), "RenPy")
	case "darwin":
		return filepath.Join(p.Env("HOME"), "Library", "RenPy")
	}
	return filepath.Join(p.Env("HOME"), ".renpy")
}

// SaveFolders lists every folder that can hold a copy of the progress file.
// The game reads them all and joins what they say.
func (p Places) SaveFolders(g *Game) []string {
	local := filepath.Join(g.Folder, "game", "saves")
	if g.SaveDir == "" {
		return []string{local, filepath.Join(local, "sync")}
	}
	own := filepath.Join(p.root(g), filepath.FromSlash(g.SaveDir))
	return []string{own, local, filepath.Join(own, "sync")}
}

// Tokens is the folder with the keys Ren'Py made on this PC.
func (p Places) Tokens(g *Game) string { return filepath.Join(p.root(g), "tokens") }

// inside reports whether a file is below a folder.
func inside(folder, file string) bool {
	rel, err := filepath.Rel(folder, file)
	return err == nil && rel != "." && filepath.IsLocal(rel)
}
