package main

import (
	"bytes"
	"compress/zlib"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const realSave = "testdata/saves/harbour-test-1700000000/persistent"
const realTokens = "testdata/saves/tokens"

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func openReal(t *testing.T) *Persistent {
	t.Helper()
	keys, err := ReadKeys(realTokens)
	if err != nil {
		t.Fatal(err)
	}
	p, err := ParsePersistent(readFile(t, realSave), keys)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadsARealSaveFile(t *testing.T) {
	p := openReal(t)
	if !p.Has(Key{"cg sunrise", true}) || p.Has(Key{"cg boat", true}) {
		t.Error("the pictures the player has seen are wrong")
	}
	if !p.Has(Key{"_start", false}) || p.Has(Key{"beach", false}) {
		t.Error("the scenes the player has seen are wrong")
	}
}

func TestSignsAgainWithTheKeysOfThisPC(t *testing.T) {
	p := openReal(t)
	out, err := p.With([]Key{{"cg boat", true}, {"beach", false}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	keys, _ := ReadKeys(realTokens)
	q, err := ParsePersistent(out, keys)
	if err != nil {
		t.Fatal(err)
	}
	if !q.signed || !q.Has(Key{"cg boat", true}) || !q.Has(Key{"beach", false}) || !q.Has(Key{"cg sunrise", true}) {
		t.Error("the new file is wrong")
	}
	back, err := q.Without([]Key{{"cg boat", true}, {"beach", false}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParsePersistent(back, keys)
	if err != nil {
		t.Fatal(err)
	}
	if r.Has(Key{"cg boat", true}) || r.Has(Key{"beach", false}) || !r.Has(Key{"cg sunrise", true}) {
		t.Error("taking them out again went wrong")
	}
}

func newKeyFile(t *testing.T) *Keys {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	private, _ := x509.MarshalECPrivateKey(k)
	public, _ := x509.MarshalPKIXPublicKey(&k.PublicKey)
	dir := t.TempDir()
	b64 := base64.StdEncoding.EncodeToString
	os.WriteFile(filepath.Join(dir, "security_keys.txt"), []byte("signing-key "+b64(private)+" "+b64(public)+"\n"), 0o600)
	keys, err := ReadKeys(dir)
	if err != nil || len(keys.signing) != 1 {
		t.Fatal("no key", err)
	}
	return keys
}

func TestRefusesFilesThisPCDidNotSign(t *testing.T) {
	data := readFile(t, realSave)
	if _, err := ParsePersistent(data, newKeyFile(t)); err == nil || !strings.Contains(err.Error(), "another computer") {
		t.Errorf("signed elsewhere: %v", err)
	}
	keys, _ := ReadKeys(realTokens)
	// The same signature on other data.
	z, _ := zlib.NewReader(bytes.NewReader(data))
	var plain bytes.Buffer
	plain.ReadFrom(z)
	changed := bytes.Replace(plain.Bytes(), []byte("sunrise"), []byte("sunrisf"), 1)
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	w.Write(changed)
	w.Close()
	b.Write(data[bytes.Index(data, []byte("signature ")):])
	if _, err := ParsePersistent(b.Bytes(), keys); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Errorf("changed after signing: %v", err)
	}
}

func TestLeavesUnsignedFilesUnsigned(t *testing.T) {
	data := readFile(t, realSave)
	data = data[:bytes.Index(data, []byte("signature "))]
	p, err := ParsePersistent(data, newKeyFile(t))
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.With([]Key{{"beach", false}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("signature ")) {
		t.Error("a signature was added to a file that had none")
	}
}

func TestRefusesOtherFiles(t *testing.T) {
	keys, _ := ReadKeys(t.TempDir())
	var other bytes.Buffer
	w := zlib.NewWriter(&other)
	w.Write([]byte("\x80\x02]q\x00."))
	w.Close()
	for name, data := range map[string][]byte{"empty": nil, "text": []byte("hello"), "a list": other.Bytes(),
		"newer signature": append(readFile(t, realSave), "mldsa-signature AA AA\n"...)} {
		if _, err := ParsePersistent(data, keys); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// A new game may have saved nothing about pictures yet.
func TestAddsAMissingList(t *testing.T) {
	var b bytes.Buffer
	w := zlib.NewWriter(&b)
	w.Write([]byte("\x80\x02crenpy.persistent\nPersistent\nq\x00)\x81q\x01}q\x02X\x05\x00\x00\x00coinsq\x03K\x07sb."))
	w.Close()
	p, err := ParsePersistent(b.Bytes(), &Keys{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := p.With([]Key{{"cg boat", true}, {"beach", false}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	q, err := ParsePersistent(out, &Keys{})
	if err != nil {
		t.Fatal(err)
	}
	if !q.Has(Key{"cg boat", true}) || !q.Has(Key{"beach", false}) || q.root.State.Get("coins").Text != "7" {
		t.Error("the new file is wrong")
	}
}
