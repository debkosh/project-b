// libpbtranslate: page translation on the device (docs/translate.md). Mozilla's Bergamot
// engine with Firefox's models, and CLD2 for a page's language, behind a plain C interface
// that only core (core/translate/native) calls. Strings in and out are UTF-8; every string
// it returns is freed with pbtr_free.
#ifndef PBTRANSLATE_H_
#define PBTRANSLATE_H_

#include <stddef.h>

// The library's own code is built with hidden symbols; these five are its interface.
#define PBTR_EXPORT __attribute__((visibility("default")))

#ifdef __cplusplus
extern "C" {
#endif

typedef struct PBTranslator PBTranslator;

// The language of a page's text, as CLD2 names it ("ja", "zh", "zh-Hant"), given the
// language the page declares ("" for none); "" when it can't tell reliably.
PBTR_EXPORT char* pbtr_detect(const char* text, size_t len, const char* declared);

// Loads one direction's models from their folder: a model.*.bin, a shortlist lex.*.bin, and
// a vocab.*.spm or a srcvocab and trgvocab. NULL when they don't load; *error then says why,
// to be freed with pbtr_free.
PBTR_EXPORT PBTranslator* pbtr_open(const char* model_dir, char** error);

// Translates n blocks, each a block's text or, with html, its inner HTML, whose tags come
// back around the words they were around. Blocks the caller's thread while it works; one
// call at a time per translator. Returns a JSON array of n strings, or NULL on a failure,
// with *error saying why.
PBTR_EXPORT char* pbtr_translate(PBTranslator* t, const char* const* blocks, size_t n, int html, char** error);

PBTR_EXPORT void pbtr_close(PBTranslator* t);
PBTR_EXPORT void pbtr_free(char* s);

#ifdef __cplusplus
}
#endif

#endif  // PBTRANSLATE_H_
