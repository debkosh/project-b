#!/bin/bash
B=~/PW_TOOLS/translate-spike/build-mac/app/bench; T=~/PW_TOOLS/translate-spike/bench; M=~/PW_TOOLS/translate-spike/models; R=~/PW_TOOLS/translate-spike/results; mkdir -p $R
for run in "ende en 2" "ende en 1" "deen de 1" "enhi en 1" "enhi en 2"; do
  set -- $run; f=$R/mac-$1-t$3-$(date +%H%M%S).txt
  (cd $M/$1 && $B config.yml $T/$2.txt $3 > $f 2>&1)
  echo "== $run: $(grep -v sample $f | tr '\n' ' ')"
done
grep sample_first $f | cut -c1-250
