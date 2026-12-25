package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// Many games keep their own marks for what the player has found, such as
// persistent.saw_beach = True, and their gallery looks at those. This file
// finds the marks that a gallery looks at and that the story itself sets.

// Lock is one such mark. A mark can also be a name in a list, set or dict.
type Lock struct {
	Field string
	Item  string `json:",omitempty"`
	Off   bool   `json:",omitempty"` // open when the mark is False, not True
}

func (l Lock) String() string {
	switch {
	case l.Item != "":
		return l.Field + ": " + l.Item
	case l.Off:
		return l.Field + " off"
	}
	return l.Field
}

// Value is what a progress file says about a lock.
type Value string

const (
	None    Value = ""        // not set
	No      Value = "no"      // False or 0
	Yes     Value = "yes"     // True
	Other   Value = "other"   // something else, which this program leaves alone
	NoPlace Value = "noplace" // the list that the name belongs in is not there yet
)

// Closed reports whether the lock is closed and can be opened.
func (l Lock) Closed(v Value) bool {
	if l.Off {
		return v == None || v == Yes
	}
	return v == None || v == No
}

// A unit is one label, screen or other block of a script.
type unit struct {
	kind, name string
	code       strings.Builder
	jumps      []string
}

type mark struct {
	line, rank int
	kind, name string // "code" for a piece of code, "jump" for a jump or call
}

// units puts the pieces of one script file back in order.
func units(marks []mark) []*unit {
	sort.SliceStable(marks, func(i, j int) bool {
		a, b := marks[i], marks[j]
		return a.line < b.line || a.line == b.line && a.rank < b.rank
	})
	cur := &unit{}
	out := []*unit{cur}
	for _, m := range marks {
		switch m.kind {
		case "code":
			cur.code.WriteString(m.name + "\n")
		case "jump":
			cur.jumps = append(cur.jumps, m.name)
		default:
			cur = &unit{kind: m.kind, name: m.name}
			out = append(out, cur)
		}
	}
	return out
}

var (
	blockLine = regexp.MustCompile(`^(?:init[ \t]+(?:[-\d]+[ \t]+)?)?(label|screen|default|define|init|python|image|transform|style)\b[ \t]*([\w.]*)`)
	jumpLine  = regexp.MustCompile(`^[ \t]*(?:jump|call)[ \t]+(\w+)`)
	// Code of a compiled script that matters here. The words of notMine are in
	// it too, or a check for something paid would be missed.
	useful = regexp.MustCompile(`(?i)persistent|input|replay|seen_|make_button|==|!=|\bin\b|jump|call|` +
		`patr(eon|on)|support|premium|paid|pay|purchas|bought|buy|licen[sc]|dlc|passw|passc|code|serial|activat|subscri|` +
		`donat|donor|vip|demo|trial|steam|cheat|adult|nsfw|sfw|age|censor|consent|explicit`)
)

// sourceMarks reads the blocks of a .rpy file.
func sourceMarks(text string) []mark {
	var out []mark
	for i, line := range strings.Split(text, "\n") {
		if m := blockLine.FindStringSubmatch(line); m != nil {
			out = append(out, mark{i, 1, m[1], m[2]})
		}
		if m := jumpLine.FindStringSubmatch(line); m != nil {
			out = append(out, mark{i, 2, "jump", m[1]})
		}
		out = append(out, mark{i, 2, "code", line})
	}
	return out
}

var (
	// A screen for a gallery, by its name. A label needs a clearer name, since
	// a story can visit an art gallery.
	galleryScreen = regexp.MustCompile(`(?i)gallery|replay|recollect|memor(y|ies)|album|(^|_)cgs?(_|\d|$)|(^|_)extras?(_|$)|scene_?(select|room|list|menu)`)
	galleryLabel  = regexp.MustCompile(`(?i)^(cg|scene|image|picture|replay|h)?_?(gallery|replay|recollection|cg_?room|scene_?select)_?(menu|room|screen|page|loop|start)?_?\d*$`)

	// Words that point to something paid, a code, an age check or a setting.
	notMine = regexp.MustCompile(`^(patreon|patrons?|supporters?|premium|paid|pay|purchased?|bought|buy|licen[sc]ed?|dlcs?|password|passwd|passcode|code|codes|serial|activated|activation|subscribers?|subscribed|donat(e|ed|or|ion)|donor|vip|demo|trial|steam|cheats?|adults?|nsfw|sfw|age|censor(ed)?|uncensored|consent|explicit)$`)
)

func nameWords(name string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
		}
		cur = nil
	}
	lower := false
	for _, r := range name {
		if !unicode.IsLetter(r) || unicode.IsUpper(r) && lower {
			flush()
		}
		if unicode.IsLetter(r) {
			cur = append(cur, r)
		}
		lower = unicode.IsLower(r)
	}
	flush()
	return out
}

func leaveAlone(name string) bool {
	for _, w := range nameWords(name) {
		if notMine.MatchString(w) {
			return true
		}
	}
	return false
}

// use is all that the scripts do with one persistent field.
type use struct {
	values  map[string]bool // what the story sets it to: True, False, None, other
	items   map[string]bool // names the story puts in it
	fixed   bool            // items are also put in under names not known here
	setting bool            // the player can switch it
	guarded bool            // some of it is set behind a code or a check
	normal  string          // its value in a "default" line
}

type ownLocks struct {
	units  []*unit
	inputs map[string]bool
	uses   map[string]*use
	wanted map[string]bool // fields that a gallery looks at
	asked  map[string]bool // those named in a lock of Gallery or Replay
	extra  func(code string)
	odd    int // locks that ask for something else
}

func (o *ownLocks) use(field string) *use {
	u := o.uses[field]
	if u == nil {
		u = &use{values: map[string]bool{}, items: map[string]bool{}}
		o.uses[field] = u
	}
	return u
}

// persistentText returns x for the text "persistent.x".
func persistentText(ts []token) string {
	s, _ := plainText(ts)
	s = strings.TrimPrefix(s, "store.")
	if f, ok := strings.CutPrefix(s, "persistent."); ok {
		return f
	}
	return ""
}

func isPersistent(ts []token) bool {
	return len(ts) > 0 && ts[len(ts)-1].text == "persistent" && ts[len(ts)-1].kind == 'n'
}

var settingCall = regexp.MustCompile(`^(Toggle|Set|Cycle|Increment)(Field|Variable|Dict|SetMembership)$|(Field|Variable|Dict)(Input)?Value$`)

// value sorts the right side of an assignment.
func value(ts []token) string {
	if len(ts) == 1 && ts[0].kind == 'n' && (ts[0].text == "True" || ts[0].text == "False" || ts[0].text == "None") {
		return ts[0].text
	}
	return "other"
}

// members reads ["a", "b"], {"a"} or set(["a"]).
func members(ts []token) (names []string, ok bool) {
	ok = true
	for _, t := range ts {
		switch {
		case t.kind == 's':
			names = append(names, t.text)
		case t.kind == 'n' && t.text != "set":
			ok = false
		}
	}
	return names, ok && len(names) > 0
}

// reading is what one piece of code does with persistent fields.
type reading struct {
	set   func(field string, value []token)
	add   func(field string, names []string, known bool)
	read  func(field string)
	other func(call)
}

func readMarks(code string, r reading) {
	ts := tokens(code)
	is := func(i int, text string) bool { return i >= 0 && i < len(ts) && ts[i].kind != 's' && ts[i].text == text }
	// until returns the end of the line, or of the brackets, that start at i.
	until := func(i int) int {
		depth := 0
		for ; i < len(ts); i++ {
			if ts[i].kind != 'o' {
				continue
			}
			switch ts[i].text {
			case "(", "[", "{":
				depth++
			case ")", "]", "}":
				if depth--; depth < 0 {
					return i
				}
			case "\n", ";":
				if depth == 0 {
					return i
				}
			}
		}
		return i
	}
	put := func(field string, arg []token) {
		s, ok := plainText(arg)
		r.add(field, []string{s}, ok)
	}
	for i := range ts {
		if !is(i, "persistent") || is(i-1, ".") && !is(i-2, "store") || !is(i+1, ".") || i+2 >= len(ts) || ts[i+2].kind != 'n' {
			continue
		}
		field, j := ts[i+2].text, i+3
		switch {
		case strings.HasPrefix(field, "_") || is(j, "("):
		case is(j, "=") && !is(j+1, "="):
			r.set(field, ts[j+1:until(j+1)])
		case (is(j, "+") || is(j, "|")) && is(j+1, "="):
			if names, ok := members(ts[j+2 : until(j+2)]); ok {
				r.add(field, names, true)
			} else {
				r.set(field, nil)
			}
		case (is(j, "-") || is(j, "&") || is(j, "*") || is(j, "/")) && is(j+1, "="):
			r.set(field, nil)
		case is(j, ".") && (is(j+1, "append") || is(j+1, "add")) && is(j+2, "("):
			if args := split(ts, j+2); len(args) == 1 {
				put(field, args[0].code)
			}
		case is(j, ".") && (is(j+1, "remove") || is(j+1, "discard") || is(j+1, "clear")):
		case is(j, "["):
			end := until(j + 1)
			if is(end+1, "=") && !is(end+2, "=") {
				if value(ts[end+2:until(end+2)]) == "True" {
					put(field, ts[j+1:end])
				}
				continue
			}
			r.read(field)
		default:
			r.read(field)
		}
	}
	readCode(code, func(c call) {
		if len(c.args) >= 2 && isPersistent(c.args[0].code) {
			name, ok := plainText(c.args[1].code)
			if ok && !strings.HasPrefix(name, "_") {
				switch {
				case c.name == "getattr":
					r.read(name)
				case c.name == "setattr" && len(c.args) == 3:
					r.set(name, c.args[2].code)
				}
			}
		}
		r.other(c)
	}, func(string, []token) {})
}

func (o *ownLocks) isGallery(u *unit) bool {
	switch u.kind {
	case "label":
		return galleryLabel.MatchString(u.name)
	case "screen":
		if galleryScreen.MatchString(u.name) {
			return true
		}
		found := false
		readCode(u.code.String(), func(c call) { found = found || c.name == "Replay" || c.name == "make_button" }, func(string, []token) {})
		return found
	}
	return false
}

// guarded reports whether a block checks a typed code, or something paid.
func (o *ownLocks) guarded(u *unit) bool {
	if leaveAlone(u.name) {
		return true
	}
	var line []token
	check := func() bool {
		typed, compares, texts, empty := false, false, 0, 0
		for i, t := range line {
			switch {
			case t.kind == 's':
				texts++
				if t.text == "" {
					empty++
				}
			case t.kind == 'n' && o.inputs[t.text]:
				typed = true
			case t.text == "in" || i > 0 && t.text == "=" && line[i-1].kind == 'o' && (line[i-1].text == "=" || line[i-1].text == "!"):
				compares = true
			}
		}
		return typed && compares && (texts == 0 || empty < texts)
	}
	for _, t := range append(tokens(u.code.String()), token{'o', "\n"}) {
		if t.kind == 'o' && t.text == "\n" {
			if check() {
				return true
			}
			line = line[:0]
			continue
		}
		if t.kind == 'n' && leaveAlone(t.text) {
			return true
		}
		line = append(line, t)
	}
	return false
}

// find fills in what is known of every field.
func (o *ownLocks) find() {
	o.inputs, o.uses, o.wanted, o.asked = map[string]bool{}, map[string]*use{}, map[string]bool{}, map[string]bool{}
	ignore := func(string) {}
	for _, u := range o.units {
		code := u.code.String()
		if !strings.Contains(strings.ToLower(code), "input") {
			continue
		}
		ts := tokens(code)
		for i := 0; i+4 < len(ts); i++ {
			if ts[i].kind == 'n' && ts[i+1].text == "=" && ts[i+2].text == "renpy" && ts[i+4].text == "input" {
				o.inputs[ts[i].text] = true
			}
		}
		readCode(code, func(c call) {
			if strings.HasSuffix(c.name, "InputValue") && len(c.args) > 0 {
				if s, ok := plainText(c.args[len(c.args)-1].code); ok {
					o.inputs[s] = true
				}
				if s, ok := plainText(c.args[0].code); ok {
					o.inputs[s] = true
				}
			}
		}, func(string, []token) {})
	}
	for _, u := range o.units {
		if code := u.code.String(); hasAny(code, "ump(", "all(") {
			readCode(code, func(c call) {
				if (c.name == "jump" || c.name == "Jump" || c.name == "call" || c.name == "Call") && len(c.args) > 0 {
					if s, ok := plainText(c.args[0].code); ok {
						u.jumps = append(u.jumps, s)
					}
				}
			}, func(string, []token) {})
		}
	}

	// A block that is only reached from guarded blocks is guarded too.
	guarded := map[*unit]bool{}
	from := map[string][2]int{} // jumps from guarded blocks, and from others
	for _, u := range o.units {
		guarded[u] = o.guarded(u)
		for _, to := range u.jumps {
			n := from[to]
			if guarded[u] {
				n[0]++
			} else {
				n[1]++
			}
			from[to] = n
		}
	}
	for _, u := range o.units {
		if n := from[u.name]; u.kind == "label" && n[0] > 0 && n[1] == 0 {
			guarded[u] = true
		}
	}

	ask := func(code string) {
		o.extra(code)
		known := strings.Contains(code, "seen_")
		readMarks(code, reading{
			set: func(string, []token) {}, add: func(string, []string, bool) {}, other: func(call) {},
			read: func(f string) { o.wanted[f], o.asked[f], known = true, true, true },
		})
		if c := strings.TrimSpace(code); !known && c != "None" && c != "False" {
			o.odd++
		}
	}
	for _, u := range o.units {
		code := u.code.String()
		if u.kind == "default" {
			if f, ok := strings.CutPrefix(strings.TrimPrefix(u.name, "store."), "persistent."); ok {
				var last []token
				for _, t := range tokens(code) {
					if t.text != "\n" {
						last = append(last, t)
					}
				}
				if n := len(last); n > 1 && last[n-2].text == "=" {
					o.use(f).normal = value(last[n-1:])
				}
			}
			continue
		}
		if !hasAny(code, "persistent", "condition", "Replay") {
			continue
		}
		gallery := o.isGallery(u)
		r := reading{
			set: func(f string, v []token) {
				switch {
				case gallery:
				case guarded[u]:
					o.use(f).guarded = true
				default:
					o.use(f).values[value(v)] = true
				}
			},
			add: func(f string, names []string, known bool) {
				if gallery {
					return
				}
				if !known {
					o.use(f).fixed = true
					return
				}
				if guarded[u] {
					o.use(f).guarded = true
					return
				}
				for _, n := range names {
					o.use(f).items[n] = true
				}
			},
			read: ignore,
			other: func(c call) {
				if settingCall.MatchString(c.name) && len(c.args) > 0 {
					if f := persistentText(c.args[0].code); f != "" {
						o.use(f).setting = true
					}
					if len(c.args) > 1 && isPersistent(c.args[0].code) {
						if f, ok := plainText(c.args[1].code); ok {
							o.use(f).setting = true
						}
					}
				}
				if c.name == "condition" && c.object != "" && len(c.args) > 0 {
					if s, ok := plainText(c.args[0].code); ok {
						ask(s)
					}
				}
				if c.name == "Replay" {
					for i, a := range c.args {
						if a.name == "locked" || a.name == "" && i == 2 {
							var b strings.Builder
							for _, t := range a.code {
								if t.kind == 's' {
									fmt.Fprintf(&b, "%q ", t.text)
								} else {
									b.WriteString(t.text + " ")
								}
							}
							ask(b.String())
						}
					}
				}
			},
		}
		if gallery {
			r.read = func(f string) { o.wanted[f] = true }
		}
		readMarks(code, r)
	}
}

// locks returns what can be opened, and notes about the rest.
func (o *ownLocks) locks() (out []Lock, notes []string) {
	var alone, unknown []string
	for f := range o.wanted {
		u := o.use(f)
		switch {
		case u.setting:
		case leaveAlone(f):
			alone = append(alone, f)
		case len(u.items) > 0:
			for n := range u.items {
				out = append(out, Lock{Field: f, Item: n})
			}
			if u.guarded {
				alone = append(alone, f)
			}
			if u.fixed {
				unknown = append(unknown, f)
			}
		case u.values["other"] || u.fixed:
			unknown = append(unknown, f)
		case u.values["True"] && u.normal != "True":
			out = append(out, Lock{Field: f})
		case u.values["False"] && u.normal == "True":
			out = append(out, Lock{Field: f, Off: true})
		case u.guarded:
			alone = append(alone, f)
		case o.asked[f]:
			unknown = append(unknown, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	sort.Strings(alone)
	sort.Strings(unknown)
	if len(alone) > 0 {
		notes = append(notes, "Left alone, because they look like a paid extra, a code or an age check: "+strings.Join(alone, ", ")+".")
	}
	if len(unknown) > 0 {
		notes = append(notes, "Not opened, because they count something or get a value that this tool cannot work out: "+strings.Join(unknown, ", ")+".")
	}
	if o.odd > 0 {
		notes = append(notes, fmt.Sprintf("Not opened: %s with a check of another kind.", count(o.odd, "gallery entry", "gallery entries")))
	}
	return out, notes
}
