# knikkerbaan

Check, simulate and explain [GraviTrax](https://www.ravensburger.com/gravitrax)
marble runs written in gravi notation.

knikkerbaan is a Go port of **gravi** by Wolfgang Friebel
([wofr06/marblerun](https://github.com/wofr06/marblerun)). It reads the same
notation, gives the same error messages, moves the marbles with the same rules,
writes the same building instructions and draws the same SVG pictures, all
checked against gravi's own output. On top of that it fixes a few bugs and adds
physical checks gravi does not do (see [DEVIATIONS.md](DEVIATIONS.md)).

*Knikkerbaan* is Dutch for marble run.

## Install

```sh
go install github.com/robinvdvleuten/knikkerbaan/cmd/knikkerbaan@latest
```

## Notation

A run is a text file. The first line is its name, then one line per position:
the position (row and column), the height tiles, the tile with its
orientation, and the rails leaving it:

```
Little run
22 4Ad sd oRd
42 2Xa sd
62 Za
```

`22 4Ad sd oRd` puts a launch pad (`A`) with orientation `d` on four large
height tiles at row 2, column 2, with a short rail (`s`) leaving in direction
`d` and a red marble (`oR`) ready to roll that way. `42 2Xa sd` is a junction
on two large height tiles, `62 Za` the landing. The notation is described in
gravi's manual,
[gravi_en.pdf](https://github.com/wofr06/marblerun/blob/main/doc/gravi_en.pdf)
and the [short reference](https://github.com/wofr06/marblerun/blob/main/doc/shortref.pdf).
`knikkerbaan elements` lists all symbols.

## Use

```sh
knikkerbaan check run.txt            # notation, marble paths and physical checks
knikkerbaan show run.txt             # building instructions
knikkerbaan -o run show run.txt      # ... and run_0.svg, run_1.svg, run.svg
knikkerbaan -m -o run show run.txt   # with moving marbles
knikkerbaan simulate run.txt         # where does every marble end?
knikkerbaan count run.txt            # elements needed and missing
```

Runs and owned material can be stored, like in gravi:

```sh
knikkerbaan add run.txt material.txt
knikkerbaan list                     # all stored runs; OK = enough material
knikkerbaan list OK,2x2              # runs you can build on 2x2 base plates
knikkerbaan show 3
```

A material file names the owner and what they have:

```
Owner Robin *
1 Starter Set
1 Trax
```

Without material one Starter Set is assumed.

## Checks

Besides gravi's own checks of the notation and the marble paths,
`knikkerbaan check` reports:

* rails a marble would have to roll up higher than it started;
* straight rails that run through a tile or a height stack;
* tiles with less room under a transparent level than in any of gravi's tested
  example runs;
* rails whose height difference is outside the range in gravi's rail table.

With `-v` it also shows the assumptions behind these checks.

## Packages

| Package | |
|---|---|
| `catalog` | elements, sets, tile rules and rails (generated from gravi) |
| `notation` | parse and check run notation |
| `sim` | move marbles through a run |
| `check` | physical checks |
| `inventory` | count needed and owned elements |
| `instructions` | building instructions |
| `draw` | SVG pictures with optional animation |
| `store` | keep runs and material in a directory |

## How it is tested

`testdata/runs` holds the example runs shipped with gravi and a few more;
`testdata/errors` holds the error cases from gravi's test suite. The files in
`testdata/golden` were produced by gravi itself, with the scripts in
`tools/ref` (`setup.sh` clones gravi at the tested commit, `regen.sh`
regenerates everything). `go test ./...` compares knikkerbaan with them:
parse results and messages, marble traces, instructions, element counts and
134 SVG pictures.

## License

GPL-3.0, like gravi. knikkerbaan is a derivative work of gravi,
Copyright (C) 2020-2025 Wolfgang Friebel. GraviTrax is a trademark of
Ravensburger.
