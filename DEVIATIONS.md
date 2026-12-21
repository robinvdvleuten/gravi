# Differences from gravi

This is a Go port of [gravi](https://github.com/wofr06/marblerun) (Game::MarbleRun,
version 1.22, commit `f81c128`). Parsing, error messages, the marble simulation,
the building instructions and the SVG pictures are compared line by line (and
byte by byte for SVG) with gravi's own output; see `golden_test.go`,
`draw/golden_test.go` and `tools/ref`.

Where gravi's output depends on chance (Perl hash order or `rand`), the
reference is made deterministic with `tools/ref/gravi-reference.patch`, and
the port does the same. Everything else below is a deliberate difference.

## Bugs fixed

| Area | gravi | Go port |
|------|-------|-------------|
| Counting material | `check_num_elements` computes `$needed->{1} \|\| 0 - $owned->{1}` (and the same for pillars), which is parsed as `$needed->{1} \|\| (0 - $owned->{1})`. A shortage of small height tiles or pillars can disappear. | Shortages are computed correctly (`inventory.Compare`). |
| Self made height tiles | A self made tile of *n* units counts as *n − 2* large tiles. | Counts as *n* large tiles, the same as the notation uses. |
| Walls between stacked pillars | Every pillar of the stack matches, Perl's hash order decides which one is used, so the result changes from run to run. | The pillar at the height of the pillar the wall starts from. |
| Height of a transparent level | When several heights are equally common below a level, hash order decides. | The highest one. |
| Duplicate SVG ids | Two switches whose position and height concatenate to the same id (for example in `t_vertical_c`) abort the drawing: `ID already exists in document`. | The second id gets a suffix; the picture is written. |

## Chance removed

| Area | gravi | Go port |
|------|-------|-------------|
| Marbles that do not move | Drawn in hash order. | Drawn in order of tile id. |
| Switch without a given state | The lever is drawn at a random side. | The lever is drawn in the middle. |

## Other differences

* No database: runs are read from their files, and material from a file given
  with `-material`. So gravi's storing, listing, exporting and deleting of runs
  (`-a`, `-x`, `-d`, the run list) are not ported, and with them two gravi bugs
  disappear: `-x` writes vertical runs back in a form that cannot be read
  again, and the list criterion `OK` is documented but not implemented.
* Commands instead of single letter options: `check`, `show`, `simulate`,
  `count`, `elements`, `sets`.
* Messages are in English only; gravi also speaks German and some French.
* The SVG size is fixed at gravi's default (800 × 600 pixels); gravi asks
  `xdpyinfo` for the screen size.
* The last comment in each SVG names this port instead of Perl's SVG module.
* `count` also reports the number of base plates the run covers.
* Not ported: the orientation chart (`orientations`) used for gravi's manual,
  and Windows code page handling.

## Additions

`check` and `gravi check` look at things gravi does not:

* **Uphill rails.** A marble that starts on a launch pad (or rolls out of a
  catcher) cannot end up higher than where it started. Higher is an error;
  a smaller climb is reported as needing speed.
* **Rails through tiles.** A straight rail must not pass through a tile or a
  height stack at the positions it spans (tunnel pillars excepted).
* **Room under transparent levels.** A tile below a level needs at least as
  much room as in the tightest of gravi's tested example runs: 5 height units
  for tiles, 4 for catchers.
* **Rail heights.** The height difference of every rail is compared with the
  range in gravi's rail table (gravi only does this when a rail end is ambiguous).

The dimensions behind these checks are listed in `check.Assumptions`. They are
chosen so that none of the runs from the Ravensburger construction booklet
raises a warning (`check/check_test.go`).

`gravi gltf` writes a 3D scene of a run (glTF 2.0); gravi has no 3D output.
`gravi steps` writes the instructions as an HTML booklet of small steps, with
a 3D picture for every step; gravi only draws top views. For it,
`instructions.Write` now makes the drawing calls of a text line before it
writes that line; the text and the pictures are unchanged.

## Kept on purpose

These look odd but are gravi's behavior, so results stay identical:

* A switch changes state while its rules are tried, before the direction is
  checked (`next_dir`).
* The magnetic cannon fires once: the arriving marble stays on the cannon.
  This is also what the real cannon does.
* After a group of balcony tiles, the next tile is printed once more in the
  second pass of the instructions.
* `translate` writes known words in a fixed case, so "Track A" becomes "track A".
* A finish line takes the id of its rail, which can collide with a tile id in
  the instructions.
