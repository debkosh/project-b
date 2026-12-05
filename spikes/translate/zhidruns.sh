#!/bin/bash
# Chinese and Indonesian on the Mac, one run at a time, 1 and 2 threads.
B=~/PW_TOOLS/translate-spike/build-mac/app/bench; T=~/PW_TOOLS/translate-spike/bench; M=~/PW_TOOLS/translate-spike/models; R=~/PW_TOOLS/translate-spike/results; mkdir -p "$R"
for run in "zhen zh 1" "zhen zh-view 1" "zhen zh-first 1" "zhen zh 2" "zhen-android zh 1" "zhen-android zh-view 1" "enzh en 1" "iden id 1" "iden id 2" "enid en 1"; do
  set -- $run; f=$R/mac-$1-$2-t$3-$(date +%H%M%S).txt
  (cd "$M/$1" && nice -n 10 "$B" config.yml "$T/$2.txt" "$3" > "$f" 2>&1)
  echo "== $run: $(grep -v sample "$f" | tr '\n' ' ')"
  grep sample_first "$f" | cut -c1-200
done
