// Package booklet writes the building instructions of a run as one HTML page:
// a parts list, then numbered steps of a few parts each. Every step has a 3D
// picture (iso) and gravi's top view (draw); both show the parts placed
// earlier faded and the new parts in full color.
//
// The text and the top views come from the instructions and draw packages, so
// the order and wording are gravi's.
package booklet

import (
	"fmt"
	"html/template"
	"io"
	"regexp"
	"strings"

	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/draw"
	"github.com/robinvdvleuten/gravi/instructions"
	"github.com/robinvdvleuten/gravi/internal/perl"
	"github.com/robinvdvleuten/gravi/inventory"
	"github.com/robinvdvleuten/gravi/iso"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/scene"
	"github.com/robinvdvleuten/gravi/sim"
)

// maxPerStep is the number of positions or rails a step holds at most.
const maxPerStep = 4

// Options control the output.
type Options struct {
	Relative bool // coordinates relative to base plates
}

// piece is a tile (by ID) or a rail (by index in run.Rails).
type piece struct {
	rail bool
	id   int
}

// step is one numbered step of the booklet.
type step struct {
	kind   string
	lines  []string
	parts  inventory.Counts
	draws  []func(*draw.Canvas)
	pieces map[piece]bool
}

// unit is a text line of the instructions with the drawing calls of its parts.
type unit struct {
	kind   string // "level", "tile" or "rail"
	level  int
	lines  []string
	parts  inventory.Counts
	draws  []func(*draw.Canvas)
	pieces map[piece]bool
}

// recorder receives the text (as io.Writer) and the drawing calls (as
// instructions.Drawer) of instructions.Write and pairs them into units.
type recorder struct {
	run    *notation.Run
	board  func(*draw.Canvas)
	header []string
	tail   []string
	units  []*unit
	cur    *unit
	level  int
	done   bool
	seen   map[[3]int]bool
	rails  map[int]bool // rails already placed
}

func (r *recorder) Write(p []byte) (int, error) {
	for _, l := range strings.Split(string(p), "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		switch {
		case r.done:
			r.tail = append(r.tail, l)
		case r.cur != nil:
			r.cur.lines = append(r.cur.lines, l)
			r.units = append(r.units, r.cur)
			r.cur = nil
		case len(r.units) > 0:
			// a line without parts of its own, such as "On Finish Line"
			last := r.units[len(r.units)-1]
			last.lines = append(last.lines, l)
		default:
			r.header = append(r.header, l)
		}
	}
	return len(p), nil
}

func (r *recorder) add(kind string, f func(*draw.Canvas)) *unit {
	if r.cur == nil {
		r.cur = &unit{kind: kind, level: r.level, parts: inventory.Counts{}, pieces: map[piece]bool{}}
	}
	r.cur.draws = append(r.cur.draws, f)
	return r.cur
}

func (r *recorder) Board(by, bx int, excl []notation.Exclude, name string) {
	r.board = func(c *draw.Canvas) { c.Board(by, bx, false, draw.BoardExcl(excl), name) }
}

func (r *recorder) Tile(sym string, x, y, z int, orient, detail catalog.Val) {
	f := func(c *draw.Canvas) { c.Tile(sym, x, y, z, orient, detail) }
	switch {
	case strings.ContainsAny(sym, "=^"):
		u := r.add("level", f)
		u.parts[sym]++
		for _, t := range r.run.Tiles {
			if t.Elem == sym && t.X == x && t.Y == y && t.Z == z {
				r.level, u.level = t.Level, t.Level
				u.pieces[piece{false, t.ID}] = true
			}
		}
	default:
		u := r.add("tile", f)
		if sym == "e" || sym == "E" {
			// a double balcony (E) is notated at both ends and drawn at one
			u.parts[sym]++
		}
		key := [3]int{x, y, r.level}
		if sym == "e" || r.seen[key] {
			return
		}
		r.seen[key] = true
		sub := &notation.Run{}
		for _, t := range r.run.Tiles {
			if t.X != x || t.Y != y || t.Level != r.level || strings.ContainsAny(t.Elem, "=^") {
				continue
			}
			u.pieces[piece{false, t.ID}] = true
			if t.Elem != "E" {
				sub.Tiles = append(sub.Tiles, t)
			}
		}
		for k, v := range inventory.Needed(sub) {
			u.parts[k] += v
		}
	}
}

func (r *recorder) Rail(sym string, x1, y1, x2, y2, dir int, detail catalog.Val) {
	u := r.add("rail", func(c *draw.Canvas) { c.Rail(sym, x1, y1, x2, y2, dir, detail) })
	u.parts[sym]++
	// the rail ends at (x1, y1)
	for i, rl := range r.run.Rails {
		if r.rails[i] || rl.Elem != sym || rl.Dir != dir || !rl.To.Def {
			continue
		}
		for _, t := range r.run.Tiles {
			if t.ID == perl.Int(rl.To.S) && t.X == x1 && t.Y == y1 {
				r.rails[i] = true
				u.pieces[piece{true, i}] = true
				return
			}
		}
	}
}

func (r *recorder) LevelDone(level int) {
	if r.cur != nil { // drawing calls without a text line of their own
		r.units = append(r.units, r.cur)
		r.cur = nil
	}
	if level < 0 {
		r.done = true
	}
}

// record runs instructions.Write into a recorder.
func record(run *notation.Run, opts Options) (*recorder, error) {
	r := &recorder{run: run, seen: map[[3]int]bool{}, rails: map[int]bool{}}
	err := instructions.Write(r, run, instructions.Options{Relative: opts.Relative, Draw: r})
	return r, err
}

// steps groups the units into steps: a transparent level is a step of its
// own; otherwise a step holds up to maxPerStep tiles or rails of one level.
func steps(units []*unit) []*step {
	var out []*step
	var prev *unit
	n := 0
	for _, u := range units {
		if prev == nil || u.kind == "level" || prev.kind == "level" || u.kind != prev.kind ||
			u.level != prev.level || n == maxPerStep {
			out = append(out, &step{kind: u.kind, parts: inventory.Counts{}, pieces: map[piece]bool{}})
			n = 0
		}
		s := out[len(out)-1]
		s.lines = append(s.lines, u.lines...)
		s.draws = append(s.draws, u.draws...)
		for k, v := range u.parts {
			s.parts[k] += v
		}
		for k := range u.pieces {
			s.pieces[k] = true
		}
		n++
		prev = u
	}
	return out
}

// view draws the scene in 3D: the pieces of now in full, those of before
// faded, and the marble paths when paths is set.
func view(run *notation.Run, shapes []scene.Shape, before, now map[piece]bool, paths bool) template.HTML {
	fresh := iso.New // a step shows icons of its towers; the whole run does not
	if before == nil {
		fresh = iso.Shown
	}
	return inline(iso.Render(run, shapes, func(s scene.Shape) iso.Style {
		p := piece{s.Kind == scene.Rail, s.ID}
		switch {
		case s.Kind == scene.Path: // its ID is a marble, not a piece
			if paths {
				return iso.Shown
			}
			return iso.Hidden
		case s.Kind == scene.Ground:
			return iso.Shown
		case now[p]:
			return fresh
		case before[p]:
			return iso.Faded
		}
		return iso.Hidden
	}))
}

// picture draws the board, the earlier steps faded and the step itself.
func (r *recorder) picture(opts Options, earlier []*step, s *step) template.HTML {
	c := draw.CanvasFor(r.run, opts.Relative)
	if r.board != nil {
		r.board(c)
	}
	root := c.Doc.Root
	from := len(root.Children)
	for _, e := range earlier {
		for _, f := range e.draws {
			f(c)
		}
	}
	faded := &draw.Element{Name: "g", Attrs: draw.Attrs{"opacity": "0.3"}}
	faded.Children = append(faded.Children, root.Children[from:]...)
	root.Children = append(root.Children[:from], faded)
	for _, f := range s.draws {
		f(c)
	}
	return inline(c.Doc.XML())
}

var (
	reWidth  = regexp.MustCompile(`\swidth="([\d.]+)"`)
	reHeight = regexp.MustCompile(`\sheight="([\d.]+)"`)
	reDigits = regexp.MustCompile(`^[2-9]$`)
)

// inline prepares an SVG document for an HTML page: no XML prolog, and a
// viewBox so that CSS can scale it.
func inline(svg string) template.HTML {
	if i := strings.Index(svg, "<svg"); i >= 0 {
		svg = svg[i:]
	}
	tag := svg[:strings.Index(svg, ">")]
	w, h := reWidth.FindStringSubmatch(tag), reHeight.FindStringSubmatch(tag)
	if w != nil && h != nil {
		svg = strings.Replace(svg, "<svg", fmt.Sprintf(`<svg viewBox="0 0 %s %s"`, w[1], h[1]), 1)
	}
	return template.HTML(svg) // the SVG is generated by draw, not user HTML
}

type part struct {
	Count int
	Name  string
	Icon  template.HTML
}

// block draws a small hexagonal block with the given side height and colors.
func block(side int, top, wall string) template.HTML {
	return template.HTML(fmt.Sprintf(`<svg viewBox="0 0 32 24" aria-hidden="true">`+
		`<polygon points="3,8 3,%d 9,%d 23,%d 29,%d 29,8" fill="%s" stroke="#333" stroke-width=".8"/>`+
		`<polygon points="3,8 9,3 23,3 29,8 23,13 9,13" fill="%s" stroke="#333" stroke-width=".8"/></svg>`,
		8+side, 13+side, 13+side, 8+side, wall, top))
}

// rail draws a rail of n units long with its two bars and end clips.
func rail(n int) template.HTML {
	x2 := 4 + 7*n
	return template.HTML(fmt.Sprintf(`<svg viewBox="0 0 32 24" aria-hidden="true">`+
		`<g stroke="#5d6470" stroke-linecap="round"><line x1="4" y1="10" x2="%d" y2="10" stroke-width="2.2"/>`+
		`<line x1="4" y1="15" x2="%d" y2="15" stroke-width="2.2"/>`+
		`<line x1="4" y1="7" x2="4" y2="18" stroke-width="2.6"/><line x1="%d" y1="7" x2="%d" y2="18" stroke-width="2.6"/></g></svg>`,
		x2, x2, x2, x2))
}

// marble is the icon of a ball.
const marble = template.HTML(`<svg viewBox="0 0 32 24" aria-hidden="true">` +
	`<circle cx="16" cy="12" r="8" fill="#c4c8ce" stroke="#333" stroke-width=".8"/>` +
	`<circle cx="13" cy="9" r="2.5" fill="white" fill-opacity=".8"/></svg>`)

// icon returns the picture of part k for the parts list: the tiles as in the
// 3D pictures, drawn ones for the rest; none for base plates.
func icon(k string) template.HTML {
	if i, ok := icons[k]; ok {
		return i
	}
	if r, ok := catalog.Rails[k]; ok {
		return rail(min(r.Length, 4))
	}
	switch k {
	case "o":
		return marble
	case "_", "@", "*", "(", ")", "e":
		return ""
	}
	if _, ok := catalog.Name(k); !ok {
		return ""
	}
	return inline(iso.Icon(k, 64))
}

// icons are pictures of the parts that are hard to tell apart by name.
var icons = map[string]template.HTML{
	"1": block(8, "#a5a6ab", "#7f8085"),
	"+": block(4, "#4a4c52", "#2a2b2f"),
	"^": template.HTML(`<svg viewBox="0 0 32 24" aria-hidden="true">` +
		`<polygon points="2,12 9,3 23,3 30,12 23,21 9,21" fill="#cfe4f5" stroke="#6aa9d8"/>` +
		`<polygon points="12,9 14,7 18,7 20,9 18,11 14,11" fill="white" stroke="#6aa9d8" stroke-width=".6"/>` +
		`<polygon points="7,14 9,12 13,12 15,14 13,16 9,16" fill="white" stroke="#6aa9d8" stroke-width=".6"/>` +
		`<polygon points="17,14 19,12 23,12 25,14 23,16 19,16" fill="white" stroke="#6aa9d8" stroke-width=".6"/></svg>`),
}

func init() { icons["="] = icons["^"] }

// partList names the counts like gravi's count command, with digit height
// stacks as large height tiles. The basic tiles are named with the inserts
// that sit in them, as the pictures show them: listed on their own they are
// nowhere to be seen.
func partList(c inventory.Counts) []part {
	n := inventory.Counts{}
	for k, v := range c {
		if reDigits.MatchString(k) {
			n["1"] += v * int(k[0]-'0')
		} else if v > 0 && k != "xG" {
			n[k] += v
		}
	}
	var out []part
	for _, k := range n.Keys() {
		name, ok := catalog.Name(k)
		if !ok {
			name = k
		}
		if strings.Contains("DGINPTZ", k) {
			name += " in a Basic Tile"
		}
		out = append(out, part{n[k], name, icon(k)})
	}
	return out
}

type pageStep struct {
	Number  int
	Title   string
	Picture template.HTML // 3D
	Plan    template.HTML // top view
	Parts   []part
	Lines   []string
}

type page struct {
	Title   string
	Intro   []string
	Plates  int
	Parts   []part
	Picture template.HTML
	Steps   []pageStep
}

// Write writes the booklet of run to w.
func Write(w io.Writer, run *notation.Run, opts Options) error {
	r, err := record(run, opts)
	if err != nil {
		return err
	}
	files, err := draw.Render(run, draw.Options{Relative: opts.Relative})
	if err != nil {
		return err
	}
	var final template.HTML
	for _, f := range files {
		if f.Level < 0 {
			final = inline(f.SVG)
		}
	}
	sm := sim.New(run)
	sm.Run()
	shapes := scene.Build(run, sm)
	all := steps(r.units)
	placed := map[piece]bool{}
	for _, s := range all {
		for k := range s.pieces {
			placed[k] = true
		}
	}
	p := page{
		Title:   instructions.Translate(run.Name),
		Plates:  inventory.BasePlates(run),
		Parts:   partList(inventory.Needed(run)),
		Picture: view(run, shapes, nil, placed, false),
	}
	if len(r.header) > 1 {
		p.Intro = r.header[1:] // the first line repeats the title
	}
	before := map[piece]bool{} // not nil, also for the first step
	for i, s := range all {
		title := map[string]string{"level": "Place the level", "tile": "Build", "rail": "Add the rails"}[s.kind]
		p.Steps = append(p.Steps, pageStep{i + 1, title, view(run, shapes, before, s.pieces, false),
			r.picture(opts, all[:i], s), partList(s.parts), s.lines})
		for k := range s.pieces {
			before[k] = true
		}
	}
	p.Steps = append(p.Steps, pageStep{len(all) + 1, "Marbles", view(run, shapes, nil, placed, true), final, nil, r.tail})
	return tmpl.Execute(w, p)
}

var tmpl = template.Must(template.New("booklet").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>
body { font-family: system-ui, sans-serif; color: #222; max-width: 72rem; margin: 2rem auto; padding: 0 1rem; }
h1 { margin-bottom: .25rem; }
svg { width: 100%; height: auto; display: block; }
.cover, .step { display: grid; grid-template-columns: 5fr 2fr; gap: 1.5rem; align-items: start;
  border-top: 2px solid #ddd; padding: 1.5rem 0; break-inside: avoid; }
.parts { list-style: none; padding: 0; margin: 0; }
.parts li { padding: .2rem 0; display: flex; align-items: center; }
.parts b { display: inline-block; min-width: 2.5rem; }
.parts .icon { flex: none; width: 2.6rem; margin-right: .5rem; vertical-align: middle; }
.parts .icon svg { width: 100%; }
.number { font-size: 2.5rem; font-weight: 700; line-height: 1; }
.lines { font-size: .85rem; color: #555; padding-left: 1rem; }
.plan { margin-top: 1rem; }
@media (max-width: 40rem) { .cover, .step { grid-template-columns: 1fr; } }
@media print { body { max-width: none; margin: 0; } }
</style>
</head>
<body>
<h1>{{.Title}}</h1>
{{range .Intro}}<p>{{.}}</p>{{end}}
<section class="cover">
<div>{{.Picture}}</div>
<div>
<h2>Parts</h2>
<ul class="parts">
{{range .Parts}}<li><span class="icon">{{.Icon}}</span><b>{{.Count}}×</b> {{.Name}}</li>
{{end}}<li><span class="icon"></span><b>{{.Plates}}×</b> Base Plate</li>
</ul>
</div>
</section>
{{range .Steps}}<section class="step">
<div>{{.Picture}}</div>
<div>
<div class="number">{{.Number}}</div>
<h3>{{.Title}}</h3>
{{if .Parts}}<ul class="parts">
{{range .Parts}}<li><span class="icon">{{.Icon}}</span><b>{{.Count}}×</b> {{.Name}}</li>
{{end}}</ul>{{end}}
<div class="plan">{{.Plan}}</div>
<ul class="lines">
{{range .Lines}}<li>{{.}}</li>
{{end}}</ul>
</div>
</section>
{{end}}</body>
</html>
`))
