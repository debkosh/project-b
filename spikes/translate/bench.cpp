// Translate spike: times one Bergamot model on one text. Throwaway evidence.
// bench <config.yml> <input.txt> <threads>
#include <sys/resource.h>
#include <chrono>
#include <fstream>
#include <future>
#include <iostream>
#include <sstream>
#include "translator/parser.h"
#include "translator/response.h"
#include "translator/response_options.h"
#include "translator/service.h"

using namespace marian::bergamot;
using Clock = std::chrono::steady_clock;
static double ms(Clock::time_point a) { return std::chrono::duration<double, std::milli>(Clock::now() - a).count(); }
static long rssMB() {
  struct rusage u; getrusage(RUSAGE_SELF, &u);
#ifdef __APPLE__
  return u.ru_maxrss / (1024 * 1024);
#else
  return u.ru_maxrss / 1024;
#endif
}
static size_t words(const std::string &s) { std::istringstream i(s); std::string w; size_t n = 0; while (i >> w) n++; return n; }
static std::string firstWords(const std::string &s, size_t n) {
  std::istringstream i(s); std::string w, out; size_t k = 0;
  while (k < n && i >> w) { out += (k ? " " : "") + w; k++; }
  return out;
}

static std::string run(AsyncService &svc, std::shared_ptr<TranslationModel> m, std::string text, bool html) {
  std::promise<Response> p; auto f = p.get_future();
  ResponseOptions o; o.HTML = html;
  svc.translate(m, std::move(text), [&p](Response &&r) { p.set_value(std::move(r)); }, o);
  return f.get().target.text;
}

int main(int argc, char **argv) {
  if (argc < 4) { std::cerr << "bench <config.yml> <input.txt> <threads>\n"; return 2; }
  std::ifstream in(argv[2]); std::stringstream ss; ss << in.rdbuf(); std::string text = ss.str();
  size_t threads = std::stoul(argv[3]);
  AsyncService::Config sc; sc.numWorkers = threads; sc.cacheSize = 0;
  AsyncService svc(sc);
  auto t = Clock::now();
  auto opts = parseOptionsFromFilePath(argv[1]);
  auto model = svc.createCompatibleModel(opts);
  // The model loads lazily: a one-word call finishes loading it.
  run(svc, model, "Hello.", false);
  double load = ms(t);
  long rssLoaded = rssMB();

  std::string first = text.substr(0, text.find('.') + 1);
  t = Clock::now(); auto outFirst = run(svc, model, first, false); double tFirst = ms(t);

  std::string view = firstWords(text, 300);
  t = Clock::now(); run(svc, model, view, false); double tView = ms(t);

  t = Clock::now(); auto outAll = run(svc, model, text, false); double tAll = ms(t);

  // The same text as HTML: each paragraph a <p>, with a link in it, as a page's blocks are.
  std::string html; std::istringstream lines(text); std::string line;
  while (std::getline(lines, line)) if (!line.empty()) {
    auto sp = line.find(' ', line.size() / 2);
    if (sp != std::string::npos) line = line.substr(0, sp) + " <a href=\"#x\">" + line.substr(sp + 1, 12) + "</a>" + line.substr(std::min(line.size(), sp + 13));
    html += "<p>" + line + "</p>\n";
  }
  t = Clock::now(); auto outHtml = run(svc, model, html, true); double tHtml = ms(t);

  size_t n = words(text);
  std::cout << "threads " << threads << "\n"
            << "load_ms " << load << "\n"
            << "rss_after_load_MB " << rssLoaded << "\n"
            << "first_sentence_words " << words(first) << " ms " << tFirst << "\n"
            << "first_300_words_ms " << tView << "\n"
            << "all_words " << n << " ms " << tAll << " words_per_s " << (n * 1000.0 / tAll) << "\n"
            << "all_as_html_ms " << tHtml << "\n"
            << "peak_rss_MB " << rssMB() << "\n"
            << "sample_first: " << outFirst << "\n"
            << "sample_html: " << outHtml.substr(0, 300) << "\n";
  return 0;
}
