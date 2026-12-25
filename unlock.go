package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Tool changes progress files. It copies every file before it changes it.
type Tool struct {
	Places  Places
	Backups string
	Running func(folder string) ([]string, error) // programs open in a folder
	write   func(path string, data []byte) error  // replaceFile, except in tests
}

// Record is one unlock, kept next to the copies of the old files.
type Record struct {
	ID      string
	Folder  string
	SaveDir string
	Name    string
	Time    time.Time
	Added   []Key
	Locks   []Lock  `json:",omitempty"` // marks of the game's own
	Old     []Value `json:",omitempty"` // what each of them was before
	Files   []FileRecord
	Undone  bool
}

type FileRecord struct{ Path, Copy, Before, After string }

// Choice is what to unlock.
type Choice struct{ Pictures, Scenes, Locks bool }

type Status struct {
	LockedPictures, LockedScenes int
	LockedLocks                  int
	NoPlace                      int // locks whose list is not in the file yet
	CanUndo                      bool
	PlayedSince                  bool // the files changed after the unlock
	Files                        []string
}

var (
	errNoSaves = errors.New("this game has no saved progress yet. Start it once, go to its main menu, close it and try again")
	errNoUndo  = errors.New("there is nothing to undo for this game")
	errAllOpen = errors.New("everything this tool can open is open already. Nothing was changed")
	errMoved   = errors.New("the progress file changed while this tool was working. Close the game and try again. Nothing was changed")
)

type copyFile struct {
	path    string
	data    []byte
	time    time.Time
	content *Persistent
}

func hash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// load reads every copy of the progress file, oldest first, so that writing
// them in this order keeps the newest one the newest.
func (t *Tool) load(g *Game) ([]copyFile, *Keys, error) {
	keys, err := ReadKeys(t.Places.Tokens(g))
	if err != nil {
		return nil, nil, err
	}
	var out []copyFile
	for _, folder := range t.Places.SaveFolders(g) {
		for _, name := range []string{"persistent", "persistent.new"} {
			c := copyFile{path: filepath.Join(folder, name)}
			st, err := os.Stat(c.path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err == nil {
				c.time = st.ModTime()
				c.data, err = os.ReadFile(c.path)
			}
			if err != nil {
				return nil, nil, err
			}
			if c.content, err = ParsePersistent(c.data, keys); err != nil {
				return nil, nil, fmt.Errorf("%w (%s)", err, c.path)
			}
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, nil, errNoSaves
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].time.Before(out[j].time) })
	return out, keys, nil
}

// locked returns the keys that no copy has. The game joins all the copies.
func locked(copies []copyFile, tuple bool, names []string) []Key {
	keys := make([]Key, len(names))
	for i, n := range names {
		keys[i] = Key{n, tuple}
	}
	for _, c := range copies {
		keys = c.content.Missing(keys)
	}
	return keys
}

// closed returns the locks that are closed in any copy, with the value that
// the newest copy has, and how many have no place in the file yet.
func closed(copies []copyFile, locks []Lock) (shut []Lock, old []Value, noPlace int) {
	values := make([][]Value, len(copies))
	for i, c := range copies {
		values[i] = c.content.Values(locks)
	}
	for i, l := range locks {
		any, place := false, true
		for _, v := range values {
			any = any || l.Closed(v[i])
			place = place && v[i] != NoPlace
		}
		if !place {
			noPlace++
		} else if any {
			shut = append(shut, l)
			old = append(old, values[len(copies)-1][i])
		}
	}
	return shut, old, noPlace
}

func (t *Tool) Status(g *Game) (*Status, error) {
	copies, _, err := t.load(g)
	if err != nil {
		return nil, err
	}
	st := &Status{LockedPictures: len(locked(copies, true, g.Pictures)), LockedScenes: len(locked(copies, false, g.Scenes))}
	shut, _, noPlace := closed(copies, g.Locks)
	st.LockedLocks, st.NoPlace = len(shut), noPlace
	records, err := t.active(g)
	if err != nil {
		return nil, err
	}
	st.CanUndo = len(records) > 0
	for _, c := range copies {
		st.Files = append(st.Files, c.path)
		if st.CanUndo {
			f := records[0].file(c.path)
			st.PlayedSince = st.PlayedSince || f == nil || f.After != hash(c.data)
		}
	}
	return st, nil
}

func (r *Record) file(path string) *FileRecord {
	for i := range r.Files {
		if r.Files[i].Path == path {
			return &r.Files[i]
		}
	}
	return nil
}

// Records lists all unlocks, newest first.
func (t *Tool) Records() ([]*Record, error) {
	list, err := os.ReadDir(t.Backups)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Record
	for _, e := range list {
		b, err := os.ReadFile(filepath.Join(t.Backups, e.Name(), "manifest.json"))
		if err != nil {
			continue
		}
		r := &Record{}
		if json.Unmarshal(b, r) == nil && r.ID == e.Name() {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

// active lists what can be undone for a game, newest first. A game that was
// moved to another folder is known by the name of its save folder.
func (t *Tool) active(g *Game) ([]*Record, error) {
	all, err := t.Records()
	if err != nil {
		return nil, err
	}
	var out []*Record
	for _, r := range all {
		if !r.Undone && (strings.EqualFold(r.Folder, g.Folder) || g.SaveDir != "" && r.SaveDir == g.SaveDir) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (t *Tool) checkClosed(g *Game) error {
	open, err := t.Running(g.Folder)
	if err != nil {
		return fmt.Errorf("this tool could not check whether the game is closed: %w", err)
	}
	if len(open) > 0 {
		return fmt.Errorf("the game is still open (%s). Close it first, because it would write over the change", strings.Join(open, ", "))
	}
	return nil
}

// Unlock marks the pictures or scenes of the game as seen, and opens the
// locks it made itself.
func (t *Tool) Unlock(g *Game, what Choice) (*Record, error) {
	if err := t.checkClosed(g); err != nil {
		return nil, err
	}
	copies, _, err := t.load(g)
	if err != nil {
		return nil, err
	}
	var add []Key
	if what.Pictures {
		add = append(add, locked(copies, true, g.Pictures)...)
	}
	if what.Scenes {
		add = append(add, locked(copies, false, g.Scenes)...)
	}
	var shut []Lock
	var old []Value
	if what.Locks {
		shut, old, _ = closed(copies, g.Locks)
	}
	if len(add)+len(shut) == 0 {
		return nil, errAllOpen
	}
	next := make([][]byte, len(copies))
	for i, c := range copies {
		if next[i], err = c.content.With(add, shut); err != nil {
			return nil, err
		}
	}
	r := &Record{Folder: g.Folder, SaveDir: g.SaveDir, Name: g.Name, Time: time.Now().Round(time.Second), Added: add, Locks: shut, Old: old}
	if r.ID, err = t.newBackup(); err != nil {
		return nil, err
	}
	for i, c := range copies {
		f := FileRecord{Path: c.path, Copy: fmt.Sprintf("%d-%s", i+1, filepath.Base(c.path)), Before: hash(c.data), After: hash(next[i])}
		if err := os.WriteFile(filepath.Join(t.Backups, r.ID, f.Copy), c.data, 0o600); err != nil {
			return nil, err
		}
		r.Files = append(r.Files, f)
	}
	// The record is saved first, so an unlock that is cut off can be undone.
	if err := t.save(r); err != nil {
		return nil, err
	}
	if err := t.replace(g, copies, next); err != nil {
		r.Undone = true
		return nil, errors.Join(err, t.save(r))
	}
	return r, nil
}

func (t *Tool) newBackup() (string, error) {
	if err := os.MkdirAll(t.Backups, 0o700); err != nil {
		return "", err
	}
	for n := 0; ; n++ {
		id := time.Now().Format("2006-01-02 15.04.05") + fmt.Sprintf(" %02d", n)
		err := os.Mkdir(filepath.Join(t.Backups, id), 0o700)
		if !errors.Is(err, os.ErrExist) {
			return id, err
		}
	}
}

func (t *Tool) save(r *Record) error {
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return replaceFile(filepath.Join(t.Backups, r.ID, "manifest.json"), b)
}

// replace writes all copies, or puts back the ones it wrote.
func (t *Tool) replace(g *Game, copies []copyFile, next [][]byte) error {
	write := t.write
	if write == nil {
		write = replaceFile
	}
	if err := t.checkClosed(g); err != nil {
		return err
	}
	for _, c := range copies {
		if now, err := os.ReadFile(c.path); err != nil || hash(now) != hash(c.data) {
			return errMoved
		}
	}
	for i, c := range copies {
		if err := write(c.path, next[i]); err != nil {
			for j := 0; j <= i; j++ {
				err = errors.Join(err, replaceFile(copies[j].path, copies[j].data))
			}
			return fmt.Errorf("the progress file could not be written, so the old one was put back: %w", err)
		}
	}
	return nil
}

// replaceFile writes next to the file and then swaps, so that a cut in power
// never leaves half a file.
func replaceFile(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".unlocker-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if st, err := os.Stat(path); err == nil {
		os.Chmod(f.Name(), st.Mode())
	}
	return os.Rename(f.Name(), path)
}

// Undo takes back every unlock of the game. A file that has not changed since
// gets its old bytes back. In a file that the game has saved again, only what
// this tool added is taken out, unless full asks for the old file as it was.
func (t *Tool) Undo(g *Game, full bool) error {
	if err := t.checkClosed(g); err != nil {
		return err
	}
	records, err := t.active(g)
	if err != nil {
		return err
	}
	if len(records) == 0 {
		return errNoUndo
	}
	copies, keys, err := t.load(g)
	if err != nil {
		return err
	}
	next := make([][]byte, len(copies))
	for i, c := range copies {
		data := c.data
		for _, r := range records {
			f := r.file(c.path)
			if f != nil && (full || f.After == hash(data)) {
				if data, err = os.ReadFile(filepath.Join(t.Backups, r.ID, f.Copy)); err != nil {
					return err
				}
				if hash(data) != f.Before {
					return fmt.Errorf("the backup %s is damaged. Nothing was changed", r.ID)
				}
				continue
			}
			p, err := ParsePersistent(data, keys)
			if err != nil {
				return err
			}
			if data, err = p.Without(r.Added, r.Locks, r.Old); err != nil {
				return err
			}
		}
		next[i] = data
	}
	// What is there now is kept too, next to the copies of the unlock.
	for i, c := range copies {
		name := fmt.Sprintf("before-undo-%d-%s", i+1, filepath.Base(c.path))
		if err := os.WriteFile(filepath.Join(t.Backups, records[0].ID, name), c.data, 0o600); err != nil {
			return err
		}
	}
	if err := t.replace(g, copies, next); err != nil {
		return err
	}
	for _, r := range records {
		r.Undone = true
		if err := t.save(r); err != nil {
			return err
		}
	}
	return nil
}
