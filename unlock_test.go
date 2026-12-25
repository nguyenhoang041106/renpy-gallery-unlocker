package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	*Tool
	game    *Game
	copies  []string
	running []string
}

// newFixture is the test game with the saves of a player who has only seen
// the sunrise, in the three places where Ren'Py keeps them.
func newFixture(t *testing.T) *fixture {
	return fixtureOf(t, harbour(t), realSave, realTokens)
}

// newTrain is the test game that keeps its own marks.
func newTrain(t *testing.T) *fixture {
	files := map[string]string{}
	for _, n := range []string{"options.rpyc", "script.rpyc"} {
		files["game/"+n] = string(readFile(t, "testdata/own-8.3.4/"+n))
	}
	return fixtureOf(t, files, "testdata/own-8.3.4/persistent", "testdata/own-8.3.4/tokens")
}

func fixtureOf(t *testing.T, files map[string]string, realSave, realTokens string) *fixture {
	t.Helper()
	dir, saves := write(t, files), t.TempDir()
	f := &fixture{game: scan(t, dir)}
	f.Tool = &Tool{
		Places:  Places{GOOS: "windows", Env: func(k string) string { return map[string]string{"RENPY_PATH_TO_SAVES": saves}[k] }},
		Backups: filepath.Join(t.TempDir(), "backups"),
		Running: func(string) ([]string, error) { return f.running, nil },
	}
	os.CopyFS(filepath.Join(saves, "tokens"), os.DirFS(realTokens))
	for _, folder := range f.Places.SaveFolders(f.game) {
		os.MkdirAll(folder, 0o755)
		p := filepath.Join(folder, "persistent")
		os.WriteFile(p, readFile(t, realSave), 0o644)
		f.copies = append(f.copies, p)
	}
	return f
}

func (f *fixture) seen(t *testing.T, file string, k Key) bool {
	t.Helper()
	keys, _ := ReadKeys(f.Places.Tokens(f.game))
	p, err := ParsePersistent(readFile(t, file), keys)
	if err != nil {
		t.Fatal(err)
	}
	return p.Has(k)
}

var boat, beach = Key{"cg boat", true}, Key{"beach", false}

func TestUnlocksEveryCopyAndUndoPutsBackTheSameBytes(t *testing.T) {
	f := newFixture(t)
	st, err := f.Status(f.game)
	if err != nil {
		t.Fatal(err)
	}
	if st.LockedPictures != 4 || st.LockedScenes != 2 || st.CanUndo {
		t.Errorf("before: %+v", st)
	}
	rec, err := f.Unlock(f.game, Choice{true, true, true})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Added) != 6 || len(rec.Files) != 3 {
		t.Errorf("record: %+v", rec)
	}
	for _, c := range f.copies {
		if !f.seen(t, c, boat) || !f.seen(t, c, beach) {
			t.Errorf("%s is not unlocked", c)
		}
	}
	if st, _ := f.Status(f.game); st.LockedPictures != 0 || st.LockedScenes != 0 || !st.CanUndo || st.PlayedSince {
		t.Errorf("after: %+v", st)
	}
	if err := f.Undo(f.game, false); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.copies {
		if !bytes.Equal(readFile(t, c), readFile(t, realSave)) {
			t.Errorf("%s is not the old file", c)
		}
	}
	if st, _ := f.Status(f.game); st.LockedPictures != 4 || st.CanUndo {
		t.Errorf("after undo: %+v", st)
	}
}

func TestUnlocksOnlyWhatWasAsked(t *testing.T) {
	f := newFixture(t)
	if _, err := f.Unlock(f.game, Choice{Pictures: true}); err != nil {
		t.Fatal(err)
	}
	if f.seen(t, f.copies[0], beach) || !f.seen(t, f.copies[0], boat) {
		t.Error("pictures only")
	}
	if _, err := f.Unlock(f.game, Choice{Scenes: true}); err != nil {
		t.Fatal(err)
	}
	if !f.seen(t, f.copies[0], beach) {
		t.Error("then scenes")
	}
	// Undo goes back over both steps.
	if err := f.Undo(f.game, false); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readFile(t, f.copies[1]), readFile(t, realSave)) {
		t.Error("undo did not reach the first file")
	}
	if err := f.Undo(f.game, false); !errors.Is(err, errNoUndo) {
		t.Errorf("a second undo gave %v", err)
	}
}

func TestNothingLeftToUnlock(t *testing.T) {
	f := newFixture(t)
	f.Unlock(f.game, Choice{true, true, true})
	before := readFile(t, f.copies[0])
	if _, err := f.Unlock(f.game, Choice{true, true, true}); !errors.Is(err, errAllOpen) {
		t.Errorf("got %v", err)
	}
	if !bytes.Equal(before, readFile(t, f.copies[0])) {
		t.Error("the file changed")
	}
}

// play stands for the game saving new progress after the unlock.
func (f *fixture) play(t *testing.T, k Key) {
	t.Helper()
	keys, _ := ReadKeys(f.Places.Tokens(f.game))
	for _, c := range f.copies {
		p, err := ParsePersistent(readFile(t, c), keys)
		if err != nil {
			t.Fatal(err)
		}
		out, err := p.With([]Key{k}, nil)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(c, out, 0o644)
	}
}

func TestUndoKeepsLaterProgress(t *testing.T) {
	f := newFixture(t)
	later := Key{"cg later", true}
	f.Unlock(f.game, Choice{true, true, true})
	f.play(t, later)
	if st, _ := f.Status(f.game); !st.PlayedSince {
		t.Error("did not notice that the file changed")
	}
	if err := f.Undo(f.game, false); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.copies {
		if f.seen(t, c, boat) || f.seen(t, c, beach) {
			t.Error("still unlocked")
		}
		if !f.seen(t, c, later) || !f.seen(t, c, Key{"cg sunrise", true}) {
			t.Error("progress was lost")
		}
	}
}

func TestFullCopyCanBePutBack(t *testing.T) {
	f := newFixture(t)
	f.Unlock(f.game, Choice{Pictures: true})
	f.play(t, Key{"cg later", true})
	f.Unlock(f.game, Choice{Scenes: true})
	if err := f.Undo(f.game, true); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(readFile(t, f.copies[2]), readFile(t, realSave)) {
		t.Error("not the first file")
	}
}

func TestLeavesARunningGameAlone(t *testing.T) {
	f := newFixture(t)
	f.running = []string{"Harbour.exe"}
	if _, err := f.Unlock(f.game, Choice{true, true, true}); err == nil || !strings.Contains(err.Error(), "Harbour.exe") {
		t.Errorf("unlock: %v", err)
	}
	f.running = nil
	f.Unlock(f.game, Choice{true, true, true})
	f.running = []string{"Harbour.exe"}
	if err := f.Undo(f.game, false); err == nil {
		t.Error("undo went on")
	}
	if !f.seen(t, f.copies[0], boat) {
		t.Error("the file changed")
	}
}

func TestChangesNothingWhenOneCopyIsBad(t *testing.T) {
	f := newFixture(t)
	os.WriteFile(f.copies[2], []byte("damaged"), 0o644)
	if _, err := f.Unlock(f.game, Choice{true, true, true}); err == nil {
		t.Fatal("no error")
	}
	if !bytes.Equal(readFile(t, f.copies[0]), readFile(t, realSave)) {
		t.Error("the first copy changed")
	}
}

func TestPutsBackWhatItWroteWhenAWriteFails(t *testing.T) {
	f := newFixture(t)
	n := 0
	f.write = func(path string, data []byte) error {
		if n++; n == 2 {
			return errors.New("disk full")
		}
		return replaceFile(path, data)
	}
	if _, err := f.Unlock(f.game, Choice{true, true, true}); err == nil {
		t.Fatal("no error")
	}
	for _, c := range f.copies {
		if !bytes.Equal(readFile(t, c), readFile(t, realSave)) {
			t.Errorf("%s was left changed", c)
		}
	}
	if st, _ := f.Status(f.game); st.CanUndo {
		t.Error("the failed try can be undone")
	}
}

func TestAsksToStartTheGameOnce(t *testing.T) {
	f := newFixture(t)
	for _, c := range f.copies {
		os.Remove(c)
	}
	if _, err := f.Unlock(f.game, Choice{true, true, true}); !errors.Is(err, errNoSaves) {
		t.Errorf("got %v", err)
	}
}

func TestWaitingNewFileIsChangedToo(t *testing.T) {
	f := newFixture(t)
	extra := f.copies[0] + ".new"
	os.WriteFile(extra, readFile(t, realSave), 0o644)
	if _, err := f.Unlock(f.game, Choice{true, true, true}); err != nil {
		t.Fatal(err)
	}
	if !f.seen(t, extra, boat) {
		t.Error("persistent.new was left out")
	}
}

func TestBackupIsCheckedBeforeUse(t *testing.T) {
	f := newFixture(t)
	rec, _ := f.Unlock(f.game, Choice{true, true, true})
	os.WriteFile(filepath.Join(f.Backups, rec.ID, rec.Files[0].Copy), []byte("x"), 0o644)
	unlocked := readFile(t, f.copies[0])
	if err := f.Undo(f.game, false); err == nil {
		t.Error("a damaged backup was used")
	}
	if !bytes.Equal(unlocked, readFile(t, f.copies[0])) {
		t.Error("the file changed")
	}
}
