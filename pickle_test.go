package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// py is a pickle written by hand: Persistent-like state with one seen dict.
const smallPickle = "\x80\x02}q\x00(X\x01\x00\x00\x00aq\x01}q\x02(X\x01\x00\x00\x00xq\x03\x88X\x01\x00\x00\x00yq\x04\x88uX\x01\x00\x00\x00bq\x05h\x04u."

func parse(t *testing.T, data string) *Pickle {
	t.Helper()
	p, err := ParsePickle([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadsDictsAndSharedStrings(t *testing.T) {
	p := parse(t, smallPickle)
	if got := p.Root.Get("b").Text; got != "y" {
		t.Errorf("b is %q, want the shared text y", got)
	}
	if n := len(p.Root.Get("a").Pairs); n != 2 {
		t.Errorf("a has %d entries, want 2", n)
	}
}

func TestNeverRunsCode(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "ran")
	// os.system("touch ...") as a pickle.
	arg := "touch " + mark
	bad := "\x80\x02cposix\nsystem\nX" + string([]byte{byte(len(arg)), 0, 0, 0}) + arg + "\x85R."
	p := parse(t, bad)
	if p.Root.Class != "posix.system" {
		t.Errorf("class is %q", p.Root.Class)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("reading the file ran a command")
	}
}

func TestRefusesBrokenPickles(t *testing.T) {
	for name, data := range map[string]string{
		"cut short":        smallPickle[:30],
		"empty":            "",
		"unknown step":     "\x80\x02\xff.",
		"nothing to take":  "\x80\x02a.",
		"no mark":          "\x80\x02}K\x01u.",
		"missing memo":     "\x80\x02h\x09.",
		"huge text length": "\x80\x02X\xff\xff\xff\x7fab.",
		"odd dict items":   "\x80\x02}(K\x01u.",
	} {
		if _, err := ParsePickle([]byte(data)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestAddsKeysWithoutTouchingTheRest(t *testing.T) {
	p := parse(t, smallPickle)
	out, err := p.Edit(p.AddKeys(p.Root.Get("a"), []Key{{"z", false}, {"cg sun", true}, {"a b c d", true}, {"one", true}}))
	if err != nil {
		t.Fatal(err)
	}
	a := parse(t, string(out)).Root.Get("a")
	for _, k := range []Key{{"x", false}, {"y", false}, {"z", false}, {"cg sun", true}, {"a b c d", true}, {"one", true}} {
		if !a.Keys()[k] {
			t.Errorf("%v is missing", k)
		}
	}
	if parse(t, string(out)).Root.Get("b").Text != "y" {
		t.Error("b changed")
	}
}

func TestRemovingKeysKeepsSharedValues(t *testing.T) {
	p := parse(t, smallPickle)
	// y is stored inside the entry that goes away and used again by b.
	out, err := p.Edit(p.RemoveKeys(p.Root.Get("a"), []Key{{"y", false}}))
	if err != nil {
		t.Fatal(err)
	}
	q := parse(t, string(out))
	if q.Root.Get("a").Keys()[Key{"y", false}] || !q.Root.Get("a").Keys()[Key{"x", false}] {
		t.Error("wrong entry removed")
	}
	if q.Root.Get("b").Text != "y" {
		t.Errorf("b is %q, want y", q.Root.Get("b").Text)
	}
}

// pyRun runs a Python check of a pickle, the way the game would read it.
func pyRun(t *testing.T, script string, data []byte) string {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("needs Python")
	}
	cmd := exec.Command(py, "-I", "-c", script)
	cmd.Stdin = strings.NewReader(string(data))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestPythonReadsEditedPickles(t *testing.T) {
	make := `import pickle,sys,io
d={"seen":{("a","b"):True},"one":{"k":True},"big":{str(i):True for i in range(2500)},"n":[1,2.5,None,-3,2**80,b"x",{4},frozenset([5]),"é"]}
d["again"]=d["one"]
sys.stdout.buffer.write(pickle.dumps(d,int(sys.stdin.read())))`
	for _, proto := range []string{"2", "3", "4", "5"} {
		data := []byte(pyRaw(t, make, proto))
		p, err := ParsePickle(data)
		if err != nil {
			t.Fatalf("protocol %s: %v", proto, err)
		}
		edits := p.AddKeys(p.Root.Get("seen"), []Key{{"c d", true}, {"e", true}})
		edits = append(edits, p.RemoveKeys(p.Root.Get("one"), []Key{{"k", false}})...)
		edits = append(edits, p.RemoveKeys(p.Root.Get("big"), []Key{{"0", false}, {"999", false}, {"1000", false}, {"2499", false}})...)
		out, err := p.Edit(edits)
		if err != nil {
			t.Fatalf("protocol %s: %v", proto, err)
		}
		got := pyRun(t, `import pickle,sys
b=sys.stdin.buffer.read()
d=pickle.loads(b)
assert pickle._loads(b)==d
print(sorted(d["seen"]),d["one"],d["again"] is d["one"],len(d["big"]),"999" in d["big"],d["n"][4]==2**80,d["n"][8]=="é")`, out)
		if want := "[('a', 'b'), ('c', 'd'), ('e',)] {} True 2496 False True True"; got != want {
			t.Errorf("protocol %s: got %s", proto, got)
		}
	}
}

func pyRaw(t *testing.T, script, in string) string {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("needs Python")
	}
	cmd := exec.Command(py, "-I", "-c", script)
	cmd.Stdin = strings.NewReader(in)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestReadsLongNumbers(t *testing.T) {
	for in, want := range map[string]string{"\x01\x05": "5", "\x02\xff\x00": "255", "\x01\xff": "large", "\x00": "0", "\x09\xff\xff\xff\xff\xff\xff\xff\xff\x00": "18446744073709551615", "\x09\x01\x01\x01\x01\x01\x01\x01\x01\x01": "large"} {
		p, err := ParsePickle([]byte("\x80\x02\x8a" + in + "."))
		if err != nil || p.Root.Text != want {
			t.Errorf("%q: %v %+v, want %s", in, err, p, want)
		}
	}
}

// Damaged files must give an error and nothing else.
func FuzzReaders(f *testing.F) {
	for _, name := range []string{"testdata/own-8.3.4/persistent", "testdata/own-8.1.3/persistent"} {
		b, _ := os.ReadFile(name)
		if plain, _, err := unpack(b, maxPersistent); err == nil {
			f.Add(plain)
		}
	}
	for _, name := range []string{"testgame-own/game/script.rpy", "testgame/game/gallery.rpy"} {
		b, _ := os.ReadFile(name)
		f.Add(b)
	}
	locks := []Lock{{Field: "saw_station"}, {Field: "album", Item: "tunnel"}, {Field: "postcards", Item: "north"}, {Field: "stamps", Item: "river"}}
	f.Fuzz(func(t *testing.T, data []byte) {
		if p, err := ParsePersistent(zipped(data), &Keys{}); err == nil {
			next, err := p.With([]Key{beach, boat}, locks)
			if err != nil {
				return
			}
			q, err := ParsePersistent(next, &Keys{})
			if err != nil || !q.Has(beach) || !q.Has(boat) {
				t.Fatalf("not unlocked: %v", err)
			}
			q.Without([]Key{beach, boat}, locks, p.Values(locks))
		}
		g := &Game{images: map[string]bool{}, labels: map[string]bool{}}
		g.found.images, g.found.maybe, g.found.labels = map[string]bool{}, map[string]bool{}, map[string]bool{}
		g.readCompiled(zipped(data))
		g.readSource(string(data))
		g.finish()
	})
}
