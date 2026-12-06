// libpbtranslate (pbtranslate.h): Bergamot and CLD2 behind a plain C interface.
#include "pbtranslate.h"

#include <dirent.h>

#include <cstdlib>
#include <cstring>
#include <exception>
#include <memory>
#include <string>
#include <vector>

#include "compact_lang_det.h"
#include "encodings.h"
#include "translator/parser.h"
#include "translator/response.h"
#include "translator/response_options.h"
#include "translator/service.h"

using marian::bergamot::BlockingService;
using marian::bergamot::Response;
using marian::bergamot::ResponseOptions;
using marian::bergamot::TranslationModel;

struct PBTranslator {
  std::unique_ptr<BlockingService> service;
  std::shared_ptr<TranslationModel> model;
};

namespace {

char* Copy(const std::string& s) {
  char* out = static_cast<char*>(std::malloc(s.size() + 1));
  if (out) std::memcpy(out, s.c_str(), s.size() + 1);
  return out;
}

void SetError(char** error, const std::string& why) {
  if (error) *error = Copy(why);
}

// A JSON string of s, which is UTF-8.
void AppendJSON(std::string& out, const std::string& s) {
  static const char kHex[] = "0123456789abcdef";
  out += '"';
  for (unsigned char c : s) {
    switch (c) {
      case '"': out += "\\\""; break;
      case '\\': out += "\\\\"; break;
      case '\n': out += "\\n"; break;
      case '\r': out += "\\r"; break;
      case '\t': out += "\\t"; break;
      default:
        if (c < 0x20) {
          out += "\\u00";
          out += kHex[c >> 4];
          out += kHex[c & 15];
        } else {
          out += static_cast<char>(c);
        }
    }
  }
  out += '"';
}

bool StartsEnds(const std::string& s, const char* start, const char* end) {
  size_t a = std::strlen(start), b = std::strlen(end);
  return s.size() >= a + b && s.compare(0, a, start) == 0 && s.compare(s.size() - b, b, end) == 0;
}

// The engine's options for the models in dir, as Firefox sets them: greedy search, 8-bit
// maths, a 128 MB working area.
std::string Config(const std::string& dir, std::string& why) {
  std::string model, lex, vocab, src, trg;
  DIR* d = opendir(dir.c_str());
  if (!d) {
    why = "can't read " + dir;
    return "";
  }
  while (dirent* e = readdir(d)) {
    std::string n = e->d_name;
    std::string p = dir + "/" + n;
    if (StartsEnds(n, "model.", ".bin")) model = p;
    else if (StartsEnds(n, "lex.", ".bin")) lex = p;
    else if (StartsEnds(n, "vocab.", ".spm")) vocab = p;
    else if (StartsEnds(n, "srcvocab.", ".spm")) src = p;
    else if (StartsEnds(n, "trgvocab.", ".spm")) trg = p;
  }
  closedir(d);
  if (vocab.size()) src = trg = vocab;
  if (model.empty() || lex.empty() || src.empty() || trg.empty()) {
    why = "the models in " + dir + " aren't all there";
    return "";
  }
  return "models: [\"" + model + "\"]\n"
         "vocabs: [\"" + src + "\", \"" + trg + "\"]\n"
         "shortlist: [\"" + lex + "\", false]\n"
         "beam-size: 1\n"
         "normalize: 1.0\n"
         "word-penalty: 0\n"
         "gemm-precision: int8shiftAlphaAll\n"
         "skip-cost: true\n"
         "alignment: soft\n"
         "quiet: true\n"
         "quiet-translation: true\n"
         "max-length-break: 128\n"
         "mini-batch-words: 1024\n"
         "workspace: 128\n"
         "max-length-factor: 2.0\n";
}

}  // namespace

extern "C" {

char* pbtr_detect(const char* text, size_t len, const char* declared) {
  CLD2::CLDHints hints = {declared && *declared ? declared : nullptr, nullptr, CLD2::UNKNOWN_ENCODING,
                          CLD2::UNKNOWN_LANGUAGE};
  CLD2::Language languages[3];
  int percents[3];
  double scores[3];
  int bytes = 0;
  bool reliable = false;
  CLD2::Language lang = CLD2::ExtDetectLanguageSummary(text, static_cast<int>(len), /*is_plain_text=*/true, &hints,
                                                      /*flags=*/0, languages, percents, scores, nullptr, &bytes,
                                                      &reliable);
  if (!reliable || lang == CLD2::UNKNOWN_LANGUAGE) return Copy("");
  return Copy(CLD2::LanguageCode(lang));
}

PBTranslator* pbtr_open(const char* model_dir, char** error) {
  try {
    std::string why;
    std::string config = Config(model_dir, why);
    if (config.empty()) {
      SetError(error, why);
      return nullptr;
    }
    auto options = marian::bergamot::parseOptionsFromString(config, /*validate=*/false);
    auto t = std::make_unique<PBTranslator>();
    BlockingService::Config sc;
    sc.cacheSize = 0;
    t->service = std::make_unique<BlockingService>(sc);
    t->model = std::make_shared<TranslationModel>(options);
    return t.release();
  } catch (const std::exception& e) {
    SetError(error, e.what());
  } catch (...) {
    SetError(error, "the models didn't load");
  }
  return nullptr;
}

char* pbtr_translate(PBTranslator* t, const char* const* blocks, size_t n, int html, char** error) {
  try {
    std::vector<std::string> sources(blocks, blocks + n);
    ResponseOptions o;
    o.HTML = html != 0;
    std::vector<ResponseOptions> options(n, o);
    std::vector<Response> got = t->service->translateMultiple(t->model, std::move(sources), options);
    std::string out = "[";
    for (size_t i = 0; i < got.size(); i++) {
      if (i) out += ',';
      AppendJSON(out, got[i].target.text);
    }
    out += ']';
    return Copy(out);
  } catch (const std::exception& e) {
    SetError(error, e.what());
  } catch (...) {
    SetError(error, "the translation failed");
  }
  return nullptr;
}

void pbtr_close(PBTranslator* t) { delete t; }

void pbtr_free(char* s) { std::free(s); }

}  // extern "C"
