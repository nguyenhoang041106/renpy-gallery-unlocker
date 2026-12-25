package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unsafe"
)

// A Python pickle is a list of small steps that build a value. Python's own
// reader can be made to run any program by those steps. This reader only
// notes what they describe: it never imports or calls anything.

type Kind uint8

const (
	KNone Kind = iota
	KBool
	KNumber
	KText
	KBytes
	KList // also sets
	KTuple
	KDict
	KName   // a class or function, by name only
	KObject // something a class would have built
)

type Node struct {
	Kind  Kind
	True  bool
	Text  string // text, bytes, or a number as written
	Class string // for KName and KObject, like renpy.ast.Label
	Items []*Node
	Pairs []Pair
	Args  *Node // KObject: what the class was called with
	State *Node // KObject: its fields
	made  int   // where the step after the one that made it starts
	spans []span
}

// span is where the steps of a list item are, as valFrom, valTo and lone.
type span struct {
	from, to int
	lone     bool
}

// Pair is one dict entry, with the places in the file of its parts.
type Pair struct {
	Key, Val       *Node
	valFrom, valTo int
	lone           bool // stored by a step of its own, at valTo
}

type Pickle struct {
	Root    *Node
	Texts   []*Node // every text in the file
	Objects []*Node // every object in the file
	data    []byte
	proto   int
	frames  []int
	builds  map[*Node]int // where the fields of an object are applied
}

// Key names one entry of the "seen" lists: a label, or an image, whose name
// is stored as a tuple of its words.
type Key struct {
	Name  string
	Tuple bool
}

var errPickle = errors.New("the data in this file is damaged or of an unknown kind")

type slot struct {
	n  *Node
	at int
}

func ParsePickle(data []byte) (p *Pickle, err error) {
	p = &Pickle{data: data, builds: map[*Node]int{}}
	defer func() {
		// Reading past the end or taking from an empty stack ends up here.
		if r := recover(); r != nil {
			p, err = nil, errPickle
		}
	}()
	if err := p.run(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Pickle) run() error {
	d := p.data
	text := unsafe.String(unsafe.SliceData(d), len(d))
	var stack []slot
	var marks []int // stack sizes
	var markAt []int
	memo := map[uint64]*Node{}
	pos, at := 0, 0

	take := func(n uint64) string {
		if n > uint64(len(d)-pos) {
			panic(errPickle)
		}
		s := text[pos : pos+int(n)]
		pos += int(n)
		return s
	}
	line := func() string {
		n := strings.IndexByte(text[pos:], '\n')
		s := text[pos : pos+n]
		pos += n + 1
		return s
	}
	u8 := func() uint64 { pos++; return uint64(d[pos-1]) }
	u32 := func() uint64 { pos += 4; return uint64(binary.LittleEndian.Uint32(d[pos-4:])) }
	u64 := func() uint64 { pos += 8; return binary.LittleEndian.Uint64(d[pos-8:]) }
	push := func(n *Node, from int) {
		n.made = pos
		switch n.Kind {
		case KText:
			p.Texts = append(p.Texts, n)
		case KObject:
			p.Objects = append(p.Objects, n)
		}
		stack = append(stack, slot{n, from})
	}
	floor := func() int {
		if len(marks) == 0 {
			return 0
		}
		return marks[len(marks)-1]
	}
	pop := func() slot {
		if len(stack) <= floor() {
			panic(errPickle)
		}
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return s
	}
	top := func() *Node {
		if len(stack) <= floor() {
			panic(errPickle)
		}
		return stack[len(stack)-1].n
	}
	popMark := func() ([]slot, int) {
		n, from := marks[len(marks)-1], markAt[len(markAt)-1]
		marks, markAt = marks[:len(marks)-1], markAt[:len(markAt)-1]
		items := append([]slot(nil), stack[n:]...)
		stack = stack[:n]
		return items, from
	}
	nodes := func(items []slot) []*Node {
		out := make([]*Node, len(items))
		for i, s := range items {
			out[i] = s.n
		}
		return out
	}
	put := func(n uint64) { memo[n] = top() }
	get := func(n uint64) {
		v, ok := memo[n]
		if !ok {
			panic(errPickle)
		}
		stack = append(stack, slot{v, at})
	}
	setItems := func(dict *Node, items []slot, end int, lone bool) {
		if len(items)%2 != 0 {
			panic(errPickle)
		}
		for i := 0; i < len(items); i += 2 {
			to := end
			if i+2 < len(items) {
				to = items[i+2].at
			}
			dict.Pairs = append(dict.Pairs, Pair{items[i].n, items[i+1].n, items[i+1].at, to, lone})
		}
	}
	addItems := func(l *Node, items []slot, end int) {
		for i, s := range items {
			to := end
			if i+1 < len(items) {
				to = items[i+1].at
			}
			l.Items = append(l.Items, s.n)
			l.spans = append(l.spans, span{s.at, to, false})
		}
	}
	object := func(cls, args slot) {
		n := &Node{Kind: KObject, Class: cls.n.Class, Args: args.n}
		// A set is stored as a call with the list of its members.
		push(n, cls.at)
	}
	num := func(s string) { push(&Node{Kind: KNumber, Text: s}, at) }
	str := func(s string) { push(&Node{Kind: KText, Text: s}, at) }
	byt := func(s string) { push(&Node{Kind: KBytes, Text: s}, at) }

	for {
		at = pos
		op := d[pos]
		pos++
		switch op {
		case 0x80: // PROTO
			p.proto = int(u8())
			if p.proto > 5 {
				return errPickle
			}
		case 0x95: // FRAME
			u64()
			p.frames = append(p.frames, at)
		case '.':
			p.Root = pop().n
			if len(stack) != 0 || len(marks) != 0 {
				return errPickle
			}
			return nil

		case 'N':
			push(&Node{Kind: KNone}, at)
		case 0x88:
			push(&Node{Kind: KBool, True: true}, at)
		case 0x89:
			push(&Node{Kind: KBool}, at)
		case 'I':
			switch s := line(); s {
			case "01", "00":
				push(&Node{Kind: KBool, True: s == "01"}, at)
			default:
				num(s)
			}
		case 'L':
			num(strings.TrimSuffix(line(), "L"))
		case 'F':
			num(line())
		case 'J':
			num(strconv.Itoa(int(int32(u32()))))
		case 'K':
			num(strconv.Itoa(int(u8())))
		case 'M':
			lo := u8()
			num(strconv.Itoa(int(lo | u8()<<8)))
		case 0x8a:
			num(large(take(u8())))
		case 0x8b:
			num(large(take(u32())))
		case 'G':
			f := math.Float64frombits(binary.BigEndian.Uint64([]byte(take(8))))
			num(strconv.FormatFloat(f, 'g', -1, 64))

		case 'S': // text of Python 2, quoted
			s := line()
			if len(s) < 2 {
				return errPickle
			}
			str(s[1 : len(s)-1])
		case 'V':
			str(line())
		case 'U':
			str(take(u8()))
		case 'T', 'X':
			str(take(u32()))
		case 0x8c:
			str(take(u8()))
		case 0x8d:
			str(take(u64()))
		case 'C':
			byt(take(u8()))
		case 'B':
			byt(take(u32()))
		case 0x8e, 0x96:
			byt(take(u64()))

		case '(':
			marks, markAt = append(marks, len(stack)), append(markAt, at)
		case '0':
			if len(marks) > 0 && len(stack) == floor() {
				popMark()
			} else {
				pop()
			}
		case '1':
			popMark()
		case '2':
			stack = append(stack, slot{top(), at})

		case ']', 0x8f:
			push(&Node{Kind: KList}, at)
		case 'l', 0x91:
			items, from := popMark()
			n := &Node{Kind: KList}
			addItems(n, items, at)
			push(n, from)
		case 'a':
			v := pop()
			l := top()
			l.Items = append(l.Items, v.n)
			l.spans = append(l.spans, span{v.at, at, true})
		case 'e', 0x90:
			items, _ := popMark()
			addItems(top(), items, at)
		case ')':
			push(&Node{Kind: KTuple}, at)
		case 0x85, 0x86, 0x87:
			n := int(op) - 0x84
			if len(stack)-n < floor() {
				return errPickle
			}
			items := stack[len(stack)-n:]
			t := &Node{Kind: KTuple, Items: nodes(items)}
			from := items[0].at
			stack = stack[:len(stack)-n]
			push(t, from)
		case 't':
			items, from := popMark()
			push(&Node{Kind: KTuple, Items: nodes(items)}, from)
		case '}':
			push(&Node{Kind: KDict}, at)
		case 'd':
			items, from := popMark()
			n := &Node{Kind: KDict}
			setItems(n, items, at, false)
			push(n, from)
		case 's':
			v, k := pop(), slot{}
			k = pop()
			setItems(top(), []slot{k, v}, at, true)
		case 'u':
			items, _ := popMark()
			setItems(top(), items, at, false)

		case 'c':
			m := line()
			push(&Node{Kind: KName, Class: m + "." + line()}, at)
		case 0x93:
			name, module := pop(), slot{}
			module = pop()
			push(&Node{Kind: KName, Class: module.n.Text + "." + name.n.Text}, module.at)
		case 'i':
			m := line()
			c := m + "." + line()
			items, from := popMark()
			push(&Node{Kind: KObject, Class: c, Args: &Node{Kind: KTuple, Items: nodes(items)}}, from)
		case 'o':
			items, from := popMark()
			push(&Node{Kind: KObject, Class: items[0].n.Class, Args: &Node{Kind: KTuple, Items: nodes(items[1:])}}, from)
		case 'R', 0x81:
			args := pop()
			object(pop(), args)
		case 0x92:
			pop() // named arguments
			args := pop()
			object(pop(), args)
		case 'b':
			state := pop()
			n := top()
			// Python stores (None, fields) for objects with fixed fields.
			if s := state.n; s.Kind == KTuple && len(s.Items) == 2 && s.Items[1].Kind == KDict &&
				(s.Items[0].Kind == KNone || s.Items[0].Kind == KDict && len(s.Items[0].Pairs) == 0) {
				n.State = s.Items[1]
			} else {
				n.State = state.n
				if s.Kind == KDict {
					p.builds[n] = at
				}
			}
		case 'P':
			line()
			push(&Node{Kind: KObject, Class: "stored elsewhere"}, at)
		case 'Q':
			pop()
			push(&Node{Kind: KObject, Class: "stored elsewhere"}, at)

		case 'p', 'g':
			n, err := strconv.ParseUint(line(), 10, 63)
			if err != nil {
				return errPickle
			}
			if op == 'p' {
				put(n)
			} else {
				get(n)
			}
		case 'q':
			put(u8())
		case 'r':
			put(u32())
		case 0x94:
			put(uint64(len(memo)))
		case 'h':
			get(u8())
		case 'j':
			get(u32())
		default:
			return errPickle
		}
	}
}

// large reads a number stored as bytes, if it is positive and fits.
func large(b string) string {
	negative := b != "" && b[len(b)-1] > 127
	b = strings.TrimRight(b, "\x00")
	if negative || len(b) > 8 {
		return "large"
	}
	n := uint64(0)
	for i := range len(b) {
		n |= uint64(b[i]) << (8 * i)
	}
	return strconv.FormatUint(n, 10)
}

// Get returns the value stored under a text key, or nil.
func (n *Node) Get(key string) *Node {
	if n == nil {
		return nil
	}
	// The last one wins, as in Python.
	for i := len(n.Pairs) - 1; i >= 0; i-- {
		if k := n.Pairs[i].Key; k.Kind == KText && k.Text == key {
			return n.Pairs[i].Val
		}
	}
	return nil
}

// key turns a dict key into a Key, if it is one this program knows.
func (n *Node) key() (Key, bool) {
	switch n.Kind {
	case KText:
		return Key{n.Text, false}, true
	case KTuple:
		words := make([]string, len(n.Items))
		for i, w := range n.Items {
			if w.Kind != KText {
				return Key{}, false
			}
			words[i] = w.Text
		}
		return Key{strings.Join(words, " "), true}, true
	}
	return Key{}, false
}

// Keys returns the known keys whose value is true.
func (n *Node) Keys() map[Key]bool {
	out := map[Key]bool{}
	if n == nil {
		return out
	}
	for _, p := range n.Pairs {
		if k, ok := p.Key.key(); ok && p.Val.Kind == KBool {
			out[k] = p.Val.True
		}
	}
	return out
}

// An Edit puts bytes in, and leaves some out, at one place of the file.
type Edit struct {
	at, drop int
	put      []byte
}

func textStep(s string) []byte {
	return append(binary.LittleEndian.AppendUint32([]byte{'X'}, uint32(len(s))), s...)
}

func (k Key) steps() []byte {
	if !k.Tuple {
		return textStep(k.Name)
	}
	words := strings.Fields(k.Name)
	var b []byte
	for _, w := range words {
		b = append(b, textStep(w)...)
	}
	if n := len(words); n >= 1 && n <= 3 {
		return append(b, byte(0x84+n))
	}
	return append(append([]byte{'('}, b...), 't')
}

// AddKeys sets each key to true. All the bytes that were there stay the same.
func (p *Pickle) AddKeys(dict *Node, keys []Key) []Edit {
	if len(keys) == 0 {
		return nil
	}
	b := []byte{'('}
	for _, k := range keys {
		b = append(append(b, k.steps()...), 0x88)
	}
	return []Edit{{at: dict.made, put: append(b, 'u')}}
}

// AddField gives an object a new field: a dict in which each key is true.
func (p *Pickle) AddField(obj *Node, name string, keys []Key) []Edit {
	at := p.builds[obj]
	b := append([]byte{'('}, textStep(name)...)
	b = append(b, '}', '(')
	for _, k := range keys {
		b = append(append(b, k.steps()...), 0x88)
	}
	return []Edit{{at: at, put: append(b, 'u', 'u')}}
}

// RemoveKeys leaves out the entries for keys. The steps that made the entry
// stay, because later parts of the file may use the same texts again; the
// results are thrown away.
func (p *Pickle) RemoveKeys(dict *Node, keys []Key) []Edit {
	gone, numbers := map[Key]bool{}, map[string]bool{}
	for _, k := range keys {
		gone[k] = true
		if !k.Tuple {
			numbers[strconv.FormatUint(seenNumber(k.Name), 10)] = true
		}
	}
	var out []Edit
	for _, e := range dict.Pairs {
		if k, ok := e.Key.key(); ok && gone[k] || e.Key.Kind == KNumber && numbers[e.Key.Text] {
			drop := 0
			if e.lone {
				drop = 1
			}
			out = append(out, Edit{at: e.valFrom, put: []byte{'0'}}, Edit{at: e.valTo, drop: drop, put: []byte{'0'}})
		}
	}
	return out
}

// SetField gives an object a field, in place of any older one of that name.
func (p *Pickle) SetField(obj *Node, name string, v Value) Edit {
	put := append(textStep(name), v.step(), 's')
	return Edit{at: p.builds[obj], put: put}
}

func (v Value) step() byte {
	switch v {
	case Yes:
		return 0x88
	case No:
		return 0x89
	}
	return 'N'
}

// AddItem puts a name in a list, or gives it the value v in a dict.
func (p *Pickle) AddItem(box *Node, name string, v Value, dict bool) []Edit {
	put := textStep(name)
	if !dict {
		return []Edit{{at: box.made, put: append(put, 'a')}}
	}
	for _, e := range box.Pairs {
		if e.Key.Kind == KText && e.Key.Text == name {
			// The old value is made and thrown away, and the new one used.
			return []Edit{{at: e.valTo, put: []byte{'0', v.step()}}}
		}
	}
	return []Edit{{at: box.made, put: append(put, v.step(), 's')}}
}

// RemoveItem takes a name out of a list.
func (p *Pickle) RemoveItem(list *Node, name string) []Edit {
	var out []Edit
	for i, n := range list.Items {
		if n.Kind == KText && n.Text == name {
			s := list.spans[i]
			drop := 0
			if s.lone {
				drop = 1
			}
			out = append(out, Edit{at: s.to, drop: drop, put: []byte{'0'}})
		}
	}
	return out
}

// Edit returns a copy of the file with the edits made, after reading it back.
func (p *Pickle) Edit(edits []Edit) ([]byte, error) {
	if p.proto < 2 {
		return nil, fmt.Errorf("%w (protocol %d)", errPickle, p.proto)
	}
	edits = append([]Edit(nil), edits...)
	for _, at := range p.frames {
		// Frames only help to read faster, and their sizes would be wrong now.
		edits = append(edits, Edit{at: at, drop: 9})
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].at < edits[j].at })
	var out bytes.Buffer
	from := 0
	for _, e := range edits {
		if e.at < from {
			return nil, errPickle
		}
		out.Write(p.data[from:e.at])
		out.Write(e.put)
		from = e.at + e.drop
	}
	out.Write(p.data[from:])
	if _, err := ParsePickle(out.Bytes()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
