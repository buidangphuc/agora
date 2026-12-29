#!/usr/bin/env bash
exec perl -MFcntl=:flock -e '
  my @slots = map { $_ == 1 ? "/tmp/agora-build.flock" : "/tmp/agora-build.$_.flock" } 1 .. 4;
  my @need = (0, 30, 42, 52);
  my $held;
  until ($held) {
    my $max = 2;
    if (open(my $c, "<", "$ENV{HOME}/.cache/agora-env/build-slots")) { my $n = <$c>; $max = $1 if defined $n && $n =~ /^([1-4])/; }
    for my $i (0 .. $max - 1) {
      if ($i > 0) {
        my ($free) = `memory_pressure` =~ /free percentage: (\d+)%/;
        next if !defined $free || $free < $need[$i];
      }
      open(my $f, ">>", $slots[$i]) or die "lock: $!";
      if (flock($f, LOCK_EX | LOCK_NB)) { $held = $f; last; }
    }
    sleep 2 unless $held;
  }
  my $rc = system { $ARGV[0] } @ARGV;
  exit 127 if $rc == -1;
  exit(($rc & 127) ? 128 + ($rc & 127) : $rc >> 8);
' "$@"
