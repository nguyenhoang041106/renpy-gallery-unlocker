package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

//go:embed web
var web embed.FS

// View is one game as the page shows it.
type View struct {
	Path, Name                   string
	Pictures, Scenes             int
	LockedPictures, LockedScenes int
	Locks, LockedLocks           int // marks of the game's own
	Names                        []string
	Notes                        []string
	Files                        []string
	CanUndo, PlayedSince         bool
	Problem                      string // why nothing can be unlocked
	Done                         string // what was just done
}

type server struct {
	mu      sync.Mutex // one change at a time
	tool    *Tool
	handler http.Handler
	stay    stay
}

const policy = "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; " +
	"img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

type request struct {
	Path                          string
	Pictures, Scenes, Locks, Full bool
}

// NewServer serves the page and does its work. host is the only address it
// answers to, so another website cannot reach it through the browser.
func NewServer(host string, tool *Tool, find func() []string) *server {
	s := &server{tool: tool}
	pages, _ := fs.Sub(web, "web")
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(pages))
	mux.HandleFunc("GET /api/stay", s.stay.serve)
	mux.HandleFunc("GET /api/games", func(w http.ResponseWriter, _ *http.Request) {
		type game struct{ Name, Path string }
		games := []game{}
		for _, p := range find() {
			games = append(games, game{filepath.Base(p), p})
		}
		send(w, 200, map[string]any{"Games": games})
	})
	mux.HandleFunc("GET /api/folder", folder)
	mux.HandleFunc("POST /api/backups", func(w http.ResponseWriter, _ *http.Request) {
		err := os.MkdirAll(tool.Backups, 0o700)
		if err == nil {
			err = showFolder(tool.Backups)
		}
		reply(w, map[string]string{"Path": tool.Backups}, err)
	})
	mux.HandleFunc("POST /api/open", s.game(func(g *Game, _ request) (string, error) { return "", nil }))
	mux.HandleFunc("POST /api/unlock", s.game(func(g *Game, r request) (string, error) {
		rec, err := tool.Unlock(g, Choice{r.Pictures, r.Scenes, r.Locks})
		if err != nil {
			return "", err
		}
		pictures := 0
		for _, k := range rec.Added {
			if k.Tuple {
				pictures++
			}
		}
		var parts []string
		if pictures > 0 {
			parts = append(parts, count(pictures, "picture", "pictures"))
		}
		if n := len(rec.Added) - pictures; n > 0 {
			parts = append(parts, count(n, "scene", "scenes"))
		}
		if n := len(rec.Locks); n > 0 {
			parts = append(parts, count(n, "mark of the game's own", "marks of the game's own"))
		}
		list := strings.Join(parts, " and ")
		if len(parts) == 3 {
			list = parts[0] + ", " + parts[1] + " and " + parts[2]
		}
		return "Unlocked " + list + ". You can start the game now.", nil
	}))
	mux.HandleFunc("POST /api/undo", s.game(func(g *Game, r request) (string, error) {
		if err := tool.Undo(g, r.Full); err != nil {
			return "", err
		}
		if r.Full {
			return "The old progress file is back, exactly as it was before the unlock.", nil
		}
		return "Undone. What this tool unlocked is locked again.", nil
	}))
	s.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		api := strings.HasPrefix(r.URL.Path, "/api/")
		if r.Host != host || api && r.Header.Get("X-Unlocker") != "1" {
			http.Error(w, "refused", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
	return s
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.handler.ServeHTTP(w, r) }

func count(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, more)
}

// sentence makes an error ready to show: a capital first and a full stop.
func sentence(s string) string {
	if s == "" {
		return ""
	}
	r, n := utf8.DecodeRuneInString(s)
	s = string(unicode.ToUpper(r)) + s[n:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

func send(w http.ResponseWriter, code int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(value)
}

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		send(w, http.StatusBadRequest, map[string]string{"Error": sentence(err.Error())})
		return
	}
	send(w, 200, value)
}

// game reads the game that a request names, does the work and shows the game
// as it is after that.
func (s *server) game(do func(*Game, request) (string, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var ask request
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&ask); err != nil {
			reply(w, nil, errors.New("the request could not be read"))
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		// Windows copies a path with quotes around it.
		g, err := ScanGame(strings.TrimSpace(strings.Trim(strings.TrimSpace(ask.Path), `"`)))
		if err != nil {
			reply(w, nil, err)
			return
		}
		done, err := do(g, ask)
		if err != nil {
			reply(w, nil, err)
			return
		}
		v := s.view(g)
		v.Done = done
		reply(w, v, nil)
	}
}

func (s *server) view(g *Game) *View {
	v := &View{Path: g.Folder, Name: g.Name, Pictures: len(g.Pictures), Scenes: len(g.Scenes), Locks: len(g.Locks), Notes: []string{},
		Files: []string{}, Names: append(append([]string{}, g.Pictures...), g.Scenes...)}
	if g.AllPictures {
		v.Notes = append(v.Notes, "This game works out the names of its gallery pictures while it runs, so every picture in the game is counted.")
	}
	if g.AllScenes {
		v.Notes = append(v.Notes, "This game works out the names of its scenes while it runs, so every part of the story is counted. "+
			"The story may then treat you as someone who has played it before. Undo takes that back.")
	}
	for _, l := range g.Locks {
		v.Names = append(v.Names, l.String())
	}
	if len(g.Locks) > 0 {
		v.Notes = append(v.Notes, "The game's own marks are notes such as \"has seen the beach\" that it keeps for its gallery. "+
			"The story may look at them too, and may then change a little. Undo takes that back.")
	}
	v.Notes = append(v.Notes, g.Notes...)
	st, err := s.tool.Status(g)
	if err != nil {
		v.Problem = sentence(err.Error())
		return v
	}
	v.LockedPictures, v.LockedScenes, v.Files = st.LockedPictures, st.LockedScenes, st.Files
	v.CanUndo, v.PlayedSince = st.CanUndo, st.PlayedSince
	v.Locks, v.LockedLocks = len(g.Locks)-st.NoPlace, st.LockedLocks
	if st.NoPlace > 0 {
		v.Notes = append(v.Notes, fmt.Sprintf("%s cannot be opened yet: the game has not made the list they belong in. Play it for a moment, close it and look again.",
			count(st.NoPlace, "mark", "marks")))
	}
	if v.Pictures+v.Scenes+len(g.Locks) == 0 {
		v.Problem = "No gallery or scene list that this tool can open was found. The game may have none, or lock it in a way this tool does not know."
	}
	return v
}

// folder lists the folders in a folder, for choosing a game by hand.
func folder(w http.ResponseWriter, r *http.Request) {
	type entry struct {
		Name, Path string
		Game       bool
	}
	out := struct {
		Path, Parent string
		Folders      []entry
	}{Folders: []entry{}}
	dir := r.URL.Query().Get("path")
	if dir == "" {
		home, _ := os.UserHomeDir()
		places := []string{home}
		if runtime.GOOS == "windows" {
			places = append(places, drives()...)
		} else {
			places = append(places, "/")
		}
		for _, p := range places {
			if p != "" {
				out.Folders = append(out.Folders, entry{Name: p, Path: p})
			}
		}
		reply(w, out, nil)
		return
	}
	dir, err := filepath.Abs(dir)
	if err == nil {
		var list []os.DirEntry
		if list, err = os.ReadDir(dir); err == nil {
			out.Path = dir
			if up := filepath.Dir(dir); up != dir {
				out.Parent = up
			}
			for _, e := range list {
				full := filepath.Join(dir, e.Name())
				if st, err := os.Stat(full); err == nil && st.IsDir() && !strings.HasPrefix(e.Name(), ".") {
					out.Folders = append(out.Folders, entry{e.Name(), full, isGame(full)})
				}
			}
		}
	}
	if err != nil {
		err = errors.New("this folder could not be opened")
	}
	reply(w, out, err)
}
