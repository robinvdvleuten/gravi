// Command knikkerbaan checks, simulates and explains GraviTrax marble runs
// written in gravi notation. It is a Go port of gravi by Wolfgang Friebel.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/knikkerbaan/catalog"
	"github.com/robinvdvleuten/knikkerbaan/check"
	"github.com/robinvdvleuten/knikkerbaan/draw"
	"github.com/robinvdvleuten/knikkerbaan/hexgrid"
	"github.com/robinvdvleuten/knikkerbaan/instructions"
	"github.com/robinvdvleuten/knikkerbaan/internal/dump"
	"github.com/robinvdvleuten/knikkerbaan/inventory"
	"github.com/robinvdvleuten/knikkerbaan/notation"
	"github.com/robinvdvleuten/knikkerbaan/sim"
	"github.com/robinvdvleuten/knikkerbaan/store"
)

// Version is the program version.
var Version = "0.1.0"

const usage = `knikkerbaan - check, simulate and explain GraviTrax marble runs

Usage: knikkerbaan [flags] <command> [arguments]

Commands:
  check FILE...         check runs without storing them: notation, marble paths,
                        uphill rails, rails through tiles, room under levels
  add FILE|DIR...       store runs or owned material (gravi -a)
  list [CRITERIA...]    list stored runs (gravi without options)
  show RUN              building instructions; with -o PREFIX also SVG pictures
  simulate RUN          move the marbles and tell where each one ends
  count RUN             elements needed and missing for a run
  export RUN            print the notation of a stored run (gravi -x)
  delete RUN            delete a stored run (gravi -d)
  elements [FILTER]     list elements and their symbols (gravi -e)
  sets [FILTER]         list construction sets, with -v their contents (gravi -s)
  inventory [OWNER]     owned sets and elements (gravi -i)

RUN is the id of a stored run or the name of a run file.
List criteria: a run id, a board size like 2x2 or 2x2x1, an element symbol,
a part of the name (3 or more characters) or OK (enough material).
Criteria joined by a comma must all match; separated by spaces any may match.

Flags:
`

type options struct {
	dir      string
	owner    string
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
		fmt.Fprintln(os.Stderr, "knikkerbaan:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	var o options
	fs := flag.NewFlagSet("knikkerbaan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.dir, "d", store.DefaultDir(), "directory with stored runs and material")
	fs.StringVar(&o.owner, "u", "", "person whose material is used (default: main user)")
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
		fmt.Fprintln(stdout, "knikkerbaan", Version)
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
	case "add":
		return a.add(rest)
	case "list":
		return a.list(rest)
	case "show":
		return a.show(rest)
	case "simulate", "sim":
		return a.simulate(rest)
	case "count":
		return a.count(rest)
	case "export":
		return a.export(rest)
	case "delete":
		return a.delete(rest)
	case "elements":
		return a.elements(rest)
	case "sets":
		return a.sets(rest)
	case "inventory":
		return a.inventory(rest)
	case "debug-dump", "debug-trace", "debug-instructions", "debug-svg", "debug-check":
		return a.debug(cmd, rest)
	}
	return fmt.Errorf("unknown command %q (see knikkerbaan -h)", cmd)
}

type app struct {
	o   options
	in  *bufio.Reader
	out io.Writer
	err io.Writer
	st  *store.Store
}

func (a *app) store() (*store.Store, error) {
	if a.st != nil {
		return a.st, nil
	}
	s, err := store.Open(a.o.dir)
	a.st = s
	return s, err
}

func (a *app) confirm(question string) bool {
	if a.o.yes {
		return true
	}
	fmt.Fprintf(a.err, "%s y/n ", question)
	line, _ := a.in.ReadString('\n')
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "y")
}

// load returns a run from a file name or a stored run id.
func (a *app) load(arg string) (*notation.Result, string, error) {
	if _, err := os.Stat(arg); err == nil {
		res, err := notation.ParseFile(arg)
		return res, arg, err
	}
	id, err := strconv.Atoi(arg)
	if err != nil {
		return nil, "", fmt.Errorf("%s: no such file or run id", arg)
	}
	s, err := a.store()
	if err != nil {
		return nil, "", err
	}
	e, err := s.Get(id)
	if err != nil {
		return nil, "", err
	}
	return e.Result, e.Path, nil
}

func (a *app) loadRun(args []string) (*notation.Run, error) {
	if len(args) != 1 {
		return nil, errors.New("give exactly one run id or file")
	}
	res, _, err := a.load(args[0])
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
			return err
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
					catalog.Colors[st.Color], tileName(st.Tile), hexgrid.Num2Pos(st.X, st.Y, a.o.relative, false))
				bad = true
			}
			findings := check.Run(res.Run, s, a.o.relative)
			for _, f := range findings {
				if f.Severity == check.Info && !a.o.verbose {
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

func tileName(sym string) string {
	n, ok := catalog.Name(sym)
	if !ok {
		return sym
	}
	return n
}

func (a *app) add(args []string) error {
	if len(args) == 0 {
		b, err := io.ReadAll(a.in)
		if err != nil {
			return err
		}
		return a.addContent(string(b), "STDIN")
	}
	for _, arg := range args {
		files := []string{arg}
		if fi, err := os.Stat(arg); err == nil && fi.IsDir() {
			files, _ = filepath.Glob(filepath.Join(arg, "*"))
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			if err := a.addContent(string(b), f); err != nil {
				fmt.Fprintln(a.err, err)
			}
		}
	}
	return nil
}

func (a *app) addContent(content, fname string) error {
	s, err := a.store()
	if err != nil {
		return err
	}
	if notation.IsMaterial(content) {
		m, errs := inventory.ParseMaterial(content)
		for _, e := range errs {
			fmt.Fprintf(a.err, "########### %s (file %s!)\n", e, fname)
		}
		if len(errs) > 0 {
			return fmt.Errorf("%s: material not stored", fname)
		}
		fmt.Fprintf(a.out, "Registering material for %s\n", m.Owner)
		return s.SaveMaterial(m)
	}
	res := notation.Parse(content, fname)
	for _, d := range res.Diagnostics {
		fmt.Fprintln(a.err, d)
	}
	if res.Errors > 0 || res.Died != "" || res.Run == nil {
		return fmt.Errorf("%s: run not stored", fname)
	}
	replace := false
	if e, _ := s.Find(res.Run); e != nil {
		if !a.confirm(fmt.Sprintf("Marble run '%s' existing, replace it?", res.Run.Name)) {
			return nil
		}
		replace = true
	}
	id, err := s.Save(content, res.Run, replace)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Registering marble run '%s' as %d\n", res.Run.Name, id)
	return nil
}

var reSize = regexp.MustCompile(`^(\d+)x(\d+)(?:$|x(\d+))$`)
var reElem = regexp.MustCompile(`^[kwxyz]?.$`)

func (a *app) list(args []string) error {
	s, err := a.store()
	if err != nil {
		return err
	}
	all, err := s.Runs()
	if err != nil {
		return err
	}
	mat, err := s.Material(a.o.owner)
	if err != nil {
		return err
	}
	owned := mat.Owned()
	printed := false
	for _, e := range all {
		r := e.Run()
		if r == nil {
			continue
		}
		bx, by := (r.SizeX+5)/6, (r.SizeY+4)/5
		needed := inventory.Needed(r)
		cmp := inventory.Compare(needed, owned)
		ok := len(cmp.Missing) == 0
		match := len(args) == 0
		for _, arg := range args {
			all := true
			for _, c := range strings.Split(arg, ",") {
				switch {
				case regexp.MustCompile(`^\d+$`).MatchString(c):
					all = all && c == strconv.Itoa(e.ID)
				case reSize.MatchString(c):
					m := reSize.FindStringSubmatch(c)
					x, _ := strconv.Atoi(m[1])
					y, _ := strconv.Atoi(m[2])
					all = all && x == by && y == bx
					if m[3] != "" {
						z, _ := strconv.Atoi(m[3])
						all = all && z == r.Layers
					}
				case strings.EqualFold(c, "ok"):
					all = all && ok
				case reElem.MatchString(c):
					all = all && needed[c] > 0
				case len(c) > 2:
					all = all && strings.Contains(strings.ToLower(r.Name), strings.ToLower(c))
				}
			}
			if all {
				match = true
			}
		}
		if !match {
			continue
		}
		if !printed {
			head := " id OK x*y*z title (source)"
			ver := "knikkerbaan " + Version
			fmt.Fprintf(a.out, "List of registered marble runs\n%s\n%s%s%s\n%s\n", strings.Repeat("-", 80),
				head, strings.Repeat(" ", 80-len(head)-len(ver)), ver, strings.Repeat("-", 80))
			printed = true
		}
		name := instructions.Translate(r.Name)
		if r.Source != "" {
			name += " (" + r.Source + ")"
		} else if r.Author != "" {
			name += " (" + r.Author + ")"
		}
		okS := "N"
		if ok {
			okS = "Y"
		}
		fmt.Fprintf(a.out, "%3d %2s%2dx%1dx%1d %s\n", e.ID, okS, by, bx, r.Layers, name)
	}
	if !printed {
		fmt.Fprintln(a.err, "no marble runs found")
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

func (a *app) count(args []string) error {
	r, err := a.loadRun(args)
	if err != nil {
		return err
	}
	return a.printCount(r)
}

func (a *app) printCount(r *notation.Run) error {
	s, err := a.store()
	if err != nil {
		return err
	}
	mat, err := s.Material(a.o.owner)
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
		fmt.Fprintf(a.out, "\tmissing: %d x %s\n", cmp.Missing[k], tileName(k))
	}
	return nil
}

func printItems(w io.Writer, c inventory.Counts, byCount bool) {
	keys := c.Keys()
	if byCount {
		sort.SliceStable(keys, func(i, j int) bool { return c[keys[i]] > c[keys[j]] })
	}
	for _, k := range keys {
		fmt.Fprintf(w, "%3d %3s %s\n", c[k], k, tileName(k))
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
		tiles := 0
		for _, p := range path {
			if _, isTile := catalog.Rules[p.Sym]; isTile && !isRail(p.Sym) {
				tiles++
			}
		}
		fmt.Fprintf(a.out, "Marble %d (%s) from %s at %s: ", id, color, tileName(first.Sym), pos(first.X, first.Y))
		if st, ok := stops[id]; ok {
			problems++
			fmt.Fprintf(a.out, "stops after %s at %s, nothing to roll on at %s\n", tileName(last.Sym), pos(last.X, last.Y), pos(st.X, st.Y))
			continue
		}
		fmt.Fprintf(a.out, "ends on %s at %s after %s time units\n", tileName(last.Sym), pos(last.X, last.Y), strconv.FormatFloat(last.Time, 'f', 1, 64))
	}
	for _, m := range s.Initial {
		if !moved[m.ID] {
			t := s.Tiles()[m.Tile]
			fmt.Fprintf(a.out, "Marble %d (%s) stays on %s at %s\n", m.ID, catalog.Colors[m.Color], tileName(t.Sym), pos(t.X, t.Y))
		}
	}
	if problems > 0 {
		return fmt.Errorf("%d marbles stop before an end point", problems)
	}
	return nil
}

func isRail(sym string) bool {
	_, ok := catalog.Rails[sym]
	return ok && sym != "e"
}

func (a *app) export(args []string) error {
	if len(args) != 1 {
		return errors.New("give exactly one run id")
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return fmt.Errorf("%s is not a run id", args[0])
	}
	s, err := a.store()
	if err != nil {
		return err
	}
	e, err := s.Get(id)
	if err != nil {
		return err
	}
	if a.o.output != "" {
		if _, err := os.Stat(a.o.output); err == nil && !a.confirm(fmt.Sprintf("File %s existing, overwrite it?", a.o.output)) {
			return nil
		}
		return os.WriteFile(a.o.output, []byte(e.Content), 0o644)
	}
	_, err = io.WriteString(a.out, e.Content)
	return err
}

func (a *app) delete(args []string) error {
	if len(args) != 1 {
		return errors.New("give exactly one run id")
	}
	id, err := strconv.Atoi(args[0])
	if err != nil {
		return fmt.Errorf("%s is not a run id", args[0])
	}
	s, err := a.store()
	if err != nil {
		return err
	}
	e, err := s.Get(id)
	if err != nil {
		return err
	}
	name := ""
	if e.Run() != nil {
		name = e.Run().Name
	}
	if !a.confirm(fmt.Sprintf("really delete '%s'", name)) {
		return nil
	}
	if err := s.Delete(id); err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Run %s deleted\n", name)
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
				fmt.Fprintf(a.out, "   %3d x %s\n", x.N, tileName(x.Sym))
			}
		}
	}
	return nil
}

func (a *app) inventory(args []string) error {
	s, err := a.store()
	if err != nil {
		return err
	}
	owner := a.o.owner
	if len(args) > 0 {
		owner = args[0]
	}
	m, err := s.Material(owner)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Material of %s\n", m.Owner)
	fmt.Fprintln(a.out, "Number of owned sets")
	ids := make([]int, 0, len(m.Sets))
	for id := range m.Sets {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		set, _ := catalog.SetByID(id)
		fmt.Fprintf(a.out, "%3d     %s\n", m.Sets[id], set.Name)
	}
	fmt.Fprintln(a.out, "Number of owned elements")
	printItems(a.out, m.Owned(), a.o.verbose)
	return nil
}

func (a *app) debug(cmd string, args []string) error {
	if len(args) != 1 {
		return errors.New("give one file")
	}
	res, err := notation.ParseFile(args[0])
	if err != nil {
		return err
	}
	switch cmd {
	case "debug-dump":
		dump.Run(a.out, res)
	case "debug-trace":
		if res.Run == nil || res.Died != "" {
			return nil
		}
		s := sim.New(res.Run)
		s.Run()
		for _, l := range s.Trace() {
			fmt.Fprintln(a.out, l)
		}
	case "debug-instructions":
		if res.Run == nil || res.Died != "" {
			return nil
		}
		return instructions.Write(a.out, res.Run, instructions.Options{})
	case "debug-check":
		if res.Run == nil || res.Died != "" {
			return nil
		}
		s := sim.New(res.Run)
		s.Run()
		for _, f := range check.Run(res.Run, s, a.o.relative) {
			fmt.Fprintln(a.out, f)
		}
	case "debug-svg":
		if res.Run == nil || res.Died != "" {
			return nil
		}
		files, err := draw.Render(res.Run, draw.Options{Motion: a.o.motion})
		if err != nil {
			return err
		}
		for _, f := range files {
			fmt.Fprintf(a.out, "=== level %d\n%s\n", f.Level, f.SVG)
		}
	}
	return nil
}
