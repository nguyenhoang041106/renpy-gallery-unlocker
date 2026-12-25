package main

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// write makes files below a new folder; names use forward slashes.
func write(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

var harbourImages = []string{"bg harbour", "cg boat", "cg crab", "cg lighthouse day", "cg lighthouse night", "cg sunrise"}

// harbour is the test game as a player gets it: compiled scripts, no source.
func harbour(t *testing.T) map[string]string {
	files := map[string]string{"Harbour.exe": "", "renpy/common/x.rpyc": "not read"}
	for _, n := range []string{"options", "script", "gallery"} {
		files["game/"+n+".rpyc"] = string(readFile(t, "testdata/compiled/"+n+".rpyc"))
	}
	for _, n := range harbourImages {
		files["game/images/"+n+".png"] = ""
	}
	return files
}

func scan(t *testing.T, dir string) *Game {
	t.Helper()
	g, err := ScanGame(dir)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func checkHarbour(t *testing.T, g *Game) {
	t.Helper()
	if g.Name != "A Day at the Harbour" || g.SaveDir != "harbour-test-1700000000" {
		t.Errorf("name %q, saves in %q", g.Name, g.SaveDir)
	}
	if want := []string{"cg boat", "cg crab", "cg lighthouse day", "cg lighthouse night", "cg sunrise"}; !reflect.DeepEqual(g.Pictures, want) {
		t.Errorf("pictures %q", g.Pictures)
	}
	if want := []string{"beach", "lighthouse"}; !reflect.DeepEqual(g.Scenes, want) {
		t.Errorf("scenes %q", g.Scenes)
	}
	if g.AllPictures || g.AllScenes || len(g.Notes) != 0 {
		t.Errorf("unexpected: %v %v %q", g.AllPictures, g.AllScenes, g.Notes)
	}
}

func TestScansACompiledGame(t *testing.T) {
	dir := write(t, harbour(t))
	checkHarbour(t, scan(t, dir))
	// The game folder inside it and the program file work too.
	checkHarbour(t, scan(t, filepath.Join(dir, "game")))
	checkHarbour(t, scan(t, filepath.Join(dir, "Harbour.exe")))
}

func TestScansSourceFiles(t *testing.T) {
	g, err := ScanGame("testgame")
	if err != nil {
		t.Fatal(err)
	}
	checkHarbour(t, g)
}

// pack puts files into one archive, in the way Ren'Py's own builder does.
func pack(version string, files map[string]string) string {
	const key = 0x42424242
	var body, index bytes.Buffer
	head := map[string]int{"RPA-3.0": 40, "RPA-2.0": 25}[version]
	index.WriteString("\x80\x02}(")
	for name, text := range files {
		off, size := head+body.Len(), len(text)
		if version == "RPA-3.0" {
			off, size = off^key, size^key
		}
		body.WriteString(text)
		index.Write(textStep(name))
		index.WriteString("](J" + le32(off) + "J" + le32(size) + "U\x00\x87e")
	}
	index.WriteString("u.")
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(index.Bytes())
	w.Close()
	h := fmt.Sprintf("RPA-3.0 %016x %08x\n", head+body.Len(), key)
	if version == "RPA-2.0" {
		h = fmt.Sprintf("RPA-2.0 %016x\n", head+body.Len())
	}
	return h + strings.Repeat(" ", head-len(h)) + body.String() + z.String()
}

func le32(n int) string { return string([]byte{byte(n), byte(n >> 8), byte(n >> 16), byte(n >> 24)}) }

func TestScansPackedGames(t *testing.T) {
	for _, version := range []string{"RPA-3.0", "RPA-2.0"} {
		packed := map[string]string{}
		for name, text := range harbour(t) {
			if n, ok := strings.CutPrefix(name, "game/"); ok {
				packed[n] = text
			}
		}
		checkHarbour(t, scan(t, write(t, map[string]string{"game/archive.rpa": pack(version, packed)})))
	}
}

func TestDoesNotOpenUnknownArchives(t *testing.T) {
	_, err := ScanGame(write(t, map[string]string{"game/data.rpa": "ZiX-12B something", "game/x.png": ""}))
	if err == nil || !strings.Contains(err.Error(), "data.rpa") {
		t.Errorf("got %v", err)
	}
}

func TestSaysWhenAFolderIsNoGame(t *testing.T) {
	for _, dir := range []string{"", t.TempDir(), filepath.Join(t.TempDir(), "nothing")} {
		if _, err := ScanGame(dir); err == nil {
			t.Errorf("%q was accepted", dir)
		}
	}
}

func source(t *testing.T, script string) *Game {
	t.Helper()
	return scan(t, write(t, map[string]string{
		"game/images/cg/CG One.png": "", "game/images/cg two@2.jpg": "", "game/images/notes.txt": "", "game/images/cg/cg three.webp": "",
		"game/script.rpy": "define config.save_directory = 'x-1'\nlabel start:\n    return\nlabel end_a(x=1):\n    return\nlabel _hidden:\n    return\n" + script}))
}

func TestReadsCalls(t *testing.T) {
	for _, c := range []struct {
		name, script    string
		pictures        string
		scenes          string
		allPics, allSce bool
		notes           int
	}{
		{"several in one call", `init python:
    g.unlock_image("cg one",  'cg two') # "cg three"`, "cg one,cg two", "", false, false, 0},
		{"over two lines", "init python:\n    g.unlock_image(\n        \"cg \"\n        \"one\")", "cg one", "", false, false, 0},
		{"loop", "init python:\n    for i in names:\n        g.unlock_image(i)", "cg one,cg three,cg two", "", true, false, 0},
		{"built name", `init python:
    g.unlock_image("cg %s" % i)`, "cg one,cg three,cg two", "", true, false, 0},
		{"replay by name", `screen r():
    textbutton "A" action Replay("end_a", locked=False)`, "", "end_a", false, false, 0},
		{"replay in a loop", "screen r():\n    for i in ends:\n        textbutton i action Replay(i)", "", "end_a,start", false, true, 0},
		{"replay of a missing scene", `screen r():
    textbutton "A" action Replay("gone")`, "", "", false, false, 0},
		{"own lock", `screen r():
    textbutton "A" action Replay("end_a", locked=not persistent.a)`, "", "end_a", false, false, 1},
		{"own condition", `init python:
    g.condition("persistent.done")`, "", "", false, false, 1},
		{"checks", `screen r():
    if renpy.seen_image("cg one") and renpy.seen_label("end_a"):
        text "x"`, "cg one", "end_a", false, false, 0},
		{"not a gallery", `init python:
    achievement.unlock("first")
    def unlock(x):
        pass`, "", "", false, false, 0},
		{"words in the story", "label talk:\n    \"Don't Replay(it) # or 'unlock_image(\"\n    \"g.unlock_image('cg one') is only said here\"", "", "", false, false, 0},
	} {
		g := source(t, c.script)
		if strings.Join(g.Pictures, ",") != c.pictures || strings.Join(g.Scenes, ",") != c.scenes ||
			g.AllPictures != c.allPics || g.AllScenes != c.allSce || len(g.Notes) != c.notes {
			t.Errorf("%s: pictures %q (all %v), scenes %q (all %v), notes %q", c.name, g.Pictures, g.AllPictures, g.Scenes, g.AllScenes, g.Notes)
		}
	}
}

func TestSaveFolderNames(t *testing.T) {
	for line, want := range map[string]string{
		`define config.save_directory = "a-1"`:                    "a-1",
		"init python:\n    config.save_directory = 'b-2'":         "b-2",
		"define config.save_directory = None":                     "",
		"define config.name = 'x'":                                "",
		"init -1 python hide:\n    config.save_directory = \"c\"": "c",
	} {
		g := scan(t, write(t, map[string]string{"game/options.rpy": line + "\n"}))
		if g.SaveDir != want {
			t.Errorf("%s: %q", line, g.SaveDir)
		}
	}
	for _, bad := range []string{`define config.save_directory = "a" + b`, `define config.save_directory = "../../x"`} {
		if g, err := ScanGame(write(t, map[string]string{"game/options.rpy": bad + "\n"})); err == nil {
			t.Errorf("%s: accepted as %q", bad, g.SaveDir)
		}
	}
}
