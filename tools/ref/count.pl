#!/usr/bin/perl
# Reference element counts: gravi's get_run_elements for a run.
use strict; use warnings;
use FindBin; use lib "$FindBin::Bin/work/lib";
use Game::MarbleRun::Store;
$ENV{LANG} = 'C';
my $s = Game::MarbleRun::Store->new(db => ':memory:', yes => 1);
{ local *STDOUT; open STDOUT, '>', '/dev/null'; local $SIG{__WARN__} = sub {}; $s->process_input(shift); }
my $n = $s->get_run_elements(1);
print "$_ $n->{$_}\n" for sort keys %$n;
