package main

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestFindsGamesInCommonPlaces(t *testing.T) {
	top := write(t, map[string]string{
		"Steam/steamapps/common/One/game/script.rpyc":      "",
		"Steam/steamapps/common/Other/game/data.pak":       "",
		"Downloads/Two-1.0-pc/Two-1.0-pc/game/archive.rpa": "",
		"Downloads/deep/a/b/c/d/Hidden/game/script.rpyc":   "",
		"Downloads/node_modules/Three/game/script.rpy":     "",
		"Downloads/One/game/options.rpyc":                  "",
		"Downloads/One/game/images/inner/game/x.rpy":       "",
	})
	got := FindGames([]string{filepath.Join(top, "Steam", "steamapps", "common"), filepath.Join(top, "Downloads"),
		filepath.Join(top, "Downloads"), filepath.Join(top, "missing")})
	want := []string{
		filepath.Join(top, "Downloads", "One"),
		filepath.Join(top, "Steam", "steamapps", "common", "One"),
		filepath.Join(top, "Downloads", "Two-1.0-pc", "Two-1.0-pc"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestReadsSteamLibraryFolders(t *testing.T) {
	got := steamLibraries("\"libraryfolders\"\n{\n\t\"0\"\n\t{\n\t\t\"path\"\t\t\"C:\\\\Program Files (x86)\\\\Steam\"\n\t\t\"label\"\t\t\"\"\n\t}\n\t\"1\"\n\t{\n\t\t\"path\"\t\t\"D:\\\\Games\\\\Steam\"\n\t}\n}\n")
	if want := []string{`C:\Program Files (x86)\Steam`, `D:\Games\Steam`}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
