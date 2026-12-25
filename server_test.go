package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testHost = "127.0.0.1:1"

func ask(t *testing.T, s http.Handler, method, path string, body any, into any) int {
	t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, "http://"+testHost+path, bytes.NewReader(b))
	r.Header.Set("X-Unlocker", "1")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if into != nil {
		if err := json.Unmarshal(w.Body.Bytes(), into); err != nil {
			t.Fatalf("%s: %v: %s", path, err, w.Body)
		}
	}
	return w.Code
}

func TestWindowUnlocksAndUndoes(t *testing.T) {
	f := newFixture(t)
	s := NewServer(testHost, f.Tool, func() []string { return []string{f.game.Folder} })
	var list struct{ Games []struct{ Name, Path string } }
	ask(t, s, "GET", "/api/games", nil, &list)
	if len(list.Games) != 1 || list.Games[0].Path != f.game.Folder {
		t.Errorf("games: %+v", list)
	}
	var v View
	// Windows copies a path with quotes around it.
	if code := ask(t, s, "POST", "/api/open", map[string]any{"Path": ` "` + f.game.Folder + `" `}, &v); code != 200 {
		t.Fatalf("open: %d %+v", code, v)
	}
	if v.Name != "A Day at the Harbour" || v.Pictures != 5 || v.LockedPictures != 4 || v.Scenes != 2 || v.LockedScenes != 2 || v.CanUndo || v.Problem != "" {
		t.Errorf("open: %+v", v)
	}
	v = View{}
	ask(t, s, "POST", "/api/unlock", map[string]any{"Path": f.game.Folder, "Pictures": true, "Scenes": true}, &v)
	if v.LockedPictures != 0 || v.LockedScenes != 0 || !v.CanUndo || !strings.Contains(v.Done, "4 pictures and 2 scenes") {
		t.Errorf("unlock: %+v", v)
	}
	v = View{}
	ask(t, s, "POST", "/api/undo", map[string]any{"Path": f.game.Folder}, &v)
	if v.LockedPictures != 4 || v.CanUndo || v.Done == "" {
		t.Errorf("undo: %+v", v)
	}
	if !bytes.Equal(readFile(t, f.copies[0]), readFile(t, realSave)) {
		t.Error("undo did not put back the file")
	}
}

func TestWindowShowsWhyItCannotUnlock(t *testing.T) {
	f := newFixture(t)
	for _, c := range f.copies {
		os.Remove(c)
	}
	s := NewServer(testHost, f.Tool, nil)
	var v View
	if code := ask(t, s, "POST", "/api/open", map[string]any{"Path": f.game.Folder}, &v); code != 200 || !strings.Contains(v.Problem, "Start it once") {
		t.Errorf("%d %+v", code, v)
	}
	var e struct{ Error string }
	if code := ask(t, s, "POST", "/api/unlock", map[string]any{"Path": f.game.Folder, "Pictures": true}, &e); code != 400 || !strings.HasPrefix(e.Error, "This game") {
		t.Errorf("%d %q", code, e.Error)
	}
	if code := ask(t, s, "POST", "/api/open", map[string]any{"Path": t.TempDir()}, &e); code != 400 || !strings.Contains(e.Error, "Ren'Py game") {
		t.Errorf("%d %q", code, e.Error)
	}
}

func TestSaysWhenAGameHasNoUsualGallery(t *testing.T) {
	f := newFixture(t)
	dir := write(t, map[string]string{"game/script.rpy": "define config.save_directory = 'harbour-test-1700000000'\nlabel start:\n    return\n"})
	s := NewServer(testHost, f.Tool, nil)
	var v View
	ask(t, s, "POST", "/api/open", map[string]any{"Path": dir}, &v)
	if !strings.Contains(v.Problem, "gallery") {
		t.Errorf("%+v", v)
	}
}

func TestBrowsesFolders(t *testing.T) {
	f := newFixture(t)
	s := NewServer(testHost, f.Tool, nil)
	var l struct {
		Path, Parent string
		Folders      []struct {
			Name, Path string
			Game       bool
		}
	}
	parent := filepath.Dir(f.game.Folder)
	ask(t, s, "GET", "/api/folder?path="+parent, nil, &l)
	if l.Path != parent || l.Parent != filepath.Dir(parent) || len(l.Folders) == 0 || !l.Folders[0].Game {
		t.Errorf("%+v", l)
	}
	if code := ask(t, s, "GET", "/api/folder?path=", nil, &l); code != 200 || len(l.Folders) == 0 {
		t.Errorf("start: %d %+v", code, l)
	}
}

func TestOtherWebsitesAreRefused(t *testing.T) {
	f := newFixture(t)
	s := NewServer(testHost, f.Tool, nil)
	for name, change := range map[string]func(*http.Request){
		"no header":  func(r *http.Request) { r.Header.Del("X-Unlocker") },
		"other host": func(r *http.Request) { r.Host = "example.com" },
	} {
		r := httptest.NewRequest("POST", "http://"+testHost+"/api/unlock", strings.NewReader(`{"Path":"`+f.game.Folder+`","Pictures":true}`))
		r.Header.Set("X-Unlocker", "1")
		change(r)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if f.seen(t, f.copies[0], boat) {
		t.Error("a refused request changed the file")
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "http://"+testHost+"/", nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Security-Policy"), "default-src 'none'") {
		t.Errorf("page: %d", w.Code)
	}
}
