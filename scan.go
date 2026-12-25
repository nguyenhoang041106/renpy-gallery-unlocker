package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Game is what the files of a game say about its gallery and scene list.
type Game struct {
	Folder   string // the folder with the game's program
	Name     string
	SaveDir  string // config.save_directory, empty when the game sets none
	Pictures []string
	Scenes   []string
	Locks    []Lock // marks of the game's own
	// Set when the game works out names while it runs, so that every picture
	// or scene it has is taken.
	AllPictures, AllScenes bool
	Notes                  []string

	images, labels map[string]bool
	found          findings
	own            ownLocks
}

type findings struct {
	images, maybe, labels  map[string]bool
	anyImage, anyLabel     bool
	maybeAny, gallery      bool
	saveDir, name          string
	saveDirBad, hasScripts bool
}

// gameFolder accepts the folder, the "game" folder in it, or a file in it.
func gameFolder(p string) (string, error) {
	bad := errors.New("this does not look like a Ren'Py game. Choose the folder that has a folder named \"game\" in it")
	if p == "" {
		return "", bad
	}
	p, err := filepath.Abs(p)
	if err != nil {
		return "", bad
	}
	if st, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("the folder %s could not be opened", p)
	} else if !st.IsDir() {
		p = filepath.Dir(p)
	}
	for _, dir := range []string{p, filepath.Dir(p)} {
		if isGame(dir) {
			return dir, nil
		}
	}
	return "", bad
}

var scriptOrArchive = regexp.MustCompile(`(?i)\.(rpa|rpi|rpy|rpyc)$`)

func isGame(dir string) bool {
	list, err := os.ReadDir(filepath.Join(dir, "game"))
	if err != nil {
		return false
	}
	for _, e := range list {
		if !e.IsDir() && scriptOrArchive.MatchString(e.Name()) {
			return true
		}
	}
	return false
}

func ScanGame(p string) (*Game, error) {
	folder, err := gameFolder(p)
	if err != nil {
		return nil, err
	}
	g := &Game{Folder: folder, images: map[string]bool{}, labels: map[string]bool{}}
	g.found.images, g.found.maybe, g.found.labels = map[string]bool{}, map[string]bool{}, map[string]bool{}

	// Files on the disk come before packed ones of the same name.
	files := map[string]func() ([]byte, error){}
	var locked []string
	root := filepath.Join(folder, "game")
	err = filepath.WalkDir(root, func(full string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, full)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "saves" || rel == "cache" || rel == "tl" {
				return fs.SkipDir
			}
			return nil
		}
		files[rel] = func() ([]byte, error) { return os.ReadFile(full) }
		return nil
	})
	if err != nil {
		return nil, err
	}
	archives, _ := os.ReadDir(root)
	for _, e := range archives {
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".rpi" && ext != ".rpa" {
			continue
		}
		if ext == ".rpa" && files[e.Name()[:len(e.Name())-1]+"i"] != nil {
			continue // its list of files is in the .rpi
		}
		index, err := readArchive(filepath.Join(root, e.Name()))
		if err != nil {
			locked = append(locked, e.Name())
			continue
		}
		for name, f := range index {
			if files[name] == nil && !strings.HasPrefix(name, "tl/") {
				files[name] = f.read
			}
		}
	}

	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	unread := 0
	for _, name := range names {
		g.addImage(name)
		ext := path.Ext(name)
		switch ext {
		case ".rpyc", ".rpymc":
		case ".rpy", ".rpym":
			if files[name+"c"] != nil {
				continue
			}
		default:
			continue
		}
		data, err := files[name]()
		if err == nil {
			if strings.HasSuffix(ext, "c") {
				err = g.readCompiled(data)
			} else {
				g.readSource(string(data))
			}
		}
		if err != nil {
			unread++
			continue
		}
		g.found.hasScripts = true
	}
	if !g.found.hasScripts {
		if len(locked) > 0 {
			return nil, fmt.Errorf("%s %w, so this tool leaves the game alone", strings.Join(locked, ", "), errArchive)
		}
		return nil, errors.New("the game's scripts could not be read")
	}
	if unread > 0 {
		g.Notes = append(g.Notes, fmt.Sprintf("%d script files could not be read, so something may be missing.", unread))
	}
	if len(locked) > 0 {
		g.Notes = append(g.Notes, strings.Join(locked, ", ")+" "+errArchive.Error()+", so something may be missing.")
	}
	return g, g.finish()
}

var pictureFile = regexp.MustCompile(`(?i)\.(jpg|jpeg|png|webp|avif|svg)$`)

// addImage names picture files the way Ren'Py does.
func (g *Game) addImage(name string) {
	if !strings.HasPrefix(name, "images/") || !pictureFile.MatchString(name) {
		return
	}
	base, _, _ := strings.Cut(strings.ToLower(strings.TrimSuffix(path.Base(name), path.Ext(name))), "@")
	if base = words(base); base != "" {
		g.images[base] = true
	}
}

func words(s string) string { return strings.Join(strings.Fields(s), " ") }

// readCompiled reads a .rpyc file: a compressed pickle of the statements.
func (g *Game) readCompiled(data []byte) error {
	const head = "RENPY RPC2"
	block := data
	if strings.HasPrefix(string(data[:min(len(data), len(head))]), head) {
		block = nil
		for at := len(head); at+12 <= len(data); at += 12 {
			slot := binary.LittleEndian.Uint32(data[at:])
			start, size := uint64(binary.LittleEndian.Uint32(data[at+4:])), uint64(binary.LittleEndian.Uint32(data[at+8:]))
			if slot == 0 {
				break
			}
			if slot == 1 && start+size <= uint64(len(data)) {
				block = data[start : start+size]
			}
		}
	}
	plain, _, err := unpack(block, maxFile)
	if err != nil {
		return err
	}
	p, err := ParsePickle(plain)
	if err != nil {
		return err
	}
	var marks []mark
	at := func(o *Node, rank int, kind, name string) { marks = append(marks, mark{lineOf(o), rank, kind, name}) }
	for _, o := range p.Objects {
		switch o.Class[strings.LastIndexByte(o.Class, '.')+1:] {
		case "Init":
			at(o, 0, "init", "")
		case "Screen":
			if n := o.State.Get("screen"); n != nil && n.State.Get("name") != nil {
				at(o, 1, "screen", codeText(n.State.Get("name")))
			}
		case "Jump":
			at(o, 2, "jump", codeText(o.State.Get("target")))
		case "Call":
			at(o, 2, "jump", codeText(o.State.Get("label")))
		case "Label":
			for _, field := range []string{"name", "_name"} {
				if n := o.State.Get(field); n != nil && n.Kind == KText {
					g.labels[n.Text] = true
					at(o, 1, "label", n.Text)
				}
			}
		case "Image":
			if n := o.State.Get("imgname"); n != nil {
				if k, ok := n.key(); ok {
					g.images[k.Name] = true
				}
			}
		case "Define", "Default":
			store, name := o.State.Get("store"), o.State.Get("varname")
			if store != nil && name != nil {
				at(o, 1, "default", store.Text+"."+name.Text)
				at(o, 2, "code", "= "+codeText(o.State.Get("code")))
			}
			if store != nil && name != nil && store.Text == "store.config" {
				g.readCode("config." + name.Text + " = " + codeText(o.State.Get("code")))
			}
		case "PyExpr":
			g.readCode(codeText(o))
			if useful.MatchString(codeText(o)) {
				at(o, 2, "code", codeText(o))
			}
		case "PyCode":
			if o.State != nil && len(o.State.Items) > 1 && o.State.Items[1].Kind == KText {
				g.readCode(o.State.Items[1].Text)
				if useful.MatchString(codeText(o)) {
					at(o, 2, "code", codeText(o))
				}
			}
		}
	}
	g.own.units = append(g.own.units, units(marks)...)
	return nil
}

// lineOf returns the line of the script that an object was made from.
func lineOf(o *Node) int {
	n := o.State.Get("linenumber")
	if n == nil && o.Args != nil && len(o.Args.Items) > 2 { // PyExpr
		n = o.Args.Items[2]
	}
	if n == nil && o.State != nil && len(o.State.Items) > 2 && len(o.State.Items[2].Items) > 1 { // PyCode
		n = o.State.Items[2].Items[1]
	}
	if n == nil {
		return 0
	}
	line, _ := strconv.Atoi(n.Text)
	return line
}

// codeText returns the code in a PyExpr or PyCode.
func codeText(o *Node) string {
	switch {
	case o == nil:
		return ""
	case o.Kind == KText:
		return o.Text
	case strings.HasSuffix(o.Class, ".PyExpr") && o.Args != nil && len(o.Args.Items) > 0:
		return o.Args.Items[0].Text
	case o.State != nil && len(o.State.Items) > 1:
		return codeText(o.State.Items[1])
	}
	return ""
}

var (
	labelLine = regexp.MustCompile(`(?m)^[ \t]*label[ \t]+([A-Za-z_][\w.]*)`)
	imageLine = regexp.MustCompile(`(?m)^[ \t]*image[ \t]+([\w \t-]+?)[ \t]*[=:]`)
)

func (g *Game) readSource(text string) {
	for _, m := range labelLine.FindAllStringSubmatch(text, -1) {
		g.labels[m[1]] = true
	}
	for _, m := range imageLine.FindAllStringSubmatch(text, -1) {
		g.images[words(m[1])] = true
	}
	g.readCode(text)
	g.own.units = append(g.own.units, units(sourceMarks(text))...)
}

// hasAny is a quick look before a slower one.
func hasAny(code string, words ...string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(code, w) })
}

func (g *Game) readCode(code string) {
	if !hasAny(code, "unlock", "Replay", "seen_", "Gallery", "condition", "image", "config") {
		return
	}
	f := &g.found
	// literal notes every text argument given by position.
	literal := func(c call, into map[string]bool, unknown *bool, limit int, names ...string) {
		for i, a := range c.args {
			if a.name != "" && (len(names) == 0 || a.name != names[0]) || a.name == "" && i >= limit {
				continue
			}
			if s, ok := plainText(a.code); ok {
				into[words(s)] = true
			} else {
				*unknown = true
			}
		}
	}
	readCode(code, func(c call) {
		switch c.name {
		case "Gallery":
			f.gallery = true
		case "unlock_image":
			literal(c, f.images, &f.anyImage, 1000)
		case "unlock":
			if c.object != "" && c.object != "achievement" {
				literal(c, f.maybe, &f.maybeAny, 1000)
			}
		case "seen_image":
			literal(c, f.images, &f.anyImage, 1, "name")
		case "seen_label":
			literal(c, f.labels, &f.anyLabel, 1, "label")
		case "Replay":
			literal(c, f.labels, &f.anyLabel, 1, "label")
		case "image":
			if c.object == "renpy" && len(c.args) > 1 {
				if s, ok := plainText(c.args[0].code); ok {
					g.images[words(s)] = true
				}
			}
		}
	}, func(name string, value []token) {
		if len(value) > 3 && value[0].text == "_" { // _("text to translate")
			value = value[2 : len(value)-1]
		}
		s, ok := plainText(value)
		switch name {
		case "save_directory":
			none := len(value) == 1 && value[0].text == "None"
			f.saveDir, f.saveDirBad = s, !ok && !none || s != "" && !filepath.IsLocal(filepath.FromSlash(s))
		case "name":
			f.name = s
		}
	})
}

func (g *Game) finish() error {
	f := &g.found
	if f.saveDirBad {
		return errors.New("this game works out the name of its save folder while it runs, which this version does not support yet")
	}
	g.SaveDir, g.Name = f.saveDir, f.name
	g.own.extra = g.readCode
	g.own.find()
	if g.Name == "" {
		g.Name = filepath.Base(g.Folder)
	}
	// "unlock" is a common word, so it only counts for pictures that exist,
	// or when the game has a gallery.
	for name := range f.maybe {
		if g.images[name] {
			f.images[name] = true
		}
	}
	g.AllPictures = f.anyImage || f.maybeAny && f.gallery
	g.AllScenes = f.anyLabel
	if g.AllPictures {
		for name := range g.images {
			f.images[name] = true
		}
	}
	scenes := map[string]bool{}
	for name := range g.labels {
		if f.labels[name] || g.AllScenes && !strings.HasPrefix(name, "_") {
			scenes[name] = true
		}
	}
	g.Pictures, g.Scenes = sorted(f.images), sorted(scenes)
	var notes []string
	g.Locks, notes = g.own.locks()
	g.Notes = append(g.Notes, notes...)
	return nil
}

func sorted(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for s := range set {
		if s != "" {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
