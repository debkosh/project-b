#include "project_b/engine/browser/spelling.h"

#include <memory>
#include <utility>

#include "base/strings/utf_string_conversions.h"
#include "base/task/bind_post_task.h"
#include "build/build_config.h"
#include "components/spellcheck/browser/spell_check_host_impl.h"
#include "components/spellcheck/browser/spellcheck_platform.h"
#include "content/public/browser/web_contents.h"
#include "mojo/public/cpp/bindings/callback_helpers.h"
#include "mojo/public/cpp/bindings/message.h"
#include "mojo/public/cpp/bindings/self_owned_receiver.h"
#include "project_b/engine/browser/hooks.h"

namespace project_b {
namespace spelling {
namespace {

#if BUILDFLAG(IS_MAC)
// Chromium's own host leaves the Mac to Chrome's, which needs its profile and asks Google's
// spelling service too. This one asks macOS alone.
class Host : public SpellCheckHostImpl {
  void RequestTextCheck(const std::u16string& text,
                        const std::vector<spellcheck::SpellingMarker>& markers,
                        RequestTextCheckCallback callback) override {
    if (text.empty()) {
      mojo::ReportBadMessage("Requested text check with empty text");
      return;
    }
    // macOS answers on a thread of its own. An answer that comes as the app ends is dropped with
    // the main thread's tasks, and a dropped reply is fatal to mojo: that one is empty.
    spellcheck_platform::RequestTextCheck(
        nullptr, 0, text,
        base::BindPostTaskToCurrentDefault(
            mojo::WrapCallbackWithDefaultInvokeIfNotRun(
                std::move(callback), std::vector<SpellCheckResult>())));
  }
  void CheckSpelling(const std::u16string& word,
                     CheckSpellingCallback callback) override {
    std::move(callback).Run(spellcheck_platform::CheckSpelling(word, 0));
  }
  void FillSuggestionList(const std::u16string& word,
                          FillSuggestionListCallback callback) override {
    std::vector<std::u16string> suggestions;
    spellcheck_platform::FillSuggestionList(word, &suggestions);
    std::move(callback).Run(suggestions);
  }
};
#else
using Host = SpellCheckHostImpl;
#endif

}  // namespace

void Bind(content::RenderFrameHost* frame,
          mojo::PendingReceiver<spellcheck::mojom::SpellCheckHost> receiver) {
  if (!hooks::TabOf(content::WebContents::FromRenderFrameHost(frame))) {
    return;
  }
  mojo::MakeSelfOwnedReceiver(std::make_unique<Host>(), std::move(receiver));
}

std::vector<std::string> Suggestions(const std::u16string& word) {
  std::vector<std::string> list;
#if BUILDFLAG(IS_MAC)
  if (!word.empty()) {
    std::vector<std::u16string> found;
    spellcheck_platform::FillSuggestionList(word, &found);
    for (const std::u16string& one : found) {
      list.push_back(base::UTF16ToUTF8(one));
    }
  }
#endif
  return list;
}

}  // namespace spelling
}  // namespace project_b
