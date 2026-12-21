// Package booklet writes the building instructions of a run as one HTML page:
// a parts list, then numbered steps of a few parts each. The picture of a step
// shows the parts placed earlier faded and the new parts in full color.
//
// The text and the pictures come from the instructions and draw packages, so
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
	"github.com/robinvdvleuten/gravi/inventory"
	"github.com/robinvdvleuten/gravi/notation"
)

// maxPerStep is the number of positions or rails a step holds at most.
const maxPerStep = 4

// Options control the output.
type Options struct {
	Relative bool // coordinates relative to base plates
}

// step is one numbered step of the booklet.
type step struct {
	kind  string
	lines []string
	parts inventory.Counts
	draws []func(*draw.Canvas)
}

// unit is a text line of the instructions with the drawing calls of its parts.
type unit struct {
	kind  string // "level", "tile" or "rail"
	level int
	lines []string
	parts inventory.Counts
	draws []func(*draw.Canvas)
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
		r.cur = &unit{kind: kind, level: r.level, parts: inventory.Counts{}}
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
		for _, t := range r.run.Tiles {
			if t.Elem == sym && t.X == x && t.Y == y && t.Z == z {
				r.level = t.Level
			}
		}
		r.add("level", f).parts[sym]++
	case sym == "e", sym == "E":
		// a double balcony (E) is notated at both ends and drawn at one
		r.add("tile", f).parts[sym]++
	default:
		u := r.add("tile", f)
		key := [3]int{x, y, r.level}
		if r.seen[key] {
			return
		}
		r.seen[key] = true
		sub := &notation.Run{}
		for _, t := range r.run.Tiles {
			if t.X == x && t.Y == y && t.Level == r.level && !strings.ContainsAny(t.Elem, "=^E") {
				sub.Tiles = append(sub.Tiles, t)
			}
		}
		for k, v := range inventory.Needed(sub) {
			u.parts[k] += v
		}
	}
}

func (r *recorder) Rail(sym string, x1, y1, x2, y2, dir int, detail catalog.Val) {
	r.add("rail", func(c *draw.Canvas) { c.Rail(sym, x1, y1, x2, y2, dir, detail) }).parts[sym]++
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

// steps groups the units into steps: a transparent level is a step of its
// own; otherwise a step holds up to maxPerStep tiles or rails of one level.
func steps(units []*unit) []*step {
	var out []*step
	var prev *unit
	n := 0
	for _, u := range units {
		if prev == nil || u.kind == "level" || prev.kind == "level" || u.kind != prev.kind ||
			u.level != prev.level || n == maxPerStep {
			out = append(out, &step{kind: u.kind, parts: inventory.Counts{}})
			n = 0
		}
		s := out[len(out)-1]
		s.lines = append(s.lines, u.lines...)
		s.draws = append(s.draws, u.draws...)
		for k, v := range u.parts {
			s.parts[k] += v
		}
		n++
		prev = u
	}
	return out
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
}

// partList names the counts like gravi's count command, with digit height
// stacks as large height tiles.
func partList(c inventory.Counts) []part {
	n := inventory.Counts{}
	for k, v := range c {
		if reDigits.MatchString(k) {
			n["1"] += v * int(k[0]-'0')
		} else if v > 0 {
			n[k] += v
		}
	}
	var out []part
	for _, k := range n.Keys() {
		name, ok := catalog.Name(k)
		if !ok {
			name = k
		}
		out = append(out, part{n[k], name})
	}
	return out
}

type pageStep struct {
	Number  int
	Title   string
	Picture template.HTML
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
	r := &recorder{run: run, seen: map[[3]int]bool{}}
	if err := instructions.Write(r, run, instructions.Options{Relative: opts.Relative, Draw: r}); err != nil {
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
	p := page{
		Title:   instructions.Translate(run.Name),
		Plates:  inventory.BasePlates(run),
		Parts:   partList(inventory.Needed(run)),
		Picture: final,
	}
	if len(r.header) > 1 {
		p.Intro = r.header[1:] // the first line repeats the title
	}
	all := steps(r.units)
	for i, s := range all {
		title := map[string]string{"level": "Place the level", "tile": "Build", "rail": "Add the rails"}[s.kind]
		p.Steps = append(p.Steps, pageStep{i + 1, title, r.picture(opts, all[:i], s), partList(s.parts), s.lines})
	}
	p.Steps = append(p.Steps, pageStep{len(all) + 1, "Marbles", final, nil, r.tail})
	return tmpl.Execute(w, p)
}

var tmpl = template.Must(template.New("booklet").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<style>
body { font-family: system-ui, sans-serif; color: #222; max-width: 60rem; margin: 2rem auto; padding: 0 1rem; }
h1 { margin-bottom: .25rem; }
svg { width: 100%; height: auto; display: block; }
.cover, .step { display: grid; grid-template-columns: 2fr 1fr; gap: 1.5rem; align-items: start;
  border-top: 2px solid #ddd; padding: 1.5rem 0; break-inside: avoid; }
.parts { list-style: none; padding: 0; margin: 0; }
.parts li { padding: .15rem 0; }
.parts b { display: inline-block; min-width: 2.5rem; }
.number { font-size: 2.5rem; font-weight: 700; line-height: 1; }
.lines { font-size: .85rem; color: #555; padding-left: 1rem; }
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
{{range .Parts}}<li><b>{{.Count}}×</b> {{.Name}}</li>
{{end}}<li><b>{{.Plates}}×</b> Base Plate</li>
</ul>
</div>
</section>
{{range .Steps}}<section class="step">
<div>{{.Picture}}</div>
<div>
<div class="number">{{.Number}}</div>
<h3>{{.Title}}</h3>
{{if .Parts}}<ul class="parts">
{{range .Parts}}<li><b>{{.Count}}×</b> {{.Name}}</li>
{{end}}</ul>{{end}}
<ul class="lines">
{{range .Lines}}<li>{{.}}</li>
{{end}}</ul>
</div>
</section>
{{end}}</body>
</html>
`))
