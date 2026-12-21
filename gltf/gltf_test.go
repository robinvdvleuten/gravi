package gltf_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robinvdvleuten/gravi/gltf"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/sim"
)

type scene struct {
	Nodes []struct {
		Name string
		Mesh int
	}
	Meshes []struct {
		Primitives []struct {
			Attributes map[string]int
			Material   int
			Mode       int
		}
	}
	Materials []json.RawMessage
	Accessors []struct {
		BufferView, Count int
	}
	BufferViews []struct {
		ByteOffset, ByteLength int
	}
	Buffers []struct {
		ByteLength int
		URI        string
	}
}

// TestWrite checks that every run gives a consistent glTF document with one
// node per tile or height stack.
func TestWrite(t *testing.T) {
	files, _ := filepath.Glob("../testdata/runs/*")
	for _, f := range files {
		res, err := notation.ParseFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if res.Run == nil || res.Died != "" {
			continue
		}
		s := sim.New(res.Run)
		s.Run()
		var buf bytes.Buffer
		if err := gltf.Write(&buf, res.Run, s); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		var again bytes.Buffer
		gltf.Write(&again, res.Run, s)
		if !bytes.Equal(buf.Bytes(), again.Bytes()) {
			t.Fatalf("%s: two exports of the same run differ", f)
		}
		var d scene
		if err := json.Unmarshal(buf.Bytes(), &d); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(d.Buffers[0].URI, "data:application/octet-stream;base64,"))
		if err != nil || len(data) != d.Buffers[0].ByteLength {
			t.Fatalf("%s: buffer of %d bytes, byteLength %d (%v)", f, len(data), d.Buffers[0].ByteLength, err)
		}
		for i, a := range d.Accessors {
			v := d.BufferViews[a.BufferView]
			if v.ByteLength != 12*a.Count || v.ByteOffset+v.ByteLength > len(data) {
				t.Fatalf("%s: accessor %d (%d vertices) does not fit its view %+v", f, i, a.Count, v)
			}
		}
		for _, m := range d.Meshes {
			for _, p := range m.Primitives {
				a := d.Accessors[p.Attributes["POSITION"]]
				if p.Material >= len(d.Materials) || p.Mode == 4 && a.Count%3 != 0 {
					t.Fatalf("%s: bad primitive %+v", f, p)
				}
			}
		}
		blocks := 0
		for _, n := range d.Nodes {
			if n.Mesh >= len(d.Meshes) {
				t.Fatalf("%s: node %q has no mesh", f, n.Name)
			}
			if n.Mesh == 0 || n.Mesh == 1 { // tile, height tile
				blocks++
			}
		}
		want := 0
		for _, tl := range res.Run.Tiles {
			if tl.Elem != "^" && tl.Elem != "=" {
				want++
			}
		}
		if blocks != want {
			t.Errorf("%s: %d tile and height nodes, want %d", f, blocks, want)
		}
	}
}
