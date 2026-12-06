# libpbtranslate (pbtranslate.h), built inside Bergamot's own CMake build, which takes this
# folder as a subdirectory (patches/bergamot.diff): Bergamot's targets are then
# ours to link. engine/build_go.py runs it (build_pbtranslate), with the sources of
# sources.json. CLD2's are compiled here, its full set of 160 languages.
set(CLD2 ${PBTR_CLD2}/internal)
add_library(pbtr_cld2 STATIC
  ${CLD2}/cldutil.cc ${CLD2}/cldutil_shared.cc ${CLD2}/compact_lang_det.cc
  ${CLD2}/compact_lang_det_hint_code.cc ${CLD2}/compact_lang_det_impl.cc ${CLD2}/debug.cc
  ${CLD2}/fixunicodevalue.cc ${CLD2}/generated_entities.cc ${CLD2}/generated_language.cc
  ${CLD2}/generated_ulscript.cc ${CLD2}/getonescriptspan.cc ${CLD2}/lang_script.cc
  ${CLD2}/offsetmap.cc ${CLD2}/scoreonescriptspan.cc ${CLD2}/tote.cc ${CLD2}/utf8statetable.cc
  ${CLD2}/cld_generated_cjk_uni_prop_80.cc ${CLD2}/cld2_generated_cjk_compatible.cc
  ${CLD2}/cld_generated_cjk_delta_bi_32.cc ${CLD2}/generated_distinct_bi_0.cc
  ${CLD2}/cld2_generated_quad0122.cc ${CLD2}/cld2_generated_deltaocta0122.cc
  ${CLD2}/cld2_generated_distinctocta0122.cc ${CLD2}/cld_generated_score_quad_octa_0122.cc)
target_include_directories(pbtr_cld2 PUBLIC ${PBTR_CLD2}/public)
# CLD2's 2015 code narrows constants and leaves variables unused.
target_compile_options(pbtr_cld2 PRIVATE -w -Wno-c++11-narrowing)
set_target_properties(pbtr_cld2 PROPERTIES POSITION_INDEPENDENT_CODE ON)

add_library(pbtranslate SHARED ${CMAKE_CURRENT_LIST_DIR}/pbtranslate.cpp)
target_link_libraries(pbtranslate PRIVATE bergamot-translator pbtr_cld2)
# Only pbtr_* leave the library, so its C++ runtime and Bergamot's stay apart from Chromium's
# libc++. That runtime is the system's: the Mac's libc++, Linux's shared libstdc++.so.6
# (Chromium's sysroot has no static one, and every desktop and the Flatpak runtime have it),
# and on Android the NDK's libc++, linked in by engine/build_go.py.
set_target_properties(pbtranslate PROPERTIES CXX_VISIBILITY_PRESET hidden VISIBILITY_INLINES_HIDDEN ON)
if(APPLE)
  target_link_options(pbtranslate PRIVATE "-Wl,-exported_symbols_list,${CMAKE_CURRENT_LIST_DIR}/exports.txt"
    "-Wl,-install_name,@rpath/libpbtranslate.dylib")
else()
  target_link_options(pbtranslate PRIVATE "-Wl,--version-script=${CMAKE_CURRENT_LIST_DIR}/exports.map"
    "-Wl,-soname,libpbtranslate.so")
endif()
