package notation

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/robinvdvleuten/knikkerbaan/catalog"
	"github.com/robinvdvleuten/knikkerbaan/internal/perl"
)

var (
	reDigits      = regexp.MustCompile(`(\d+)`)
	reCondMarble  = regexp.MustCompile(`^(\d*[^o]*)o(.)`)
	reHasO        = regexp.MustCompile(`o`)
	reColorRotate = regexp.MustCompile(`^(.)(..)`)
)

// checkMarbles adds the default marbles of start tiles (A, M, N, P, xF, xS, ...)
// or checks the marbles given by the user (gravi's check_marbles).
// It returns the new item list.
func (p *parser) checkMarbles(tile string, dir int, detail Val, items []string) []string {
	hasMarbles := false
	for _, it := range items {
		if reMarbleItem.MatchString(it) {
			hasMarbles = true
		}
	}
	if hasMarbles {
		var expanded []string
		for _, it := range items {
			n := 1
			if loc := reDigits.FindStringSubmatchIndex(it); loc != nil {
				n, _ = strconv.Atoi(it[loc[2]:loc[3]])
				it = it[:loc[0]] + it[loc[1]:]
			}
			for ; n > 0; n-- {
				expanded = append(expanded, it)
			}
		}
		items = expanded
	}
	var m1 []catalog.Rule
	for _, r := range catalog.Rules[tile] {
		if strings.Contains(r.Cond().S, "o") {
			m1 = append(m1, r)
		}
	}
	colors := "RGBSA"
	var chk []string
	for _, r := range m1 {
		m := reCondMarble.FindStringSubmatch(r.Cond().S)
		if m == nil {
			continue
		}
		mNum, mDir := m[1], m[2]
		mNumN := 0
		mNumSet := false
		if len(mNum) > 1 { // xF: number of marbles depends on the detail
			parts := 0
			if detail.S != "" {
				parts = int(detail.S[0] - '0')
			}
			mNumN = perl.Int(mNum[:1]) * (parts - 1)
			mNumSet = true
		} else {
			res := r.Result()
			if !perl.True(res.S) {
				continue
			}
			re, err := regexp.Compile(res.S)
			if err != nil || !re.MatchString(r.Cond().S) {
				continue
			}
			if mNum != "" {
				mNumN, _ = strconv.Atoi(mNum)
				mNumSet = true
			}
		}
		rm := reColorRotate.FindStringSubmatch(colors)
		colors = rm[2] + rm[1] + colors[3:]
		mCol := "S"
		if len(m1) > 1 {
			mCol = rm[1]
		}
		dc := string(rune(97 + perl.Mod(perl.Int(mDir)+dir, 6)))
		numStr := ""
		if mNumSet && mNumN != 0 {
			numStr = strconv.Itoa(mNumN)
		}
		if hasMarbles {
			n := 1
			if mNumSet && mNumN != 0 {
				n = mNumN
			}
			for k := 0; k < n; k++ {
				chk = append(chk, "o"+mCol+dc)
			}
		} else {
			items = append(items, numStr+"o"+mCol+dc)
		}
	}
	if !hasMarbles {
		return items
	}
	if len(chk) == 0 {
		p.error("No marbles should be placed on the %1 tile", tile)
		var keep []string
		for _, it := range items {
			if !reMarbleItem.MatchString(it) {
				keep = append(keep, it)
			}
		}
		return keep
	}
	// indices of items containing an 'o', sorted longest first, then reverse lexical
	var idx []int
	for i, it := range items {
		if reHasO.MatchString(it) {
			idx = append(idx, i)
		}
	}
	sort.SliceStable(idx, func(a, b int) bool {
		x, y := items[idx[a]], items[idx[b]]
		if len(x) != len(y) {
			return len(x) > len(y)
		}
		return x > y
	})
	cur := items // writes go here until gravi replaces the array
	detached := false
	set := func(i int, s string) {
		if !detached {
			cur[i] = s
		}
	}
	colorRe := regexp.MustCompile("[" + colors + "]")
	for _, i := range idx {
		it := cur[i]
		color, cdir := "", ""
		s := strings.Replace(it, "o", "", 1)
		if perl.True(s) {
			if loc := colorRe.FindStringIndex(s); loc != nil {
				color = s[loc[0]:loc[1]]
				s = s[:loc[0]] + s[loc[1]:]
			}
		}
		if perl.True(s) {
			if loc := reDirChar.FindStringIndex(s); loc != nil {
				cdir = s[loc[0]:loc[1]]
				s = s[:loc[0]] + s[loc[1]:]
			}
		}
		if perl.True(s) {
			what := ""
			if color != "" && cdir == "" {
				what = " position"
			} else if cdir != "" && color == "" {
				what = " color"
			}
			p.error("Illegal%1 char %2 in %3 for marble on tile %4", what, s, it, tile)
			set(i, "")
			continue
		}
		if cdir != "" {
			var chk2 []string
			for _, c := range chk {
				if strings.Contains(c, cdir) {
					chk2 = append(chk2, c)
				}
			}
			if color == "" {
				color = "S"
				if len(chk2) > 0 && perl.True(chk2[0]) {
					if m := colorRe.FindString(chk2[0]); m != "" {
						color = m
					}
				}
				it = strings.Replace(it, "o", "o"+color, 1)
				set(i, it)
			}
			numdir := strconv.Itoa(int(cdir[0]) - 97 - dir)
			out := 0
			for _, r := range catalog.Rules[tile] {
				if r.DirOut().S == numdir {
					out++
				}
			}
			if len(chk2) == 0 {
				rules := catalog.Rules[tile]
				if out > 0 && len(rules) > 0 && rules[0].DirIn().S == "" {
					p.stdout = append(p.stdout, loc("marble %1 on tile %2 will be started later", it, tile))
				} else {
					p.error("marble on tile %1 cannot be in position %2 or too many marbles", tile, cdir)
				}
				continue
			}
			found := chk2[0]
			chk2 = chk2[1:]
			var rest []string
			for _, c := range chk {
				if c != found {
					rest = append(rest, c)
				}
			}
			chk = append(rest, chk2...)
		} else {
			nv := ""
			if len(chk) > 0 {
				nv = chk[0]
				chk = chk[1:]
				if color != "" {
					if loc := colorRe.FindStringIndex(nv); loc != nil {
						nv = nv[:loc[0]] + color + nv[loc[1]:]
					}
				}
			}
			set(i, nv)
			if nv == "" {
				p.error("too many marbles on tile %1")
				var nitems []string
				nitems = append(nitems, chk...)
				for _, x := range cur {
					if !reMarbleItem.MatchString(x) {
						nitems = append(nitems, x)
					}
				}
				items = nitems
				detached = true
			}
		}
	}
	if !detached {
		items = cur
	}
	var keep []string
	for _, it := range items {
		if perl.True(it) {
			keep = append(keep, it)
		}
	}
	return keep
}
