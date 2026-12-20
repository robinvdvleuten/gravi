#!/bin/sh
# Set up the gravi reference used to produce testdata/golden.
# Needs perl with DBI, DBD::SQLite and SVG (Debian: libdbd-sqlite3-perl libsvg-perl).
set -e
cd "$(dirname "$0")"
COMMIT=f81c1282106b7ea5178a697539275e29448c781c
rm -rf work && mkdir work
git clone -q https://github.com/wofr06/marblerun work/marblerun
git -C work/marblerun checkout -q $COMMIT
cp -r work/marblerun/lib work/lib
# fixes for gravi's nondeterminism (Perl hash order, rand), see DEVIATIONS.md
patch -s -d work -p1 < gravi-reference.patch
# a copy with debug output in the marble simulation, for trace.pl
cp -r work/lib work/libdbg
sed -i 's/^my \$dbg = 0;/my $dbg = 1;/' work/libdbg/Game/MarbleRun/Draw.pm
echo "reference ready in $(pwd)/work"
