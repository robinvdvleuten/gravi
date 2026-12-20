#!/usr/bin/perl
# Reference dumper: parse a run with gravi (in-memory DB) and print canonical rows.
use strict; use warnings;
use FindBin; use lib "$FindBin::Bin/work/lib";
use Game::MarbleRun::Store;
$ENV{LANG} = 'C';
my $file = shift;
my $g = Game::MarbleRun::Store->new(db => ':memory:', yes => 1);
my @w;
local $SIG{__WARN__} = sub { my $m = shift; return if $m =~ /uninitialized|isn't numeric|Odd number|redundant|Useless|Argument|substr outside/; push @w, "W: $m" };
my $warn;
{
	local *STDOUT; open STDOUT, '>', '/dev/null';
	eval { $warn = $g->process_input($file); };
}
print for @w;
print "DIE: $@" if $@;
my $dbh = $g->{dbh};
my $fmt = sub { join ' ', map { defined $_ ? $_ : '-' } @_ };
for my $r ($dbh->selectall_array('SELECT id,name,size_x,size_y,layers,marbles FROM run ORDER BY id')) {
	print "RUN ", $fmt->(@$r), "\n";
	my $id = $r->[0];
	print "T ", $fmt->(@$_), "\n" for $dbh->selectall_array("SELECT id,element,posx,posy,posz,detail,orient,level FROM run_tile WHERE run_id=$id ORDER BY id");
	print "R ", $fmt->(@$_), "\n" for $dbh->selectall_array("SELECT tile1_id,tile2_id,element,direction,detail FROM run_rail WHERE run_id=$id ORDER BY id");
	print "M ", $fmt->(@$_), "\n" for $dbh->selectall_array("SELECT tile_id,orient,color FROM run_marble WHERE run_id=$id ORDER BY rowid");
	print "X ", $fmt->(@$_), "\n" for $dbh->selectall_array("SELECT board_x,board_y FROM run_no_elements WHERE run_id=$id ORDER BY rowid");
}
print "ERRORS ", ($warn || 0), "\n";
