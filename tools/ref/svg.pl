#!/usr/bin/perl
# Reference SVG output: gravi's display_run writing level SVGs (optionally animated).
use strict; use warnings;
use FindBin; use lib "$FindBin::Bin/work/lib";
use Game::MarbleRun::Store;
use Game::MarbleRun::Draw;
$ENV{LANG} = 'C';
my ($file, $out, $motion) = @ARGV;
my $s = Game::MarbleRun::Store->new(db => ':memory:', yes => 1);
{ local *STDOUT; open STDOUT, '>', '/dev/null'; local $SIG{__WARN__} = sub {}; $s->process_input($file); }
my $g = Game::MarbleRun::Draw->new(db => ':memory:', yes => 1, outputfile => $out, motion => $motion ? 1 : 0, quiet => 1);
$g->{dbh} = $s->{dbh};
local $SIG{__WARN__} = sub {};
{ local *STDOUT; open STDOUT, ">", "/dev/null"; eval { $g->display_run(1, undef) }; }
print "DIE: $@" if $@;
