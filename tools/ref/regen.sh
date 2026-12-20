#!/bin/sh
# Regenerate testdata/golden from gravi (run setup.sh first).
set -e
REF="$(cd "$(dirname "$0")" && pwd)"
cd "$REF/../../testdata"
mkdir -p golden
for f in runs/* errors/*; do
	b=$(echo "$f" | tr / _)
	perl "$REF/dump.pl" "$f" > "golden/$b.dump" 2>&1
	perl "$REF/trace.pl" "$f" > "golden/$b.trace" 2>/dev/null
done
for f in runs/*; do
	b=$(echo "$f" | tr / _)
	perl "$REF/instr.pl" "$f" 2>/dev/null | grep -v '^Created ' > "golden/$b.instr"
	perl "$REF/count.pl" "$f" > "golden/$b.count" 2>/dev/null
done
# SVG pictures: only their hashes are kept (comment line stripped)
tmp=$(mktemp -d)
for f in runs/*; do
	b=$(basename "$f")
	perl "$REF/svg.pl" "$f" "$tmp/$b" > /dev/null 2>&1 || true
	perl "$REF/svg.pl" "$f" "$tmp/${b}1" 1 > /dev/null 2>&1 || true
done
for s in "$tmp"/*.svg; do
	h=$(perl -0pe 's/\n\t<!--.*?-->//s' "$s" | sha256sum | cut -d' ' -f1)
	echo "$h  $(basename "$s")"
done | sort -k2 > golden/svg.sha256
rm -rf "$tmp"
# the catalog tables are generated from the same source
perl "$REF/gencatalog.pl" > "$REF/../../catalog/tables_gen.go"
gofmt -w "$REF/../../catalog/tables_gen.go"
