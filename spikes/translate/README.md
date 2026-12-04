# Translate speed spike, 2026-12-05

Throwaway evidence for [docs/translate.md](../../docs/translate.md#the-spike-measured). Nothing
here is product code; the numbers are in the doc.

- `bench.cpp`: loads one Bergamot model and times the first sentence, the first 300 words, a
  2,000-word text, and the same as HTML, with peak memory.
- `patches.diff`: what today's compilers needed in browsermt/bergamot-translator (main of
  2024-05) and its submodules, with `bench` added to `app/CMakeLists.txt`.
- `build.sh`: the Mac and Android arm64 builds. Configured first with
  `cmake <src> -DCMAKE_POLICY_VERSION_MINIMUM=3.5 -DCMAKE_BUILD_TYPE=Release -DCOMPILE_TESTS=OFF
  -DCOMPILE_UNIT_TESTS=OFF -DSSPLIT_COMPILE_LIBRARY_ONLY=ON -DCMAKE_C_STANDARD=11`, and for
  Android also `-DCMAKE_TOOLCHAIN_FILE=<ndk>/build/cmake/android.toolchain.cmake
  -DANDROID_ABI=arm64-v8a -DANDROID_PLATFORM=android-29 -DBUILD_ARCH=armv8-a
  -DSSPLIT_USE_INTERNAL_PCRE2=ON -DUSE_MKL=OFF`.
- `macruns.sh`, `emuruns.sh`: the runs; `results/` their output.
- Models: Firefox's Remote Settings collection `translations-models-v2`, each direction's
  `model`, `vocab` and `lex` files, with a `config.yml` as Firefox's worker sets it
  (beam 1, `gemm-precision: int8shiftAlphaAll`, workspace 128).
