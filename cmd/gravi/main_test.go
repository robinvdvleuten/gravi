package main

import (
	"bytes"
	"strings"
	"testing"
)

// A file that cannot be read must not stop the check of the files after it.
func TestCheckGoesOnAfterMissingFile(t *testing.T) {
	var out, errOut bytes.Buffer
	err := run([]string{"check", "no-such-run.txt", "../../examples/little-run.txt"}, strings.NewReader(""), &out, &errOut)
	if err == nil || !strings.Contains(err.Error(), "1 of 2 runs") {
		t.Errorf("error %v, want 1 of 2 runs with problems", err)
	}
	if !strings.Contains(out.String(), "OK") {
		t.Errorf("little-run was not checked:\n%s", out.String())
	}
}
