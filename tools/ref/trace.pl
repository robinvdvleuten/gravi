#!/usr/bin/perl
# Reference marble trace: run gravi's move_marbles (debug build) and print per-marble events.
use strict; use warnings;
use FindBin; use lib "$FindBin::Bin/work/libdbg";
use Game::MarbleRun::Store;
use Game::MarbleRun::Draw;
$ENV{LANG} = 'C';
my $file = shift;
my $s = Game::MarbleRun::Store->new(db => ':memory:', yes => 1);
my @lines;
local $SIG{__WARN__} = sub { my $m = shift; push @lines, $m if $m =~ /stopped on tile/ };
{ local *STDOUT; open STDOUT, '>', '/dev/null'; $s->process_input($file); }
my $g = Game::MarbleRun::Draw->new(db => ':memory:', yes => 1, motion => 1);
$g->{dbh} = $s->{dbh};
my $out = '';
{ local *STDOUT; open STDOUT, '>', \$out; $g->do_run(1); }
for (split /\n/, $out) {
	push @lines, "$_\n" if /^\d+: (to |start marble|marble path finished|no connection)/;
}
my %by;
for (@lines) {
	if (/^(\d+): (.*)/s) { push @{$by{$1}}, $2 }
	elsif (/Marble (\d+) color \S+ stopped on tile (\S+) position (\S+) (\S+)/) { push @{$by{$1}}, "STOP $2 $3 $4\n" }
}
for my $id (sort {$a <=> $b} keys %by) { print "$id: $_" for @{$by{$id}} }
