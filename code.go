package main

import "strings"

// A small reader for the bits of Python code that matter here: calls such as
// Replay("ending") and settings such as config.save_directory = "name".

type token struct {
	kind byte // 'n' name or number, 's' text, 'o' anything else
	text string
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func tokens(code string) []token {
	var out []token
	for i := 0; i < len(code); {
		c := code[i]
		switch {
		case c == '#':
			for i < len(code) && code[i] != '\n' {
				i++
			}
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '\\' && i+1 < len(code) && code[i+1] == '\n':
			i += 2
		case c == '"' || c == '\'':
			text, next := quoted(code, i, false)
			out = append(out, token{'s', text})
			i = next
		case isWord(c):
			j := i
			for j < len(code) && isWord(code[j]) {
				j++
			}
			word := code[i:j]
			if j < len(code) && (code[j] == '"' || code[j] == '\'') && len(word) <= 2 && strings.Trim(strings.ToLower(word), "rbuf") == "" {
				text, next := quoted(code, j, strings.ContainsAny(word, "rR"))
				kind := byte('s')
				if strings.ContainsAny(word, "fF") && strings.Contains(text, "{") {
					kind = 'o' // its text is only known while the game runs
				}
				out = append(out, token{kind, text})
				i = next
				continue
			}
			out = append(out, token{'n', word})
			i = j
		default:
			out = append(out, token{'o', string(c)})
			i++
		}
	}
	return out
}

// quoted reads the text that starts at code[i] and returns where it ends.
func quoted(code string, i int, raw bool) (string, int) {
	end := code[i : i+1]
	if strings.HasPrefix(code[i:], strings.Repeat(end, 3)) {
		end = strings.Repeat(end, 3)
	}
	var b strings.Builder
	for i += len(end); i < len(code); i++ {
		if strings.HasPrefix(code[i:], end) {
			return b.String(), i + len(end)
		}
		if code[i] == '\\' && i+1 < len(code) && !raw {
			i++
			if code[i] == 'n' {
				b.WriteByte('\n')
				continue
			}
		}
		b.WriteByte(code[i])
	}
	return b.String(), len(code)
}

// text joins tokens that are only text, as Python joins "a" "b".
func plainText(ts []token) (string, bool) {
	var b strings.Builder
	n := 0
	for _, t := range ts {
		if t.kind == 's' {
			b.WriteString(t.text)
			n++
		} else if t.text != "\n" {
			return "", false
		}
	}
	return b.String(), n > 0
}

type arg struct {
	name string // empty when given by position
	code []token
}

// split reads the arguments of the call whose "(" is at ts[i].
func split(ts []token, i int) []arg {
	var out []arg
	var cur []token
	depth := 0
	flush := func() {
		a := arg{code: cur}
		var solid []token
		for _, t := range cur {
			if t.text != "\n" || t.kind == 's' {
				solid = append(solid, t)
			}
		}
		if len(solid) > 2 && solid[0].kind == 'n' && solid[1].text == "=" && solid[1].kind == 'o' && solid[2].text != "=" {
			a.name, a.code = solid[0].text, solid[2:]
		}
		if len(solid) > 0 {
			out = append(out, a)
		}
		cur = nil
	}
	for ; i < len(ts); i++ {
		t := ts[i]
		if t.kind == 'o' && len(t.text) == 1 {
			switch t.text[0] {
			case '(', '[', '{':
				if depth++; depth == 1 {
					continue
				}
			case ')', ']', '}':
				if depth--; depth == 0 {
					flush()
					return out
				}
			case ',':
				if depth == 1 {
					flush()
					continue
				}
			}
		}
		cur = append(cur, t)
	}
	flush()
	return out
}

type call struct {
	object, name string
	args         []arg
}

// readCode reports every call by name, and every value set for config.x.
func readCode(code string, onCall func(call), onConfig func(name string, value []token)) {
	ts := tokens(code)
	is := func(i int, text string) bool { return i >= 0 && i < len(ts) && ts[i].kind != 's' && ts[i].text == text }
	for i, t := range ts {
		if t.kind != 'n' {
			continue
		}
		if t.text == "config" && !is(i-1, ".") && is(i+1, ".") && is(i+3, "=") && !is(i+4, "=") {
			j, depth := i+4, 0
			for ; j < len(ts); j++ {
				if is(j, "\n") && depth == 0 {
					break
				}
				if ts[j].kind == 'o' && strings.Contains("([{", ts[j].text) {
					depth++
				} else if ts[j].kind == 'o' && strings.Contains(")]}", ts[j].text) {
					depth--
				}
			}
			onConfig(ts[i+2].text, ts[i+4:j])
		}
		if is(i+1, "(") && !is(i-1, "def") && !is(i-1, "class") {
			c := call{name: t.text, args: split(ts, i+1)}
			if is(i-1, ".") && i > 1 {
				c.object = ts[i-2].text
			}
			onCall(c)
		}
	}
}
