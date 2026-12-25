package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFindsEverySaveFolder(t *testing.T) {
	top := t.TempDir()
	game := &Game{Folder: filepath.Join(top, "games", "harbour"), SaveDir: "h-1"}
	os.MkdirAll(game.Folder, 0o755)
	env := map[string]string{"APPDATA": filepath.Join(top, "Roaming"), "HOME": filepath.Join(top, "home")}
	local := filepath.Join(game.Folder, "game", "saves")
	check := func(goos, root string) {
		t.Helper()
		p := Places{GOOS: goos, Env: func(k string) string { return env[k] }}
		want := []string{filepath.Join(root, "h-1"), local, filepath.Join(root, "h-1", "sync")}
		if got := p.SaveFolders(game); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %q, want %q", goos, got, want)
		}
		if got := p.Tokens(game); got != filepath.Join(root, "tokens") {
			t.Errorf("%s: keys in %q", goos, got)
		}
	}
	check("windows", filepath.Join(top, "Roaming", "RenPy"))
	check("linux", filepath.Join(top, "home", ".renpy"))
	check("darwin", filepath.Join(top, "home", "Library", "RenPy"))

	portable := filepath.Join(top, "Ren'Py Data")
	os.Mkdir(portable, 0o755)
	check("windows", portable)
	env["RENPY_PATH_TO_SAVES"] = filepath.Join(top, "chosen")
	check("windows", filepath.Join(top, "chosen"))

	game.SaveDir = ""
	p := Places{GOOS: "windows", Env: func(k string) string { return env[k] }}
	if got, want := p.SaveFolders(game), []string{local, filepath.Join(local, "sync")}; !reflect.DeepEqual(got, want) {
		t.Errorf("no save folder set: %q", got)
	}
}
