#!/bin/bash
# Translate spike on emu-5600: push, run, clean. Throwaway.
A="$HOME/Library/Android/sdk/platform-tools/adb -s emulator-5600"
S=~/PW_TOOLS/translate-spike; R=$S/results; D=/data/local/tmp/trspike
$A shell getprop ro.product.cpu.abi; $A shell cat /proc/cpuinfo | grep -c processor
$A shell mkdir -p $D/ende $D/enhi
$A push -q $S/build-android/app/bench $D/bench
for m in ende enhi; do for f in $S/models/$m/*; do $A push -q "$f" $D/$m/; done; done
$A push -q $S/bench/en.txt $D/en.txt
$A shell chmod 755 $D/bench
for run in "ende 1" "ende 2" "ende 1" "enhi 1" "enhi 2"; do
  set -- $run; f=$R/emu-$1-t$2-$(date +%H%M%S).txt
  $A shell "cd $D/$1 && ../bench config.yml ../en.txt $2" > $f 2>&1
  echo "== $run: $(grep -v sample $f | tr '\n' ' ')"
done
grep sample_first $f | cut -c1-200
$A shell rm -rf "${D:?}"
$A shell ls /data/local/tmp
