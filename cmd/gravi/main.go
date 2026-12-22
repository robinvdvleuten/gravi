// Command gravi checks, simulates and explains GraviTrax marble runs
// written in gravi notation. It is a Go port of gravi by Wolfgang Friebel.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/gravi/booklet"
	"github.com/robinvdvleuten/gravi/catalog"
	"github.com/robinvdvleuten/gravi/check"
	"github.com/robinvdvleuten/gravi/draw"
	"github.com/robinvdvleuten/gravi/gltf"
	"github.com/robinvdvleuten/gravi/hexgrid"
	"github.com/robinvdvleuten/gravi/instructions"
	"github.com/robinvdvleuten/gravi/inventory"
	"github.com/robinvdvleuten/gravi/notation"
	"github.com/robinvdvleuten/gravi/sim"
)

// Version is the program version.
var Version = "0.1.0"

const usage = `gravi - check, simulate and explain GraviTrax marble runs

Usage: gravi [flags] <command> [arguments]

Commands:
  check FILE...         notation, marble paths, uphill rails, rails through
                        tiles, room under levels
  show FILE             building instructions; with -o PREFIX also SVG pictures
  simulate FILE         move the marbles and tell where each one ends
  count FILE            elements needed, and missing from your material
  steps FILE            building instructions as an HTML booklet of small
                        steps; -o names the file
  gltf FILE             3D scene (glTF 2.0) with marble paths; -o names the file
  elements [FILTER]     list elements and their symbols (gravi -e)
  sets [FILTER]         list construction sets, with -v their contents (gravi -s)

Material (-material) is a file in gravi's material notation; without it one
Starter Set is assumed.

Flags:
`

type options struct {
	material string
	relative bool
	verbose  bool
	quiet    bool
	yes      bool
	output   string
	motion   bool
	fill     bool
}

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "gravi:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	var o options
	fs := flag.NewFlagSet("gravi", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.material, "material", "", "file with your material (default: one Starter Set)")
	fs.BoolVar(&o.relative, "r", false, "coordinates relative to base plates")
	fs.BoolVar(&o.verbose, "v", false, "verbose output")
	fs.BoolVar(&o.quiet, "q", false, "quiet: only problems")
	fs.BoolVar(&o.yes, "y", false, "answer yes to all questions")
	fs.StringVar(&o.output, "o", "", "output file; for show: prefix of the SVG pictures")
	fs.BoolVar(&o.motion, "m", false, "SVG with moving marbles")
	fs.BoolVar(&o.fill, "f", false, "SVG: write coordinates on all empty base plate positions")
	version := fs.Bool("version", false, "print the version")
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *version {
		fmt.Fprintln(stdout, "gravi", Version)
		return nil
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return nil
	}
	cmd, rest := rest[0], rest[1:]
	// allow flags after the command too
	if err := fs.Parse(rest); err != nil {
		return err
	}
	rest = fs.Args()
	a := &app{o: o, in: bufio.NewReader(stdin), out: stdout, err: stderr}
	switch cmd {
	case "check":
		return a.check(rest)
	case "show":
		return a.show(rest)
	case "simulate", "sim":
		return a.simulate(rest)
	case "count":
		return a.count(rest)
	case "steps":
		return a.steps(rest)
	case "gltf":
		return a.gltf(rest)
	case "elements":
		return a.elements(rest)
	case "sets":
		return a.sets(rest)
	}
	return fmt.Errorf("unknown command %q (see gravi -h)", cmd)
}

type app struct {
	o   options
	in  *bufio.Reader
	out io.Writer
	err io.Writer
}

func (a *app) confirm(question string) bool {
	if a.o.yes {
		return true
	}
	fmt.Fprintf(a.err, "%s y/n ", question)
	line, _ := a.in.ReadString('\n')
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "y")
}

func (a *app) loadRun(args []string) (*notation.Run, error) {
	if len(args) != 1 {
		return nil, errors.New("give exactly one run file")
	}
	res, err := notation.ParseFile(args[0])
	if err != nil {
		return nil, err
	}
	for _, d := range res.Diagnostics {
		fmt.Fprintln(a.err, d)
	}
	if res.Died != "" {
		return nil, errors.New(res.Died)
	}
	if res.Run == nil {
		return nil, errors.New("no valid data found")
	}
	return res.Run, nil
}

func (a *app) check(files []string) error {
	if len(files) == 0 {
		return errors.New("check needs one or more files")
	}
	failed := 0
	for _, f := range files {
		res, err := notation.ParseFile(f)
		if err != nil {
			fmt.Fprintln(a.out, "error:", err)
			failed++
			continue
		}
		if !a.o.quiet {
			for _, l := range res.Info {
				fmt.Fprintln(a.out, l)
			}
		}
		for _, d := range res.Diagnostics {
			fmt.Fprintln(a.out, d)
		}
		if res.Errors > 0 || res.Died != "" {
			failed++
			continue
		}
		if res.Run != nil {
			s := sim.New(res.Run)
			s.Run()
			bad := false
			for _, st := range s.Stops {
				fmt.Fprintf(a.out, "error: marble %d (%s) stops after %s: nothing at %s\n", st.Marble,
					catalog.Colors[st.Color], catalog.Label(st.Tile), hexgrid.Num2Pos(st.X, st.Y, a.o.relative, false))
				bad = true
			}
			for _, id := range s.Endless {
				fmt.Fprintf(a.out, "error: marble %d keeps rolling in a loop: still moving after %d moves\n", id, sim.MaxMoves)
				bad = true
			}
			findings := check.Run(res.Run, s, a.o.relative)
			for _, f := range findings {
				if f.Severity == check.Info && !a.o.verbose || f.Severity == check.Hint && a.o.quiet {
					continue
				}
				fmt.Fprintln(a.out, f)
				if f.Severity == check.Error {
					bad = true
				}
			}
			if a.o.verbose && len(findings) > 0 {
				fmt.Fprintln(a.out, "assumptions:")
				for _, s := range check.Assumptions {
					fmt.Fprintln(a.out, "  "+s)
				}
			}
			if bad {
				failed++
			} else if !a.o.quiet {
				fmt.Fprintln(a.out, "OK")
			}
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d runs have problems", failed, len(files))
	}
	return nil
}

func (a *app) show(args []string) error {
	r, err := a.loadRun(args)
	if err != nil {
		return err
	}
	if a.o.verbose {
		if err := a.printCount(r); err != nil {
			return err
		}
	}
	if err := instructions.Write(a.out, r, instructions.Options{Relative: a.o.relative, Verbose: a.o.verbose}); err != nil {
		return err
	}
	if a.o.output == "" {
		return nil
	}
	files, err := draw.Render(r, draw.Options{Motion: a.o.motion, Fill: a.o.fill, Relative: a.o.relative})
	if err != nil {
		return err
	}
	prefix := strings.TrimSuffix(a.o.output, ".svg")
	for _, f := range files {
		name := prefix + ".svg"
		if f.Level >= 0 {
			name = fmt.Sprintf("%s_%d.svg", prefix, f.Level)
		}
		if _, err := os.Stat(name); err == nil && !a.confirm(fmt.Sprintf("File %s existing, overwrite it?", name)) {
			continue
		}
		if err := os.WriteFile(name, []byte(f.SVG), 0o644); err != nil {
			return err
		}
		fmt.Fprintf(a.err, "Created %s\n", name)
	}
	return nil
}

func (a *app) gltf(args []string) error {
	r, err := a.loadRun(args)
	if err != nil {
		return err
	}
	s := sim.New(r)
	s.Run()
	return a.write(func(w io.Writer) error { return gltf.Write(w, r, s) })
}

func (a *app) steps(args []string) error {
	r, err := a.loadRun(args)
	if err != nil {
		return err
	}
	return a.write(func(w io.Writer) error { return booklet.Write(w, r, booklet.Options{Relative: a.o.relative}) })
}

// write runs fn on stdout, or on the -o file (asking before overwriting it).
func (a *app) write(fn func(io.Writer) error) error {
	if a.o.output == "" {
		return fn(a.out)
	}
	if _, err := os.Stat(a.o.output); err == nil && !a.confirm(fmt.Sprintf("File %s existing, overwrite it?", a.o.output)) {
		return nil
	}
	f, err := os.Create(a.o.output)
	if err != nil {
		return err
	}
	if err := fn(f); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(a.err, "Created %s\n", a.o.output)
	return nil
}

func (a *app) count(args []string) error {
	r, err := a.loadRun(args)
	if err != nil {
		return err
	}
	return a.printCount(r)
}

func (a *app) printCount(r *notation.Run) error {
	mat, err := a.material()
	if err != nil {
		return err
	}
	cmp := inventory.Compare(inventory.Needed(r), mat.Owned())
	fmt.Fprintln(a.out, "Number of elements required")
	printItems(a.out, cmp.Needed, a.o.verbose)
	fmt.Fprintf(a.out, "%3d    %s\n", inventory.BasePlates(r), "Base Plate")
	for _, n := range cmp.Notes {
		fmt.Fprintf(a.out, "\t%s\n", n)
	}
	for _, k := range cmp.Missing.Keys() {
		fmt.Fprintf(a.out, "\tmissing: %d x %s\n", cmp.Missing[k], catalog.Label(k))
	}
	return nil
}

// material reads the -material file, or assumes one Starter Set.
func (a *app) material() (*inventory.Material, error) {
	if a.o.material == "" {
		return inventory.StarterSet(), nil
	}
	b, err := os.ReadFile(a.o.material)
	if err != nil {
		return nil, err
	}
	m, errs := inventory.ParseMaterial(string(b))
	if len(errs) > 0 {
		return nil, fmt.Errorf("%s: %s", a.o.material, strings.Join(errs, "; "))
	}
	return m, nil
}

func printItems(w io.Writer, c inventory.Counts, byCount bool) {
	keys := c.Keys()
	if byCount {
		sort.SliceStable(keys, func(i, j int) bool { return c[keys[i]] > c[keys[j]] })
	}
	for _, k := range keys {
		fmt.Fprintf(w, "%3d %3s %s\n", c[k], k, catalog.Label(k))
	}
}

func (a *app) simulate(args []string) error {
	r, err := a.loadRun(args)
	if err != nil {
		return err
	}
	s := sim.New(r)
	s.Run()
	if a.o.verbose {
		for _, l := range s.Trace() {
			fmt.Fprintln(a.out, l)
		}
		fmt.Fprintln(a.out)
	}
	moved := map[int]bool{}
	pos := func(x, y int) string { return hexgrid.Num2Pos(x, y, a.o.relative, false) }
	stops := map[int]sim.Event{}
	for _, st := range s.Stops {
		stops[st.Marble] = st
	}
	endless := map[int]bool{}
	for _, id := range s.Endless {
		endless[id] = true
	}
	problems := 0
	for id, path := range s.Paths {
		if len(path) == 0 {
			continue
		}
		moved[id] = true
		color := ""
		for _, m := range s.Initial {
			if m.ID == id {
				color = catalog.Colors[m.Color]
			}
		}
		first, last := path[0], path[len(path)-1]
		fmt.Fprintf(a.out, "Marble %d (%s) from %s at %s: ", id, color, catalog.Label(first.Sym), pos(first.X, first.Y))
		if st, ok := stops[id]; ok {
			problems++
			fmt.Fprintf(a.out, "stops after %s at %s, nothing to roll on at %s\n", catalog.Label(last.Sym), pos(last.X, last.Y), pos(st.X, st.Y))
			continue
		}
		if endless[id] {
			problems++
			fmt.Fprintf(a.out, "keeps rolling in a loop, still moving after %d moves\n", sim.MaxMoves)
			continue
		}
		fmt.Fprintf(a.out, "ends on %s at %s after %s time units\n", catalog.Label(last.Sym), pos(last.X, last.Y), strconv.FormatFloat(last.Time, 'f', 1, 64))
	}
	for _, m := range s.Initial {
		if !moved[m.ID] {
			t := s.Tiles()[m.Tile]
			fmt.Fprintf(a.out, "Marble %d (%s) stays on %s at %s\n", m.ID, catalog.Colors[m.Color], catalog.Label(t.Sym), pos(t.X, t.Y))
		}
	}
	if problems > 0 {
		return fmt.Errorf("%d marbles do not reach an end point", problems)
	}
	return nil
}

func (a *app) elements(args []string) error {
	var filter []string
	for _, arg := range args {
		filter = append(filter, strings.Split(arg, ",")...)
	}
	for _, e := range catalog.Elements {
		if len(filter) > 0 {
			keep := false
			for _, f := range filter {
				if e.Sym == f || strings.Contains(strings.ToLower(e.Name), strings.ToLower(f)) {
					keep = true
				}
			}
			if !keep {
				continue
			}
		}
		fmt.Fprintf(a.out, "%2s %s\n", e.Sym, e.Name)
	}
	return nil
}

func (a *app) sets(args []string) error {
	var filter []string
	for _, arg := range args {
		filter = append(filter, strings.Split(arg, ",")...)
	}
	sets := append([]catalog.Set(nil), catalog.Sets...)
	sort.Slice(sets, func(i, j int) bool { return sets[i].ID < sets[j].ID })
	for _, s := range sets {
		if len(filter) > 0 {
			keep := false
			for _, f := range filter {
				if f == strconv.Itoa(s.ID) || strings.Contains(strings.ToLower(s.Name), strings.ToLower(f)) {
					keep = true
				}
			}
			if !keep {
				continue
			}
		}
		fmt.Fprintf(a.out, "%2d %s\n", s.ID, s.Name)
		if a.o.verbose || len(filter) > 0 {
			c := append([]catalog.Count(nil), s.Contents...)
			sort.SliceStable(c, func(i, j int) bool { return c[i].N > c[j].N })
			for _, x := range c {
				fmt.Fprintf(a.out, "   %3d x %s\n", x.N, catalog.Label(x.Sym))
			}
		}
	}
	return nil
}
