package knikkerbaan_test

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/robinvdvleuten/knikkerbaan/instructions"
	"github.com/robinvdvleuten/knikkerbaan/internal/dump"
	"github.com/robinvdvleuten/knikkerbaan/inventory"
	"github.com/robinvdvleuten/knikkerbaan/notation"
	"github.com/robinvdvleuten/knikkerbaan/sim"
)

// The golden files in testdata/golden were produced by gravi itself (with the
// fixes listed in DEVIATIONS.md) using the scripts in tools/ref.
func corpus(t *testing.T) []string {
	var files []string
	for _, d := range []string{"runs", "errors"} {
		m, err := filepath.Glob(filepath.Join("testdata", d, "*"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	if len(files) == 0 {
		t.Fatal("no test data")
	}
	return files
}

func golden(t *testing.T, file, ext string) (string, bool) {
	name := strings.ReplaceAll(strings.TrimPrefix(file, "testdata/"), "/", "_")
	b, err := os.ReadFile(filepath.Join("testdata", "golden", name+"."+ext))
	if err != nil {
		return "", false
	}
	return string(b), true
}

func parse(t *testing.T, file string) *notation.Result {
	// messages contain the file name as given to gravi (relative to testdata)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return notation.Parse(string(b), strings.TrimPrefix(file, "testdata/"))
}

func TestParseMatchesGravi(t *testing.T) {
	for _, f := range corpus(t) {
		want, ok := golden(t, f, "dump")
		if !ok {
			continue
		}
		var buf bytes.Buffer
		dump.Run(&buf, parse(t, f))
		if buf.String() != want {
			t.Errorf("%s: parse result differs from gravi\n--- gravi\n%s--- knikkerbaan\n%s", f, want, buf.String())
		}
	}
}

func TestSimulationMatchesGravi(t *testing.T) {
	for _, f := range corpus(t) {
		want, ok := golden(t, f, "trace")
		if !ok {
			continue
		}
		res := parse(t, f)
		got := ""
		if res.Run != nil && res.Died == "" {
			s := sim.New(res.Run)
			s.Run()
			for _, l := range s.Trace() {
				got += l + "\n"
			}
		}
		if got != want {
			t.Errorf("%s: marble trace differs from gravi\n--- gravi\n%s--- knikkerbaan\n%s", f, want, got)
		}
	}
}

func TestInstructionsMatchGravi(t *testing.T) {
	for _, f := range corpus(t) {
		want, ok := golden(t, f, "instr")
		if !ok {
			continue
		}
		res := parse(t, f)
		var buf bytes.Buffer
		if err := instructions.Write(&buf, res.Run, instructions.Options{}); err != nil {
			t.Fatal(err)
		}
		got := buf.String()
		// gravi crashed while drawing some runs; compare the text up to that point
		if i := strings.Index(want, "DIE: "); i >= 0 {
			want = want[:i]
			n := strings.Count(want, "\n")
			got = strings.Join(strings.SplitAfter(got, "\n")[:n], "")
		}
		if got != want {
			t.Errorf("%s: instructions differ from gravi\n--- gravi\n%s--- knikkerbaan\n%s", f, want, got)
		}
	}
}

func TestCountsMatchGravi(t *testing.T) {
	re := regexp.MustCompile(`(?m)^(\S+) (\d+)$`)
	for _, f := range corpus(t) {
		want, ok := golden(t, f, "count")
		if !ok {
			continue
		}
		res := parse(t, f)
		n := inventory.Needed(res.Run)
		got := ""
		for _, k := range n.Keys() {
			got += k + " " + itoa(n[k]) + "\n"
		}
		_ = re
		if got != want {
			t.Errorf("%s: counts differ from gravi\n--- gravi\n%s--- knikkerbaan\n%s", f, want, got)
		}
	}
}

func itoa(i int) string { return strconv.Itoa(i) }
