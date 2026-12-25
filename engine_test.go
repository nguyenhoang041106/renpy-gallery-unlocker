package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// These tests start the real Ren'Py engine with the made-up game and ask it
// what is locked. They need Linux, xvfb and Ubuntu's renpy package:
//
//	ENGINE=1 go test -run Engine .
//
// ENGINE834 can name a program that runs a newer Ren'Py with the folder of a
// game, for instance one in another copy of Ubuntu.

type engine struct {
	t          *testing.T
	newer      bool
	game, home string
}

type answer struct {
	Buttons, Replays map[string]bool
	Images           map[string][]bool
	Coins            int

	// The second game answers with these.
	Shown, Album []string
	Trips        int
	Vault, Extra any
	Supporter    any
	Version      string
}

func (e *engine) run(mode string) answer {
	e.t.Helper()
	out := filepath.Join(e.t.TempDir(), "out.json")
	cmd := exec.Command("timeout", "60", "xvfb-run", "-a", "-s", "-screen 0 1024x768x24",
		"/usr/bin/python3.12", "-s", "/usr/games/renpy", e.game, "run")
	if e.newer {
		cmd = exec.Command(os.Getenv("ENGINE834"), e.game)
	}
	cmd.Env = append(os.Environ(), "HOME="+e.home, "SDL_AUDIODRIVER=dummy", "PROBE_OUT="+out, "PROBE_MODE="+mode)
	log, _ := cmd.CombinedOutput()
	b, err := os.ReadFile(out)
	if err != nil {
		e.t.Fatalf("the engine gave no answer: %s", log)
	}
	var a answer
	if err := json.Unmarshal(b, &a); err != nil {
		e.t.Fatal(err)
	}
	return a
}

func (a answer) open() (n int) {
	for _, list := range a.Images {
		for _, open := range list {
			if open {
				n++
			}
		}
	}
	for _, open := range a.Replays {
		if open {
			n++
		}
	}
	return n
}

func newEngine(t *testing.T, files map[string]string) (*engine, *Tool, *Game) {
	t.Helper()
	for _, n := range harbourImages {
		files["game/images/"+n+".png"] = string(readFile(t, "testgame/game/images/"+n+".png"))
	}
	return startEngine(t, files, "tools/probe.rpy", false)
}

func startEngine(t *testing.T, files map[string]string, probe string, newer bool) (*engine, *Tool, *Game) {
	t.Helper()
	if os.Getenv("ENGINE") == "" {
		t.Skip("set ENGINE=1 to run it")
	}
	if newer && os.Getenv("ENGINE834") == "" {
		t.Skip("set ENGINE834 to run it")
	}
	t.Parallel()
	files["game/zz_probe.rpy"] = string(readFile(t, probe))
	e := &engine{t: t, newer: newer, game: write(t, files), home: t.TempDir()}
	tool := &Tool{
		Places:  Places{GOOS: "linux", Env: func(k string) string { return map[string]string{"HOME": e.home}[k] }},
		Backups: filepath.Join(t.TempDir(), "backups"),
		Running: runningIn,
	}
	return e, tool, scan(t, e.game)
}

const everything = 5 + 2 // pictures and scenes in the made-up game

func TestEngineUnlockOpensAndUndoLocks(t *testing.T) { unlocksAndUndoes(t, false) }

func TestEngine834UnlockOpensAndUndoLocks(t *testing.T) { unlocksAndUndoes(t, true) }

func unlocksAndUndoes(t *testing.T, newer bool) {
	files := harbour(t)
	for _, n := range harbourImages {
		files["game/images/"+n+".png"] = string(readFile(t, "testgame/game/images/"+n+".png"))
	}
	e, tool, g := startEngine(t, files, "tools/probe.rpy", newer)
	before := e.run("play")
	if before.open() != 1 || before.Coins != 7 {
		t.Fatalf("before: %+v", before)
	}
	r, err := tool.Unlock(g, Choice{true, true, true})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Files) != 3 {
		t.Errorf("%d copies changed, want 3", len(r.Files))
	}
	if after := e.run(""); after.open() != everything || after.Coins != 7 {
		t.Fatalf("after the unlock: %+v", after)
	}
	if err := tool.Undo(g, false); err != nil {
		t.Fatal(err)
	}
	if undone := e.run(""); !reflect.DeepEqual(undone, before) {
		t.Fatalf("after undo: %+v, want %+v", undone, before)
	}
}

func TestEnginePackedGameKeepsLaterProgress(t *testing.T) {
	packed := map[string]string{}
	for _, n := range []string{"options", "script", "gallery"} {
		packed[n+".rpyc"] = string(readFile(t, "testdata/compiled/"+n+".rpyc"))
	}
	e, tool, g := newEngine(t, map[string]string{"game/archive.rpa": pack("RPA-3.0", packed)})
	e.run("play")
	if _, err := tool.Unlock(g, Choice{true, true, true}); err != nil {
		t.Fatal(err)
	}
	if a := e.run("play-boat"); a.open() != everything || a.Coins != 9 {
		t.Fatalf("after the unlock: %+v", a)
	}
	if st, err := tool.Status(g); err != nil || !st.PlayedSince {
		t.Fatalf("status %+v, %v", st, err)
	}
	if err := tool.Undo(g, false); err != nil {
		t.Fatal(err)
	}
	if a := e.run(""); a.open() != 1 || a.Coins != 9 {
		t.Fatalf("after undo: %+v", a)
	}
}

// Shows that the signature matters: the engine drops a file without a good one.
func TestEngineIgnoresAWrongSignature(t *testing.T) {
	e, tool, g := newEngine(t, harbour(t))
	e.run("play")
	if _, err := tool.Unlock(g, Choice{true, true, true}); err != nil {
		t.Fatal(err)
	}
	copies, _, err := tool.load(g)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range copies {
		i := bytes.LastIndexByte(c.data, ' ')
		bad := bytes.Clone(c.data)
		bad[i+5] ^= 1
		os.WriteFile(c.path, bad, 0o644)
	}
	if a := e.run(""); a.open() != 0 || a.Coins != 0 {
		t.Fatalf("the engine used it: %+v", a)
	}
}

func TestEngineOpensTheGamesOwnMarks(t *testing.T) { opensOwnMarks(t, "8.1.3") }

func TestEngine834OpensTheGamesOwnMarks(t *testing.T) { opensOwnMarks(t, "8.3.4") }

func opensOwnMarks(t *testing.T, version string) {
	files := map[string]string{}
	for _, n := range []string{"options.rpyc", "script.rpyc"} {
		files["game/"+n] = string(readFile(t, "testdata/own-"+version+"/"+n))
	}
	e, tool, g := startEngine(t, files, "tools/probe_own.rpy", version == "8.3.4")
	before := e.run("play")
	if !strings.HasPrefix(before.Version, version) || len(before.Album) != 0 || before.Replays["station"] || before.Trips != 3 {
		t.Fatalf("before: %+v", before)
	}
	if _, err := tool.Unlock(g, Choice{Locks: true}); err != nil {
		t.Fatal(err)
	}
	a := e.run("")
	for _, line := range []string{"The station", "The tunnel", "tunnel", "bridge", "North", "South", "River"} {
		if !slices.Contains(a.Shown, line) {
			t.Errorf("%q is not in the album: %q", line, a.Shown)
		}
	}
	if !a.Replays["station"] || !a.Replays["tunnel"] || a.Trips != 3 || a.Vault != before.Vault || a.Extra != before.Extra || a.Supporter != before.Supporter {
		t.Errorf("after the unlock: %+v", a)
	}
	if err := tool.Undo(g, false); err != nil {
		t.Fatal(err)
	}
	if a := e.run(""); !reflect.DeepEqual(a, before) {
		t.Errorf("after undo: %+v, want %+v", a, before)
	}
}
