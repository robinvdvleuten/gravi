#!/usr/bin/perl
# Reference build instructions: gravi's display_run text output (no SVG on disk).
use strict; use warnings;
use FindBin; use lib "$FindBin::Bin/work/lib";
use Game::MarbleRun::Store;
use Game::MarbleRun::Draw;
$ENV{LANG} = 'C';
my ($file, $verbose) = @ARGV;
my $s = Game::MarbleRun::Store->new(db => ':memory:', yes => 1);
{ local *STDOUT; open STDOUT, '>', '/dev/null'; local $SIG{__WARN__} = sub {}; $s->process_input($file); }
my $g = Game::MarbleRun::Draw->new(db => ':memory:', yes => 1, outputfile => '/tmp/instr_ref', verbose => $verbose ? 1 : 0);
$g->{dbh} = $s->{dbh};
local $SIG{__WARN__} = sub { my $m = shift; print STDERR $m unless $m =~ /uninitialized|isn't numeric|Odd number|substr|Argument/ };
srand(1);
eval { $g->display_run(1, undef) };
print "DIE: $@" if $@;
