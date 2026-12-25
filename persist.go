package main

import (
	"bytes"
	"compress/zlib"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Ren'Py keeps what a player has seen in a file named "persistent": a
// compressed pickle, followed by lines with signatures. Each PC has its own
// signing key, and a game ignores a file that no trusted key has signed.

type Keys struct {
	signing []signingKey
	trusted []*ecdsa.PublicKey
}

type signingKey struct {
	private *ecdsa.PrivateKey
	public  string // as written in the key file
}

// ReadKeys reads the keys Ren'Py made on this PC. A PC without any is fine:
// older versions of Ren'Py do not sign.
func ReadKeys(tokens string) (*Keys, error) {
	k := &Keys{}
	b, err := os.ReadFile(filepath.Join(tokens, "security_keys.txt"))
	if errors.Is(err, os.ErrNotExist) {
		return k, nil
	}
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) == 3 && f[0] == "signing-key":
			der, err := base64.StdEncoding.DecodeString(f[1])
			if err != nil {
				continue
			}
			if key, err := x509.ParseECPrivateKey(der); err == nil {
				k.signing = append(k.signing, signingKey{key, f[2]})
				k.trusted = append(k.trusted, &key.PublicKey)
			}
		case len(f) == 2 && f[0] == "verifying-key":
			if key := publicKey(f[1]); key != nil {
				k.trusted = append(k.trusted, key)
			}
		}
	}
	return k, nil
}

func publicKey(b64 string) *ecdsa.PublicKey {
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil
	}
	key, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil
	}
	ec, _ := key.(*ecdsa.PublicKey)
	return ec
}

const maxPersistent = 256 << 20

type Persistent struct {
	pickle *Pickle
	root   *Node
	keys   *Keys
	signed bool
}

var (
	errNotPersistent = errors.New("the game's progress file is damaged, or is not one that Ren'Py made")
	errForeign       = errors.New("the progress file was signed on another computer, so the game itself would ignore it. Start the game once on this PC, play a little and close it")
	errAltered       = errors.New("the progress file does not match its signature, so it was damaged or changed by another program. Nothing was changed")
	errNewSignature  = errors.New("this game uses the newest kind of signature, which this version does not support yet. Nothing was changed")
)

// unpack opens a compressed block and returns what follows it.
func unpack(data []byte, limit int64) (plain, rest []byte, err error) {
	r := bytes.NewReader(data)
	z, err := zlib.NewReader(r)
	if err != nil {
		return nil, nil, err
	}
	plain, err = io.ReadAll(io.LimitReader(z, limit+1))
	if err == nil && int64(len(plain)) > limit {
		err = errors.New("too large")
	}
	if err != nil {
		return nil, nil, err
	}
	return plain, data[len(data)-r.Len():], nil
}

func ParsePersistent(data []byte, keys *Keys) (*Persistent, error) {
	plain, tail, err := unpack(data, maxPersistent)
	if err != nil {
		return nil, errNotPersistent
	}
	p := &Persistent{keys: keys}
	if err := p.checkSignature(plain, string(tail)); err != nil {
		return nil, err
	}
	if p.pickle, err = ParsePickle(plain); err != nil {
		return nil, errNotPersistent
	}
	p.root = p.pickle.Root
	if p.root.Class != "renpy.persistent.Persistent" || p.pickle.builds[p.root] == 0 {
		return nil, errNotPersistent
	}
	for _, name := range []string{"_seen_images", "_seen_ever"} {
		if n := p.root.State.Get(name); n != nil && n.Kind != KDict && n.Kind != KObject {
			return nil, errNotPersistent
		}
	}
	return p, nil
}

func (p *Persistent) checkSignature(plain []byte, tail string) error {
	known := false
	for _, line := range strings.Split(tail, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if f[0] == "mldsa-signature" {
			return errNewSignature
		}
		if f[0] != "signature" || len(f) != 3 {
			return errNotPersistent
		}
		p.signed = true
		key := publicKey(f[1])
		sig, err := base64.StdEncoding.DecodeString(f[2])
		if key == nil || err != nil || len(sig) != 64 {
			continue
		}
		for _, k := range p.keys.trusted {
			if k.Equal(key) {
				known = true
				sum := sha1.Sum(plain)
				if ecdsa.Verify(key, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
					return nil
				}
			}
		}
	}
	switch {
	case !p.signed:
		return nil
	case known:
		return errAltered
	}
	return errForeign
}

func (p *Persistent) list(tuple bool) (string, *Node) {
	name := "_seen_ever"
	if tuple {
		name = "_seen_images"
	}
	return name, p.root.State.Get(name)
}

func (p *Persistent) Has(k Key) bool { return len(p.Missing([]Key{k})) == 0 }

// seenNumber is what newer versions of Ren'Py store in place of a label.
func seenNumber(label string) uint64 {
	n := uint64(0xcbf29ce484222325)
	for _, r := range label {
		n = (n ^ uint64(r)) * 0x100000001b3
	}
	return n
}

// box returns the list or dict that holds the names of a field. A set is
// stored as a dict, or as a call with a list.
func (p *Persistent) box(field string) (box *Node, dict, set bool) {
	v := p.root.State.Get(field)
	if v == nil {
		return nil, false, false
	}
	class := strings.ToLower(v.Class)
	switch {
	case v.Kind == KList || v.Kind == KObject && strings.HasSuffix(class, "list"):
		return v, false, false
	case v.Kind == KDict || v.Kind == KObject && strings.HasSuffix(class, "dict"):
		return v, true, false
	case v.Kind == KObject && strings.HasSuffix(class, "set"):
		for _, part := range []*Node{v.State, v.Args} {
			if part != nil && part.Kind == KTuple && len(part.Items) == 1 {
				if n := part.Items[0]; n.Kind == KDict || n.Kind == KList {
					return n, n.Kind == KDict, true
				}
			}
		}
	}
	return nil, false, false
}

func valueOf(n *Node) Value {
	switch {
	case n == nil || n.Kind == KNone:
		return None
	case n.Kind == KBool && n.True:
		return Yes
	case n.Kind == KBool || n.Kind == KNumber && n.Text == "0":
		return No
	}
	return Other
}

// Values tells the state of each lock.
func (p *Persistent) Values(locks []Lock) []Value {
	out := make([]Value, len(locks))
	for i, l := range locks {
		if l.Item == "" {
			out[i] = valueOf(p.root.State.Get(l.Field))
			continue
		}
		box, dict, set := p.box(l.Field)
		switch {
		case box == nil:
			out[i] = NoPlace
		case set && dict:
			if box.Get(l.Item) != nil {
				out[i] = Yes
			}
		case dict:
			out[i] = valueOf(box.Get(l.Item))
		default:
			for _, n := range box.Items {
				if n.Kind == KText && n.Text == l.Item {
					out[i] = Yes
				}
			}
		}
	}
	return out
}

// open returns the steps that open the closed locks among these.
func (p *Persistent) open(locks []Lock) (out []Edit) {
	for i, v := range p.Values(locks) {
		l := locks[i]
		switch {
		case !l.Closed(v):
		case l.Item != "":
			box, dict, _ := p.box(l.Field)
			out = append(out, p.pickle.AddItem(box, l.Item, Yes, dict)...)
		case l.Off:
			out = append(out, p.pickle.SetField(p.root, l.Field, No))
		default:
			out = append(out, p.pickle.SetField(p.root, l.Field, Yes))
		}
	}
	return out
}

// restore returns the steps that give the locks their old values, except
// those that are closed again or were given another value since.
func (p *Persistent) restore(locks []Lock, old []Value) (out []Edit) {
	for i, v := range p.Values(locks) {
		l := locks[i]
		opened := Yes
		if l.Off {
			opened = No
		}
		if v != opened || i >= len(old) || old[i] == v {
			continue
		}
		if l.Item == "" {
			out = append(out, p.pickle.SetField(p.root, l.Field, old[i]))
			continue
		}
		box, dict, _ := p.box(l.Field)
		switch {
		case !dict:
			out = append(out, p.pickle.RemoveItem(box, l.Item)...)
		case old[i] == No:
			out = append(out, p.pickle.AddItem(box, l.Item, No, true)...)
		default:
			out = append(out, p.pickle.RemoveKeys(box, []Key{{l.Item, false}})...)
		}
	}
	return out
}

// Missing returns the keys that are not in the file yet.
func (p *Persistent) Missing(keys []Key) []Key {
	have := [2]map[Key]bool{}
	numbers := map[string]bool{}
	for i, tuple := range []bool{false, true} {
		_, list := p.list(tuple)
		have[i] = list.Keys()
		if list != nil && !tuple {
			for _, e := range list.Pairs {
				if e.Key.Kind == KNumber {
					numbers[e.Key.Text] = true
				}
			}
		}
	}
	var out []Key
	for _, k := range keys {
		i := 0
		if k.Tuple {
			i = 1
		}
		if !have[i][k] && (k.Tuple || !numbers[strconv.FormatUint(seenNumber(k.Name), 10)]) {
			out = append(out, k)
		}
	}
	return out
}

// With returns the file with keys marked as seen and locks opened.
func (p *Persistent) With(keys []Key, locks []Lock) ([]byte, error) {
	edits := p.open(locks)
	for _, tuple := range []bool{false, true} {
		var some []Key
		for _, k := range p.Missing(keys) {
			if k.Tuple == tuple {
				some = append(some, k)
			}
		}
		if len(some) == 0 {
			continue
		}
		if name, list := p.list(tuple); list == nil {
			edits = append(edits, p.pickle.AddField(p.root, name, some)...)
		} else {
			edits = append(edits, p.pickle.AddKeys(list, some)...)
		}
	}
	return p.write(edits)
}

// Without returns the file with keys no longer marked as seen, and with the
// old values of the locks.
func (p *Persistent) Without(keys []Key, locks []Lock, old []Value) ([]byte, error) {
	edits := p.restore(locks, old)
	for _, tuple := range []bool{false, true} {
		if _, list := p.list(tuple); list != nil {
			edits = append(edits, p.pickle.RemoveKeys(list, keys)...)
		}
	}
	return p.write(edits)
}

func (p *Persistent) write(edits []Edit) ([]byte, error) {
	plain, err := p.pickle.Edit(edits)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	z, _ := zlib.NewWriterLevel(&b, 3)
	z.Write(plain)
	z.Close()
	if p.signed {
		if len(p.keys.signing) == 0 {
			return nil, errForeign
		}
		sum := sha1.Sum(plain)
		for _, k := range p.keys.signing {
			r, s, err := ecdsa.Sign(rand.Reader, k.private, sum[:])
			if err != nil {
				return nil, err
			}
			sig := make([]byte, 64)
			r.FillBytes(sig[:32])
			s.FillBytes(sig[32:])
			b.WriteString("signature " + k.public + " " + base64.StdEncoding.EncodeToString(sig) + "\n")
		}
	}
	// Read the result as the game would, before anything is saved.
	if _, err := ParsePersistent(b.Bytes(), p.keys); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
