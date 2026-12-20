// Package inventory counts the elements a run needs and compares them with
// the material someone owns.
//
// Counting follows gravi's get_run_elements and get_owned_elements
// (https://github.com/wofr06/marblerun, GPL-3.0). The comparison fixes
// gravi's check_num_elements, whose operator precedence errors could hide
// missing small height tiles and pillars (see DEVIATIONS.md).
package inventory

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/knikkerbaan/catalog"
	"github.com/robinvdvleuten/knikkerbaan/notation"
)

// Counts maps element symbols to numbers of pieces.
type Counts map[string]int

// Keys returns the symbols in sorted order.
func (c Counts) Keys() []string {
	k := make([]string, 0, len(c))
	for s := range c {
		k = append(k, s)
	}
	sort.Strings(k)
	return k
}

// Needed returns the elements a run uses, counted like gravi's get_run_elements:
// one entry per tile and rail; digit height tiles count as one entry of their
// digit; tiles that sit on a basic tile (D, G, I, N, P, T, Z) add a basic tile.
func Needed(run *notation.Run) Counts {
	n := Counts{}
	for _, r := range run.Rails {
		n[r.Elem]++
	}
	for _, t := range run.Tiles {
		n[t.Elem]++
	}
	for _, s := range strings.Split("DGINPTZ", "") {
		if n[s] > 0 {
			n["xG"] += n[s]
		}
	}
	if _, ok := n["E"]; ok {
		n["E"] /= 2
	}
	return n
}

// BasePlates returns the number of base plates the run covers.
func BasePlates(run *notation.Run) int {
	bx := (run.SizeX + 5) / 6
	by := (run.SizeY + 4) / 5
	return bx*by - len(run.Excludes)
}

// Material is what one person owns: whole sets plus extra (or missing) elements.
type Material struct {
	Owner    string
	Main     bool
	Comment  string
	Sets     map[int]int // set id -> count
	Elements Counts      // extra elements, negative for lost ones
}

// StarterSet is the default material when nothing is registered: one Starter Set.
func StarterSet() *Material {
	s, _ := catalog.SetByName("Starter Set")
	return &Material{Owner: "self", Sets: map[int]int{s.ID: 1}, Elements: Counts{}}
}

// Owned returns all elements in the material (gravi's get_owned_elements).
func (m *Material) Owned() Counts {
	o := Counts{}
	for s, e := range m.Elements {
		o[s] += e
	}
	sets := m.Sets
	if len(sets) == 0 {
		s, _ := catalog.SetByName("Starter Set")
		sets = map[int]int{s.ID: 1}
	}
	for id, n := range sets {
		set, ok := catalog.SetByID(id)
		if !ok {
			continue
		}
		for _, c := range set.Contents {
			o[c.Sym] += n * c.N
		}
	}
	return o
}

// Comparison is the result of checking needed against owned elements.
type Comparison struct {
	Needed  Counts // normalized: height tiles in large tiles, 2-in-1 counted as switch
	Missing Counts
	Notes   []string // substitutions made (small tiles for large ones, ...)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Compare checks whether the owned elements suffice. Two small height tiles
// can replace a large one, an unused tunnel pillar a pillar, and without walls
// a pillar can be built from 7 large height tiles (or 14 small ones).
func Compare(needed, owned Counts) Comparison {
	need := Counts{}
	for k, v := range needed {
		need[k] = v
	}
	own := Counts{}
	for k, v := range owned {
		own[k] = v
	}
	var notes []string
	// digit height tiles were counted per stack; convert to large tiles
	for d := 2; d <= 9; d++ {
		k := strconv.Itoa(d)
		if c, ok := need[k]; ok {
			need["1"] += d * c
			delete(need, k)
		}
	}
	// self made larger height tiles count as several large ones
	for d := 2; d <= 9; d++ {
		k := strconv.Itoa(d)
		if c := own[k]; c > 0 {
			own["1"] += d * c
			delete(own, k)
		}
	}
	// two unused small height tiles replace a large one
	if miss := need["1"] - own["1"]; miss > 0 {
		free := (own["+"] - need["+"]) / 2
		if free > 0 {
			added := min(miss, free)
			need["+"] += 2 * added
			own["1"] += added
			notes = append(notes, fmt.Sprintf("%d large height tiles replaced by %d small ones", added, 2*added))
		}
	}
	// an unused tunnel pillar can be used as an ordinary pillar
	if miss := need["L"] - own["L"]; miss > 0 {
		if free := own["xL"] - need["xL"]; free > 0 {
			added := min(miss, free)
			need["xL"] += added
			own["L"] += added
			notes = append(notes, fmt.Sprintf("%d pillars replaced by tunnel pillars", added))
		}
	}
	// without walls a pillar can be replaced by height tiles (14 units)
	if miss := need["L"] - own["L"]; miss > 0 && need["xl"]+need["xm"]+need["xs"] == 0 {
		free1 := own["1"] - need["1"]
		freePlus := own["+"] - need["+"]
		if free1 < 0 {
			free1 = 0
		}
		if freePlus < 0 {
			freePlus = 0
		}
		added := min(miss, (2*free1+freePlus)/14)
		if added > 0 {
			large := min(7*added, free1)
			small := 14*added - 2*large
			need["1"] += large
			need["+"] += small
			own["L"] += added
			notes = append(notes, fmt.Sprintf("%d pillars built from height tiles", added))
		}
	}
	// switch and 2 in 1 are the same element
	if c, ok := need["Y"]; ok {
		need["S"] += c
		delete(need, "Y")
	}
	missing := Counts{}
	for k, v := range need {
		if own[k] < v {
			missing[k] = v - own[k]
		}
	}
	return Comparison{Needed: need, Missing: missing, Notes: notes}
}

var (
	reMatLine  = regexp.MustCompile(`(-?\d+)\s*x?\s+(.*)`)
	reElemSym  = regexp.MustCompile(`^x?.$`)
	reMatSplit = regexp.MustCompile(`[\n;]`)
)

// ParseMaterial parses material notation (gravi's parse_material):
//
//	Owner Robin *
//	1 Starter Set
//	2 Trax
//	-1 C
func ParseMaterial(content string) (*Material, []string) {
	m := &Material{Owner: "self", Sets: map[int]int{}, Elements: Counts{}}
	var errs []string
	comment := ""
	first := true
	for i, line := range reMatSplit.Split(content, -1) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if j := strings.Index(line, "#"); j >= 0 {
			c := strings.TrimSpace(line[j+1:])
			line = strings.TrimRight(line[:j], " \t")
			if line == "" {
				comment += c + "\n"
				continue
			}
		}
		if first && !regexp.MustCompile(`\d`).MatchString(line) {
			s := regexp.MustCompile(`(?i)^\s*owner:?\s+`).ReplaceAllString(line, "")
			if strings.Contains(s, "*") {
				m.Main = true
				s = regexp.MustCompile(`\s*\*\s*`).ReplaceAllString(s, "")
			}
			m.Owner = strings.TrimSpace(s)
			m.Comment = comment
			first = false
			continue
		}
		first = false
		mm := reMatLine.FindStringSubmatch(line)
		if mm == nil {
			errs = append(errs, fmt.Sprintf("Unknown material line '%s' (line %d)", line, i+1))
			continue
		}
		count, _ := strconv.Atoi(mm[1])
		item := strings.TrimRight(mm[2], " \t")
		if reElemSym.MatchString(item) {
			if _, ok := catalog.Name(item); !ok {
				errs = append(errs, fmt.Sprintf("Unknown element %s (line %d)", item, i+1))
				continue
			}
			m.Elements[item] += count
			continue
		}
		var exact, prefix []catalog.Set
		for _, s := range catalog.Sets {
			if strings.EqualFold(s.Name, item) {
				exact = append(exact, s)
			} else if strings.HasPrefix(strings.ToLower(s.Name), strings.ToLower(item)) {
				prefix = append(prefix, s)
			}
		}
		switch {
		case len(exact) == 1:
			m.Sets[exact[0].ID] += count
		case len(exact) == 0 && len(prefix) == 1:
			m.Sets[prefix[0].ID] += count
		case len(prefix) > 1:
			var names []string
			for _, s := range prefix {
				names = append(names, s.Name)
			}
			errs = append(errs, fmt.Sprintf("Ambig set name '%s': %s (line %d)", item, strings.Join(names, " "), i+1))
		default:
			errs = append(errs, fmt.Sprintf("Unknown set name '%s' (line %d)", item, i+1))
		}
	}
	return m, errs
}

// Format writes material back in material notation.
func (m *Material) Format() string {
	var b strings.Builder
	if m.Comment != "" {
		for _, l := range strings.Split(strings.TrimRight(m.Comment, "\n"), "\n") {
			b.WriteString("# " + l + "\n")
		}
	}
	b.WriteString("Owner " + m.Owner)
	if m.Main {
		b.WriteString(" *")
	}
	b.WriteString("\n")
	ids := make([]int, 0, len(m.Sets))
	for id := range m.Sets {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		s, _ := catalog.SetByID(id)
		fmt.Fprintf(&b, "%d %s\n", m.Sets[id], s.Name)
	}
	for _, k := range m.Elements.Keys() {
		fmt.Fprintf(&b, "%d %s\n", m.Elements[k], k)
	}
	return b.String()
}
