package main

import (
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
)

// A packed file: pieces of an archive, each with bytes that go in front.
type packed struct {
	archive string
	parts   []part
}

type part struct {
	start    string
	off, len int64
}

var errArchive = errors.New("is packed in a way that only its game can read")

const maxFile = 256 << 20

// readArchive lists the files in one of Ren'Py's own archive formats. Any
// other format is left alone.
func readArchive(path string) (map[string]packed, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 40)
	n, _ := io.ReadFull(f, head)
	h := string(head[:n])
	var at, key int64
	switch {
	case strings.HasPrefix(h, "RPA-3.0 ") && n == 40:
		at, err = strconv.ParseInt(h[8:24], 16, 64)
		if err == nil {
			key, err = strconv.ParseInt(strings.TrimSpace(h[25:33]), 16, 64)
		}
	case strings.HasPrefix(h, "RPA-2.0 ") && n >= 24:
		at, err = strconv.ParseInt(strings.TrimSpace(h[8:24]), 16, 64)
	case strings.HasPrefix(h, "\x78\x9c") && strings.HasSuffix(strings.ToLower(path), ".rpi"):
		path = path[:len(path)-1] + "a"
	default:
		return nil, errArchive
	}
	if err != nil {
		return nil, errArchive
	}
	if _, err := f.Seek(at, io.SeekStart); err != nil {
		return nil, errArchive
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		return nil, err
	}
	plain, _, err := unpack(raw, maxFile)
	if err != nil {
		return nil, errArchive
	}
	index, err := ParsePickle(plain)
	if err != nil || index.Root.Kind != KDict {
		return nil, errArchive
	}
	out := map[string]packed{}
	for _, e := range index.Root.Pairs {
		p := packed{archive: path}
		for _, piece := range e.Val.Items {
			if piece.Kind != KTuple || len(piece.Items) < 2 {
				return nil, errArchive
			}
			off, err1 := strconv.ParseInt(piece.Items[0].Text, 10, 64)
			size, err2 := strconv.ParseInt(piece.Items[1].Text, 10, 64)
			if err1 != nil || err2 != nil {
				return nil, errArchive
			}
			q := part{off: off ^ key, len: size ^ key}
			if len(piece.Items) > 2 {
				q.start = piece.Items[2].Text
			}
			p.parts = append(p.parts, q)
		}
		if e.Key.Kind != KText && e.Key.Kind != KBytes {
			return nil, errArchive
		}
		out[strings.ReplaceAll(e.Key.Text, `\`, "/")] = p
	}
	return out, nil
}

func (p packed) read() ([]byte, error) {
	f, err := os.Open(p.archive)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []byte
	for _, q := range p.parts {
		rest := q.len - int64(len(q.start))
		if q.off < 0 || rest < 0 || int64(len(out))+rest > maxFile {
			return nil, errArchive
		}
		out = append(out, q.start...)
		b, err := io.ReadAll(io.NewSectionReader(f, q.off, rest))
		if err != nil {
			return nil, err
		}
		if int64(len(b)) != rest {
			return nil, errArchive
		}
		out = append(out, b...)
	}
	return out, nil
}
