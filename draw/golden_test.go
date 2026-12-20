package draw_test

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/robinvdvleuten/knikkerbaan/draw"
	"github.com/robinvdvleuten/knikkerbaan/notation"
)

var reComment = regexp.MustCompile(`(?s)\n\t<!--.*?-->`)

// TestSVGMatchesGravi compares the SVG pictures with the hashes of gravi's
// output (testdata/golden/svg.sha256), ignoring the generator comment.
// File names are <run><m>[_<level>].svg where m=1 means animated.
func TestSVGMatchesGravi(t *testing.T) {
	f, err := os.Open("../testdata/golden/svg.sha256")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	want := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.Fields(sc.Text())
		want[parts[1]] = parts[0]
	}
	runs, _ := filepath.Glob("../testdata/runs/*")
	checked := 0
	for _, r := range runs {
		res, err := notation.ParseFile(r)
		if err != nil {
			t.Fatal(err)
		}
		if res.Run == nil {
			continue
		}
		base := filepath.Base(r)
		for _, motion := range []bool{false, true} {
			files, err := draw.Render(res.Run, draw.Options{Motion: motion})
			if err != nil {
				t.Fatal(err)
			}
			m := ""
			if motion {
				m = "1"
			}
			for _, file := range files {
				name := base + m + ".svg"
				if file.Level >= 0 {
					name = fmt.Sprintf("%s%s_%d.svg", base, m, file.Level)
				}
				h, ok := want[name]
				if !ok {
					continue // gravi crashed on this run
				}
				sum := sha256.Sum256([]byte(reComment.ReplaceAllString(file.SVG, "")))
				if hex.EncodeToString(sum[:]) != h {
					t.Errorf("%s differs from gravi", name)
				}
				checked++
			}
		}
	}
	if checked != len(want) {
		t.Errorf("checked %d pictures, expected %d", checked, len(want))
	}
}
