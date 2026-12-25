package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// These tests start the real Ren'Py engine with the made-up game and ask it
// what is locked. They need Linux, xvfb and Ubuntu's renpy package:
//
//	ENGINE=1 go test -run Engine .

type engine struct {
	t          *testing.T
	game, home string
}

type answer struct {
	Buttons, Replays map[string]bool
	Images           map[string][]bool
	Coins            int
}

func (e *engine) run(mode string) answer {
	e.t.Helper()
	out := filepath.Join(e.t.TempDir(), "out.json")
	cmd := exec.Command("timeout", "60", "xvfb-run", "-a", "-s", "-screen 0 1024x768x24",
		"/usr/bin/python3.12", "-s", "/usr/games/renpy", e.game, "run")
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
	if os.Getenv("ENGINE") == "" {
		t.Skip("set ENGINE=1 to run it")
	}
	t.Parallel()
	for _, n := range harbourImages {
		files["game/images/"+n+".png"] = string(readFile(t, "testgame/game/images/"+n+".png"))
	}
	files["game/zz_probe.rpy"] = string(readFile(t, "tools/probe.rpy"))
	e := &engine{t: t, game: write(t, files), home: t.TempDir()}
	tool := &Tool{
		Places:  Places{GOOS: "linux", Env: func(k string) string { return map[string]string{"HOME": e.home}[k] }},
		Backups: filepath.Join(t.TempDir(), "backups"),
		Running: runningIn,
	}
	return e, tool, scan(t, e.game)
}

const everything = 5 + 2 // pictures and scenes in the made-up game

func TestEngineUnlockOpensAndUndoLocks(t *testing.T) {
	e, tool, g := newEngine(t, harbour(t))
	before := e.run("play")
	if before.open() != 1 || before.Coins != 7 {
		t.Fatalf("before: %+v", before)
	}
	r, err := tool.Unlock(g, true, true)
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
	if _, err := tool.Unlock(g, true, true); err != nil {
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
	if _, err := tool.Unlock(g, true, true); err != nil {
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
