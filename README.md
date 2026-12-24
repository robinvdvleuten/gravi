# gravi (Go)

Check, simulate and explain [GraviTrax](https://www.ravensburger.com/gravitrax)
marble runs written in gravi notation.

This is a Go port of **gravi** by Wolfgang Friebel
([wofr06/marblerun](https://github.com/wofr06/marblerun)). It reads the same
notation, gives the same error messages, moves the marbles with the same rules,
writes the same building instructions and draws the same SVG pictures, all
checked against gravi's own output. On top of that it fixes a few bugs and adds
physical checks gravi does not do (see [DEVIATIONS.md](DEVIATIONS.md)).

The command is called `gravi` too, but it uses subcommands instead of
gravi's single letter options, and it works on files instead of a database.

## Install

```sh
go install github.com/robinvdvleuten/gravi/cmd/gravi@latest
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
`gravi elements` lists all symbols.

## Use

```sh
gravi check run.txt            # notation, marble paths and physical checks
gravi show run.txt             # building instructions
gravi -o run show run.txt      # ... and run_0.svg, run_1.svg, run.svg
gravi -m -o run show run.txt   # with moving marbles
gravi -o run.html steps run.txt  # building booklet in small steps
gravi simulate run.txt         # where does every marble end?
gravi count run.txt            # elements needed and missing
```

`steps` writes the building instructions as one HTML page: a parts list,
then numbered steps of at most four positions or rails, each with its parts, a
3D picture and gravi's top view. In both pictures the earlier steps are faded.
The 3D picture looks at the board from the front, shows the green and white
positions of the base plates, every height tile, and on each tile its grooves
and, for special tiles such as the launch pad, cannon, catcher and vortex, a
simple drawing of their green parts (other tiles get gravi's top view
drawing); tiles are hexagonal blocks there, like in the glTF scene. At
the foot of every new tower numbered badges tell how many large (gray) and
small (black) height tiles it has, and the parts list shows each part with an
icon: tiles as in the 3D picture, height tiles, levels, rails and marbles as
small drawings. Print the page from the browser for a paper booklet.

`gravi -o run.gltf gltf run.txt` writes a 3D scene (glTF 2.0) that Blender,
three.js and most model viewers open. Tiles and height stacks stand at their
real heights, transparent levels are see-through, and every marble's path is a
bar in its color. Tile shapes are simplified to hexagonal blocks, rails are
straight bars, and the tile size (4.7 cm across) is an estimate.
`examples/` has the scene of every example run next to its notation.

`count` compares with your material, given as a file:

```sh
gravi -material mine.txt count run.txt
```

```
Owner Robin *
1 Starter Set
1 Trax
```

Without material one Starter Set is assumed.

## Checks

Besides gravi's own checks of the notation and the marble paths,
`gravi check` reports:

* rails a marble would have to roll up higher than it started;
* straight rails that run through a tile, a height stack or the edge of a
  transparent level;
* tiles with less room under a transparent level than in any of gravi's tested
  example runs; a magnetic cannon needs 6 units for its arch;
* rails whose height difference is outside the range in gravi's rail table;
* marbles rolling from one tile onto the next one a unit lower: gravi allows
  it, but tiles next to each other must be equally high, with a rail where
  the height changes;
* marbles rolling more than 4 positions on one height (7 on their last
  stretch, 5 from the launch pad) before they drop: in a real run they stop
  halfway;
* a switch that a marble reaches from a catcher without rolling down a rail
  first: it comes out too slowly and may stop in the switch;
* splash sides that send a marble nowhere;
* a first bend after a magnetic cannon that is sharp or not higher than the
  cannon: the marble comes so fast that it flies out;
* a board with more empty base plates than plates with tiles: usually a typo
  in a position or a base plate line, which makes pictures and booklets huge;
* a tile in the last row of an even column: the base plates have only half a
  position there, so the tile hangs over the edge.

It also gives hints, which `-q` hides. These spots may well work, so try them
first when you build:

* two tiles in a row that neither Ravensburger's booklet plans nor the test
  runs in `testdata/built` combine this way;
* a first bend less than 6 units above a magnetic cannon: in Ravensburger's
  plans the marble climbs at least that much before it;
* short rails that bridge 5 units: the most they can, and in a real run one
  did not reach.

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
| `booklet` | building instructions as an HTML booklet of small steps |
| `scene` | a run as simple 3D shapes |
| `iso` | 3D pictures in SVG |
| `gltf` | 3D scene in glTF 2.0 |

## How it is tested

`testdata/runs` holds the example runs shipped with gravi and a few more;
`testdata/built` holds small runs that were built to measure how far marbles
roll, with the results; the checks are calibrated on them.
`testdata/errors` holds the error cases from gravi's test suite. The files in
`testdata/golden` were produced by gravi itself, with the scripts in
`tools/ref` (`setup.sh` clones gravi at the tested commit, `regen.sh`
regenerates everything). `go test ./...` compares this port with them:
parse results and messages, marble traces, instructions, element counts and
134 SVG pictures.

## License

GPL-3.0, like gravi. This port is a derivative work of gravi,
Copyright (C) 2020-2025 Wolfgang Friebel. GraviTrax is a trademark of
Ravensburger.
