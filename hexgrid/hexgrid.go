// Package hexgrid implements gravi's hexagonal board coordinates.
//
// Positions are (x, y) = (column, row). Odd columns sit half a tile higher
// than even columns. Directions 0..5 are a..f: ↑ ↗ ↘ ↓ ↙ ↖.
package hexgrid

import (
	"fmt"
	"strconv"

	"github.com/robinvdvleuten/gravi/internal/perl"
)

// ToPosition returns the position len steps from (x1, y1) in direction dir.
func ToPosition(x1, y1, dir, length int) (int, int) {
	x2, y2 := x1, y1
	if length == 0 {
		return x2, y2
	}
	dir = perl.Mod(dir, 6)
	signY := 1
	if (dir+1)%6 < 3 {
		signY = -1
	}
	if dir%3 == 0 {
		y2 += signY * length
	} else {
		if dir < 3 {
			x2 += length
		} else {
			x2 -= length
		}
		inc := 0
		if 2*perl.Mod(x1, 2)-1+signY == 0 {
			inc = 1
		}
		y2 += signY * perlIntDiv(length+inc, 2)
	}
	return x2, y2
}

// perlIntDiv is Perl's int(a/b): division truncated toward zero.
func perlIntDiv(a, b int) int { return a / b }

// FindDir returns the direction from (x1,y1) to the adjacent (x2,y2), or -1.
func FindDir(x1, y1, x2, y2 int) int {
	for d := 0; d < 6; d++ {
		x, y := ToPosition(x1, y1, d, 1)
		if x == x2 && y == y2 {
			return d
		}
	}
	return -1
}

// Chr returns the single coordinate character used in absolute notation.
func Chr(v int) string {
	if v > 9 {
		return string(rune(87 + v))
	}
	return strconv.Itoa(v)
}

// Num2Pos formats a position like gravi's num2pos. With plain it omits the words.
func Num2Pos(x, y int, relative, plain bool) string {
	if !relative && x < 36 && y < 36 {
		if plain {
			return Chr(y) + Chr(x)
		}
		return "pos " + Chr(y) + Chr(x)
	}
	bx := (x + 5) / 6
	px := perl.Mod(x-1, 6) + 1
	by := (y + 4) / 5
	py := perl.Mod(y-1, 5) + 1
	if plain {
		return fmt.Sprintf("%d,%d %d%d", by, bx, px, py)
	}
	return fmt.Sprintf("plane %d,%d pos %d%d", by, bx, py, px)
}

// Footprint returns the positions within radius steps of (x, y), such as the
// positions covered by a transparent level centered there.
func Footprint(x, y, radius int) map[[2]int]bool {
	seen := map[[2]int]bool{{x, y}: true}
	front := [][2]int{{x, y}}
	for r := 0; r < radius; r++ {
		var next [][2]int
		for _, p := range front {
			for d := 0; d < 6; d++ {
				nx, ny := ToPosition(p[0], p[1], d, 1)
				q := [2]int{nx, ny}
				if !seen[q] {
					seen[q] = true
					next = append(next, q)
				}
			}
		}
		front = next
	}
	return seen
}
