// Package perl provides helpers that reproduce Perl scalar semantics,
// so the port behaves exactly like gravi where it matters.
package perl

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var numPrefix = regexp.MustCompile(`^\s*[+-]?(\d+\.?\d*([eE][+-]?\d+)?|\.\d+([eE][+-]?\d+)?)`)

// Num converts a string to a number the way Perl does (leading numeric part, else 0).
func Num(s string) float64 {
	m := numPrefix.FindString(s)
	if m == "" {
		return 0
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(m), 64)
	if err != nil {
		return 0
	}
	return f
}

// Int converts like Num and truncates toward zero.
func Int(s string) int { return int(Num(s)) }

// Mod is Perl's % for a positive right operand (result is never negative).
func Mod(a, b int) int {
	m := a % b
	if m < 0 {
		m += b
	}
	return m
}

// FmtNum formats a number like Perl's default stringification (%.15g).
func FmtNum(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatInt(int64(f), 10)
	}
	s := strconv.FormatFloat(f, 'g', 15, 64)
	if strings.Contains(s, "e") {
		// Perl writes 1e+20 and 1e-05; Go writes 1e+20 and 1e-05 too.
		return s
	}
	return s
}

// True reports Perl truthiness of a string ("" and "0" are false).
func True(s string) bool { return s != "" && s != "0" }
