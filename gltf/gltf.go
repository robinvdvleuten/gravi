// Package gltf writes a marble run as a 3D scene in glTF 2.0, for viewing in
// Blender, a browser or any other glTF viewer.
//
// The scene shows tiles and height stacks at their real heights, transparent
// levels, rails as straight bars and, when a simulation is given, the path of
// every marble as a line. Each element is a named node ("65 Splash z0"), so a
// viewer's outliner tells what is where. Tile shapes and orientations are not
// modeled: every tile is a hexagonal block.
package gltf

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"math"

	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/scene"
	"github.com/robinvdvleuten/gravi/sim"
)

const (
	matTile = iota
	matHeight
	matLevel
	matRail
	matGround
	matMarble // first marble color
)

var marbleColors = map[string][4]float64{
	"red": {0.85, 0.1, 0.1, 1}, "green": {0.1, 0.65, 0.2, 1}, "blue": {0.1, 0.3, 0.9, 1},
	"silver": {0.75, 0.75, 0.8, 1}, "gold": {0.9, 0.7, 0.1, 1},
}

type doc struct {
	Asset       map[string]string `json:"asset"`
	Scene       int               `json:"scene"`
	Scenes      []gltfScene       `json:"scenes"`
	Nodes       []node            `json:"nodes"`
	Meshes      []mesh            `json:"meshes"`
	Materials   []material        `json:"materials"`
	Accessors   []accessor        `json:"accessors"`
	BufferViews []bufferView      `json:"bufferViews"`
	Buffers     []buffer          `json:"buffers"`

	bin bytes.Buffer
}

type gltfScene struct {
	Name  string `json:"name"`
	Nodes []int  `json:"nodes"`
}

type node struct {
	Name        string      `json:"name"`
	Mesh        int         `json:"mesh"`
	Translation [3]float64  `json:"translation"`
	Rotation    *[4]float64 `json:"rotation,omitempty"`
	Scale       *[3]float64 `json:"scale,omitempty"`
}

type mesh struct {
	Name       string      `json:"name"`
	Primitives []primitive `json:"primitives"`
}

type primitive struct {
	Attributes map[string]int `json:"attributes"`
	Material   int            `json:"material"`
	Mode       int            `json:"mode"`
}

type material struct {
	Name        string `json:"name"`
	PBR         pbr    `json:"pbrMetallicRoughness"`
	AlphaMode   string `json:"alphaMode,omitempty"`
	DoubleSided bool   `json:"doubleSided"`
}

type pbr struct {
	BaseColorFactor [4]float64 `json:"baseColorFactor"`
	MetallicFactor  float64    `json:"metallicFactor"`
	RoughnessFactor float64    `json:"roughnessFactor"`
}

type accessor struct {
	BufferView    int        `json:"bufferView"`
	ComponentType int        `json:"componentType"`
	Count         int        `json:"count"`
	Type          string     `json:"type"`
	Min           [3]float64 `json:"min"`
	Max           [3]float64 `json:"max"`
}

type bufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	Target     int `json:"target"`
}

type buffer struct {
	ByteLength int    `json:"byteLength"`
	URI        string `json:"uri"`
}

// addPositions stores vertices as float32 VEC3 and returns their accessor.
func (d *doc) addPositions(v [][3]float64) int {
	acc := accessor{BufferView: len(d.BufferViews), ComponentType: 5126, Count: len(v), Type: "VEC3"}
	acc.Min = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	acc.Max = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	off := d.bin.Len()
	for _, p := range v {
		for i, c := range p {
			f := float32(c)
			binary.Write(&d.bin, binary.LittleEndian, f)
			acc.Min[i] = math.Min(acc.Min[i], float64(f))
			acc.Max[i] = math.Max(acc.Max[i], float64(f))
		}
	}
	d.BufferViews = append(d.BufferViews, bufferView{ByteOffset: off, ByteLength: d.bin.Len() - off, Target: 34962})
	d.Accessors = append(d.Accessors, acc)
	return len(d.Accessors) - 1
}

func (d *doc) addMesh(name string, positions, mat, mode int) int {
	d.Meshes = append(d.Meshes, mesh{Name: name, Primitives: []primitive{{Attributes: map[string]int{"POSITION": positions}, Material: mat, Mode: mode}}})
	return len(d.Meshes) - 1
}

func (d *doc) addNode(n node) {
	d.Scenes[0].Nodes = append(d.Scenes[0].Nodes, len(d.Nodes))
	d.Nodes = append(d.Nodes, n)
}

// hexPrism is a hexagonal block with circumradius 1 from y = 0 to y = 1,
// flat sides facing ±z like the board.
func hexPrism() [][3]float64 {
	var c [6][2]float64
	for k := range c {
		a := float64(k) * math.Pi / 3
		c[k] = [2]float64{math.Cos(a), math.Sin(a)}
	}
	var v [][3]float64
	for k := 0; k < 6; k++ {
		p, q := c[k], c[(k+1)%6]
		v = append(v,
			[3]float64{0, 1, 0}, [3]float64{q[0], 1, q[1]}, [3]float64{p[0], 1, p[1]}, // top
			[3]float64{0, 0, 0}, [3]float64{p[0], 0, p[1]}, [3]float64{q[0], 0, q[1]}, // bottom
			[3]float64{p[0], 0, p[1]}, [3]float64{p[0], 1, p[1]}, [3]float64{q[0], 1, q[1]}, // side
			[3]float64{p[0], 0, p[1]}, [3]float64{q[0], 1, q[1]}, [3]float64{q[0], 0, q[1]},
		)
	}
	return v
}

// box is a unit cube centered on the origin.
func box() [][3]float64 {
	var v [][3]float64
	for axis := 0; axis < 3; axis++ {
		for _, s := range []float64{-0.5, 0.5} {
			u, w := (axis+1)%3, (axis+2)%3
			corner := func(a, b float64) [3]float64 {
				var p [3]float64
				p[axis], p[u], p[w] = s, a, b
				return p
			}
			v = append(v, corner(-0.5, -0.5), corner(0.5, -0.5), corner(0.5, 0.5),
				corner(-0.5, -0.5), corner(0.5, 0.5), corner(-0.5, 0.5))
		}
	}
	return v
}

// Write writes the run as a glTF 2.0 document with the geometry embedded.
// With a simulation (already run) the marble paths are included.
func Write(w io.Writer, run *notation.Run, s *sim.Sim) error {
	d := &doc{Asset: map[string]string{"version": "2.0", "generator": "gravi (Go port)"},
		Scenes: []gltfScene{{Name: run.Name, Nodes: []int{}}}}
	mats := []struct {
		name  string
		color [4]float64
	}{
		{"tile", [4]float64{0.93, 0.93, 0.93, 1}},
		{"height tile", [4]float64{0.45, 0.47, 0.52, 1}},
		{"transparent level", [4]float64{0.55, 0.78, 1, 0.35}},
		{"rail", [4]float64{0.2, 0.45, 0.85, 1}},
		{"base plate", [4]float64{0.82, 0.86, 0.8, 1}},
	}
	for _, m := range mats {
		d.Materials = append(d.Materials, material{Name: m.name, PBR: pbr{m.color, 0, 0.7}, DoubleSided: true})
	}
	d.Materials[matLevel].AlphaMode = "BLEND"

	hex, cube := d.addPositions(hexPrism()), d.addPositions(box())
	meshTile := d.addMesh("tile", hex, matTile, 4)
	meshHeight := d.addMesh("height tile", hex, matHeight, 4)
	meshLevel := d.addMesh("transparent level", hex, matLevel, 4)
	meshRail := d.addMesh("rail", cube, matRail, 4)
	meshGround := d.addMesh("base plate", cube, matGround, 4)

	// bar places a box from a to b with the given thickness (vertical) and width.
	bar := func(nm string, m int, a, b [3]float64, thick, width float64) {
		dv := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		length := math.Sqrt(dv[0]*dv[0] + dv[1]*dv[1] + dv[2]*dv[2])
		if length == 0 {
			return
		}
		for i := range dv {
			dv[i] /= length
		}
		n := node{Name: nm, Mesh: m, Translation: [3]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2},
			Scale: &[3]float64{length, thick, width}}
		if dv != [3]float64{1, 0, 0} {
			n.Rotation = rotateX(dv)
		}
		d.addNode(n)
	}

	blockMesh := map[scene.Kind]int{scene.Tile: meshTile, scene.Height: meshHeight, scene.Level: meshLevel}
	marble, pathMesh := -1, 0
	for _, sh := range scene.Build(run, s) {
		switch sh.Kind {
		case scene.Tile, scene.Height, scene.Level:
			cx, cz := scene.Center(sh.X, sh.Y)
			d.addNode(node{Name: sh.Name, Mesh: blockMesh[sh.Kind], Translation: [3]float64{cx, sh.Bottom * scene.Unit, cz},
				Scale: &[3]float64{sh.Radius, (sh.Top - sh.Bottom) * scene.Unit, sh.Radius}})
		case scene.Ground:
			bar(sh.Name, meshGround, sh.A, sh.B, sh.Thick, sh.Width)
		case scene.Rail:
			bar(sh.Name, meshRail, sh.A, sh.B, sh.Thick, sh.Width)
		case scene.Path:
			if sh.ID != marble {
				marble = sh.ID
				rgba, ok := marbleColors[sh.Color]
				if !ok {
					rgba = marbleColors["silver"]
				}
				d.Materials = append(d.Materials, material{Name: sh.Color + " marble", PBR: pbr{rgba, 0, 0.5}, DoubleSided: true})
				// a line would be thinner, but many renderers (Blender) do not draw lines
				pathMesh = d.addMesh(sh.Color+" marble path", cube, len(d.Materials)-1, 4)
			}
			bar(sh.Name, pathMesh, sh.A, sh.B, sh.Thick, sh.Width)
		}
	}

	d.Buffers = []buffer{{ByteLength: d.bin.Len(),
		URI: "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(d.bin.Bytes())}}
	enc := json.NewEncoder(w)
	enc.SetIndent("", " ")
	return enc.Encode(d)
}

// rotateX returns the quaternion (x, y, z, w) that turns the x axis to unit vector v.
func rotateX(v [3]float64) *[4]float64 {
	w := 1 + v[0]
	if w < 1e-9 {
		return &[4]float64{0, 1, 0, 0}
	}
	q := [4]float64{0, -v[2], v[1], w}
	n := math.Sqrt(q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	for i := range q {
		q[i] /= n
	}
	return &q
}
