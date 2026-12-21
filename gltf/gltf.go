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
	"fmt"
	"io"
	"math"
	"sort"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/check"
	"github.com/robinvdvleuten/gravi/hexgrid"
	"github.com/robinvdvleuten/gravi/internal/perl"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/sim"
)

// Dimensions in meters.
var (
	Unit = 0.005 // height unit: a small height tile (5 mm)
	// shortcut: hex size derived from a base plate of about 26 cm for 6 columns,
	// not measured; replace once a tile is measured.
	Flat = 0.047 // distance between the flat sides of a tile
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
	Scenes      []scene           `json:"scenes"`
	Nodes       []node            `json:"nodes"`
	Meshes      []mesh            `json:"meshes"`
	Materials   []material        `json:"materials"`
	Accessors   []accessor        `json:"accessors"`
	BufferViews []bufferView      `json:"bufferViews"`
	Buffers     []buffer          `json:"buffers"`

	bin bytes.Buffer
}

type scene struct {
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

// center returns the board position (x, y) in scene coordinates (x, z).
func center(x, y int) (float64, float64) {
	side := Flat / math.Sqrt(3)
	cz := Flat * float64(y)
	if perl.Mod(x, 2) == 0 {
		cz += Flat / 2 // even columns sit half a tile lower, like gravi's pictures
	}
	return 1.5 * side * float64(x), cz
}

func name(sym string) string {
	if n, ok := catalog.Name(sym); ok {
		return n
	}
	return sym
}

// Write writes the run as a glTF 2.0 document with the geometry embedded.
// With a simulation (already run) the marble paths are included.
func Write(w io.Writer, run *notation.Run, s *sim.Sim) error {
	d := &doc{Asset: map[string]string{"version": "2.0", "generator": "gravi (Go port)"},
		Scenes: []scene{{Name: run.Name, Nodes: []int{}}}}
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

	side := Flat / math.Sqrt(3)
	prism := func(nm string, m, x, y int, bottom, top, size float64) {
		cx, cz := center(x, y)
		d.addNode(node{Name: nm, Mesh: m, Translation: [3]float64{cx, bottom * Unit, cz},
			Scale: &[3]float64{side * size, (top - bottom) * Unit, side * size}})
	}

	// ground: one slab under all base plates
	x0, z0 := center(1, 1)
	x1, z1 := center(run.SizeX, run.SizeY)
	d.addNode(node{Name: "base plates", Mesh: meshGround,
		Translation: [3]float64{(x0 + x1) / 2, -Unit / 2, (z0 + z1 + Flat/2) / 2},
		Scale:       &[3]float64{x1 - x0 + 2*side, Unit, z1 - z0 + 1.5*Flat}})

	// bar is a box from a to b with the given thickness (vertical) and width.
	bar := func(nm string, m int, a, b [3]float64, thick, width float64) {
		dv := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
		length := math.Sqrt(dv[0]*dv[0] + dv[1]*dv[1] + dv[2]*dv[2])
		if length == 0 {
			return
		}
		for i := range dv {
			dv[i] /= length
		}
		d.addNode(node{Name: nm, Mesh: m, Translation: [3]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2},
			Rotation: rotateX(dv), Scale: &[3]float64{length, thick, width}})
	}

	byID := map[int]notation.Tile{}
	for _, t := range run.Tiles {
		byID[t.ID] = t
		pos := hexgrid.Num2Pos(t.X, t.Y, false, false)
		z := float64(t.Z)
		switch {
		case t.Elem == "^" || t.Elem == "=":
			radius := 2
			if t.Elem == "=" {
				radius = 1
			}
			var cells [][2]int
			for p := range hexgrid.Footprint(t.X, t.Y, radius) {
				cells = append(cells, p)
			}
			// map order is random; sort so the same run always gives the same file
			sort.Slice(cells, func(i, j int) bool {
				return cells[i][0] < cells[j][0] || cells[i][0] == cells[j][0] && cells[i][1] < cells[j][1]
			})
			for _, p := range cells {
				prism(fmt.Sprintf("level %d at %s", t.Level, hexgrid.Num2Pos(p[0], p[1], false, false)),
					meshLevel, p[0], p[1], z-1, z, 1)
			}
		case notation.IsHeight(t.Elem):
			prism(fmt.Sprintf("%s %s z%d", pos, name(t.Elem), t.Z), meshHeight, t.X, t.Y, z-notation.HeightOf(t.Elem), z, 0.95)
		default:
			prism(fmt.Sprintf("%s %s z%d", pos, name(t.Elem), t.Z), meshTile, t.X, t.Y, z, z+check.TileHeight, 0.9)
		}
	}

	// shortcut: every rail is a straight bar between the tile centers, curved
	// rails and walls included.
	for _, r := range run.Rails {
		if !r.To.Def {
			continue
		}
		t1, ok1 := byID[r.From]
		t2, ok2 := byID[perl.Int(r.To.S)]
		if !ok1 || !ok2 {
			continue
		}
		h1, h2 := notation.RailEnds(t1, t2, r)
		ax, az := center(t1.X, t1.Y)
		bx, bz := center(t2.X, t2.Y)
		// lowered by half its thickness: the top of the bar is the track
		bar(fmt.Sprintf("%s from %s to %s", name(r.Elem), hexgrid.Num2Pos(t1.X, t1.Y, false, false), hexgrid.Num2Pos(t2.X, t2.Y, false, false)),
			meshRail, [3]float64{ax, (h1 + check.TileHeight - 0.5) * Unit, az}, [3]float64{bx, (h2 + check.TileHeight - 0.5) * Unit, bz},
			Unit, 0.15*Flat)
	}

	if s != nil {
		for id, path := range s.Paths {
			if len(path) < 2 {
				continue
			}
			color := "silver"
			for _, m := range s.Initial {
				if m.ID == id {
					color = catalog.Colors[m.Color]
				}
			}
			rgba, ok := marbleColors[color]
			if !ok {
				rgba = marbleColors["silver"]
			}
			d.Materials = append(d.Materials, material{Name: color + " marble", PBR: pbr{rgba, 0, 0.5}, DoubleSided: true})
			m := d.addMesh(color+" marble path", cube, len(d.Materials)-1, 4)
			// a line would be thinner, but many renderers (Blender) do not draw lines
			for i := 1; i < len(path); i++ {
				p, q := path[i-1], path[i]
				ax, az := center(p.X, p.Y)
				bx, bz := center(q.X, q.Y)
				lift := check.TileHeight + check.MarbleHeight/2
				bar(fmt.Sprintf("marble %d (%s) step %d", id, color, i), m,
					[3]float64{ax, (p.Z + lift) * Unit, az}, [3]float64{bx, (q.Z + lift) * Unit, bz}, Unit/2, Unit/2)
			}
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
