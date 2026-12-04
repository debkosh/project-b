#!/bin/bash
# Translate spike: builds the bench for the Mac and Android arm64. Throwaway.
S=~/PW_TOOLS/translate-spike
J=${J:-24}
export CMAKE_POLICY_VERSION_MINIMUM=3.5
for d in build-mac build-android; do
  echo "== $d $(date +%T)"
  cd "$S/$d" && cmake . > reconf.log 2>&1
  nice -n 19 make -k -j"$J" bench > make.log 2>&1
  echo "make exit $?"
  grep -E "error:|CMake Error" make.log | sort -u | head -20
  echo "== $d done $(date +%T)"
done
ls -la "$S/build-mac/app/bench" "$S/build-android/app/bench"
