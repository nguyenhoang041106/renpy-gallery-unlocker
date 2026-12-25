package main

import (
	"bytes"
	"compress/zlib"
	"os"
	"reflect"
	"strings"
	"testing"
)

const trainLocks = "album: bridge,album: tunnel,postcards: north,postcards: south,saw_station,saw_tunnel,stamps: river,tunnel_closed off"

func lockNames(g *Game) string {
	var out []string
	for _, l := range g.Locks {
		out = append(out, l.String())
	}
	return strings.Join(out, ",")
}

func checkTrain(t *testing.T, g *Game) {
	t.Helper()
	if got := lockNames(g); got != trainLocks {
		t.Errorf("locks %s\nwant  %s", got, trainLocks)
	}
	if want := []string{"station", "tunnel"}; !reflect.DeepEqual(g.Scenes, want) {
		t.Errorf("scenes %q", g.Scenes)
	}
	notes := strings.Join(g.Notes, "\n")
	for _, name := range []string{"supporter", "vault", "trips", "extra_page"} {
		if !strings.Contains(notes, name) {
			t.Errorf("no word about %s in %q", name, notes)
		}
	}
	if strings.Contains(notes, "big_text") {
		t.Errorf("a setting is called a lock: %q", notes)
	}
}

func TestFindsAGamesOwnLocks(t *testing.T) {
	g, err := ScanGame("testgame-own")
	if err != nil {
		t.Fatal(err)
	}
	checkTrain(t, g)
}

func TestFindsAGamesOwnLocksInCompiledScripts(t *testing.T) {
	for _, version := range []string{"8.1.3", "8.3.4"} {
		files := map[string]string{}
		for _, n := range []string{"options", "script"} {
			files["game/"+n+".rpyc"] = string(readFile(t, "testdata/own-"+version+"/"+n+".rpyc"))
		}
		checkTrain(t, scan(t, write(t, files)))
	}
}

func TestOwnLocks(t *testing.T) {
	const seen = "label a:\n    $ persistent.a = True\n"
	for _, c := range []struct{ name, script, locks string }{
		{"condition of a gallery", seen + "init python:\n    g.condition('persistent.a')", "a"},
		{"condition with more parts", seen + "init python:\n    g.condition(\"persistent.a and persistent.b == True\")\nlabel b:\n    $ persistent.b = True\n", "a,b"},
		{"gallery screen", seen + "screen cg_gallery():\n    if persistent.a:\n        text 'x'", "a"},
		{"getattr", seen + "screen gallery():\n    if getattr(persistent, 'a', False):\n        text 'x'", "a"},
		{"setattr", "label a:\n    $ setattr(persistent, 'a', True)\nscreen gallery():\n    if persistent.a:\n        text 'x'", "a"},
		{"button with If", seen + "screen page():\n    textbutton 'x' action If(persistent.a, Replay('a'))", "a"},
		{"in a function", "init python:\n    def found():\n        persistent.a = True\nscreen gallery():\n    if persistent.a:\n        text 'x'", "a"},
		{"a menu for a gallery", seen + "label gallery:\n    menu:\n        'A' if persistent.a:\n            pass", "a"},
		{"joined list", "label a:\n    $ persistent.l += ['one', 'two']\nscreen gallery():\n    if 'one' in persistent.l:\n        text 'x'", "l: one,l: two"},
		// Not opened:
		{"other screens", seen + "screen stats():\n    if persistent.a:\n        text 'x'", ""},
		{"a place in the story", seen + "label art_gallery:\n    if persistent.a:\n        'x'", ""},
		{"never set by the story", "default persistent.a = False\nscreen gallery():\n    if persistent.a:\n        text 'x'", ""},
		{"only set in the gallery", "screen gallery():\n    if persistent.a:\n        text 'x'\n    textbutton 'y' action SetField(persistent, 'a', True)", ""},
		{"a switch for the player", seen + "screen gallery():\n    if persistent.a:\n        text 'x'\n    textbutton 'y' action ToggleField(persistent, 'a')", ""},
		{"a counter", "label a:\n    $ persistent.a = 3\nscreen gallery():\n    if persistent.a > 2:\n        text 'x'", ""},
		{"paid", "label a:\n    $ persistent.isPatron = True\nscreen gallery():\n    if persistent.isPatron:\n        text 'x'", ""},
		{"set after a paid check", "label a:\n    if store.dlc_bought:\n        $ persistent.a = True\nscreen gallery():\n    if persistent.a:\n        text 'x'", ""},
		{"age check", "label a:\n    $ persistent.adult = True\nscreen gallery():\n    if persistent.adult:\n        text 'x'", ""},
		{"behind a code", "label a:\n    $ c = renpy.input('Code')\n    if c in ('x', 'y'):\n        $ persistent.a = True\nscreen gallery():\n    if persistent.a:\n        text 'x'", ""},
		{"behind a code, further on", "label b:\n    $ c = renpy.input('Code')\n    if c == secret:\n        jump a\n" + seen + "screen gallery():\n    if persistent.a:\n        text 'x'", ""},
		{"behind a code, by a button", "label b:\n    $ c = renpy.input('Code')\n    if c == secret:\n        $ renpy.jump('a')\n" + seen + "screen gallery():\n    if persistent.a:\n        text 'x'", ""},
		{"Ren'Py's own", "label a:\n    $ persistent._x = True\nscreen gallery():\n    if persistent._x:\n        text 'x'", ""},
		// The story opens it as well, so this is no way around the code.
		{"code as a shortcut", "label b:\n    $ c = renpy.input('Code')\n    if c == 'x':\n        $ persistent.a = True\nlabel a:\n    $ persistent.a = True\nscreen gallery():\n    if persistent.a:\n        text 'x'", "a"},
		{"off, with a remark", "default persistent.a = True # closed\n\n# more\nlabel a:\n    $ persistent.a = False\nscreen gallery():\n    if not persistent.a:\n        text 'x'", "a off"},
		// A name that the player types is no code.
		{"after a name", "label a:\n    $ c = renpy.input('Name')\n    if c == '':\n        $ c = 'Sam'\n    $ persistent.a = True\nscreen gallery():\n    if persistent.a:\n        text 'x'", "a"},
	} {
		if got := lockNames(source(t, c.script)); got != c.locks {
			t.Errorf("%s: %q, want %q", c.name, got, c.locks)
		}
	}
}

func TestOpensOwnLocksAndPutsThemBack(t *testing.T) {
	g, err := ScanGame("testgame-own")
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"8.1.3", "8.3.4"} {
		keys, _ := ReadKeys("testdata/own-" + version + "/tokens")
		old := readFile(t, "testdata/own-"+version+"/persistent")
		p, err := ParsePersistent(old, keys)
		if err != nil {
			t.Fatal(err)
		}
		if v := p.Values(g.Locks); !reflect.DeepEqual(v, []Value{None, None, No, No, No, None, None, Yes}) {
			t.Errorf("%s: before %v", version, v)
		}
		data, err := p.With([]Key{beach}, g.Locks)
		if err != nil {
			t.Fatal(err)
		}
		open, err := ParsePersistent(data, keys)
		if err != nil {
			t.Fatal(err)
		}
		for i, v := range open.Values(g.Locks) {
			if g.Locks[i].Closed(v) {
				t.Errorf("%s: %s is still %v", version, g.Locks[i], v)
			}
		}
		if !open.Has(beach) {
			t.Error("the scene was lost")
		}
		data, err = open.Without([]Key{beach}, g.Locks, p.Values(g.Locks))
		if err != nil {
			t.Fatal(err)
		}
		back, err := ParsePersistent(data, keys)
		if err != nil {
			t.Fatal(err)
		}
		if now := back.Values(g.Locks); !reflect.DeepEqual(now, p.Values(g.Locks)) {
			t.Errorf("%s: put back as %v", version, now)
		}
	}
}

func TestSeesScenesThatNewerVersionsStoreAsNumbers(t *testing.T) {
	n := seenNumber("start")
	if n != 0xee5d97ad45ad251f {
		t.Fatalf("number %x", n)
	}
	var b bytes.Buffer
	b.WriteString("\x80\x02crenpy.persistent\nPersistent\n)\x81}X\x0a\x00\x00\x00_seen_ever}\x8a\x09")
	for i := 0; i < 8; i++ {
		b.WriteByte(byte(n >> (8 * i)))
	}
	b.WriteString("\x00\x88ssb.")
	p, err := ParsePersistent(zipped(b.Bytes()), &Keys{})
	if err != nil {
		t.Fatal(err)
	}
	if left := p.Missing([]Key{{"start", false}, beach}); !reflect.DeepEqual(left, []Key{beach}) {
		t.Errorf("missing %v", left)
	}
	// The game adds the number when the scene is played after an unlock.
	data, err := p.Without([]Key{{"start", false}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ = ParsePersistent(data, &Keys{}); p.Has(Key{"start", false}) {
		t.Error("still seen after undo")
	}
}

func zipped(plain []byte) []byte {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	w.Write(plain)
	w.Close()
	return b.Bytes()
}

func (f *fixture) values(t *testing.T, file string) []Value {
	t.Helper()
	keys, _ := ReadKeys(f.Places.Tokens(f.game))
	p, err := ParsePersistent(readFile(t, file), keys)
	if err != nil {
		t.Fatal(err)
	}
	return p.Values(f.game.Locks)
}

// The player plays on after the unlock, and the story itself clears a mark.
func TestUndoAfterPlayingKeepsWhatTheGameChanged(t *testing.T) {
	f := newTrain(t)
	before := f.values(t, f.copies[0])
	rec, err := f.Unlock(f.game, Choice{Locks: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Added) != 0 || len(rec.Locks) != len(f.game.Locks) {
		t.Fatalf("%+v", rec)
	}
	if st, _ := f.Status(f.game); st.LockedLocks != 0 || !st.CanUndo {
		t.Errorf("after: %+v", st)
	}
	keys, _ := ReadKeys(f.Places.Tokens(f.game))
	for _, c := range f.copies {
		p, _ := ParsePersistent(readFile(t, c), keys)
		data, err := p.Without(nil, []Lock{{Field: "saw_station"}, {Field: "nothing"}}, []Value{No, No})
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(c, data, 0o644)
	}
	if err := f.Undo(f.game, false); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.copies {
		if now := f.values(t, c); !reflect.DeepEqual(now, before) {
			t.Errorf("%v, want %v", now, before)
		}
	}
}

func TestWindowOffersTheGamesOwnMarks(t *testing.T) {
	f := newTrain(t)
	s := NewServer(testHost, f.Tool, nil)
	var v View
	ask(t, s, "POST", "/api/open", map[string]any{"Path": f.game.Folder}, &v)
	if v.Locks != 8 || v.LockedLocks != 8 || v.Problem != "" || !strings.Contains(strings.Join(v.Names, ","), "album: bridge") {
		t.Fatalf("%+v", v)
	}
	if !strings.Contains(strings.Join(v.Notes, " "), "story may look at") {
		t.Errorf("no word about the story: %q", v.Notes)
	}
	v = View{}
	ask(t, s, "POST", "/api/unlock", map[string]any{"Path": f.game.Folder, "Pictures": true, "Scenes": true}, &v)
	if v.LockedLocks != 8 {
		t.Errorf("opened without being asked: %+v", v)
	}
	v = View{}
	ask(t, s, "POST", "/api/unlock", map[string]any{"Path": f.game.Folder, "Locks": true}, &v)
	if v.LockedLocks != 0 || !v.CanUndo || !strings.Contains(v.Done, "8 marks of the game's own") {
		t.Errorf("%+v", v)
	}
}

// A list that the game has not made yet cannot be added to.
func TestSaysWhenTheGameMustRunFirst(t *testing.T) {
	f := newTrain(t)
	f.game.Locks = []Lock{{Field: "saw_station"}, {Field: "later", Item: "one"}}
	st, err := f.Status(f.game)
	if err != nil || st.LockedLocks != 1 || st.NoPlace != 1 {
		t.Fatalf("%+v %v", st, err)
	}
	if v := NewServer(testHost, f.Tool, nil).view(f.game); v.Locks != 1 || !strings.Contains(strings.Join(v.Notes, " "), "1 mark cannot be opened yet") {
		t.Errorf("%+v", v)
	}
	if rec, err := f.Unlock(f.game, Choice{Locks: true}); err != nil || len(rec.Locks) != 1 {
		t.Fatalf("%+v %v", rec, err)
	}
}
