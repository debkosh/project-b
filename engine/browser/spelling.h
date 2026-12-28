#ifndef PROJECT_B_ENGINE_BROWSER_SPELLING_H_
#define PROJECT_B_ENGINE_BROWSER_SPELLING_H_

#include <string>
#include <vector>

#include "components/spellcheck/common/spellcheck.mojom.h"
#include "mojo/public/cpp/bindings/pending_receiver.h"

namespace content {
class RenderFrameHost;
}

namespace project_b {
namespace spelling {

// Checks what is typed in a tab's page with the system's own checker: macOS's, or the one the
// person has chosen in Android. A page of ours is not checked.
void Bind(content::RenderFrameHost* frame,
          mojo::PendingReceiver<spellcheck::mojom::SpellCheckHost> receiver);

// macOS's suggestions for a misspelt word; none on Android, whose checker sends its own.
std::vector<std::string> Suggestions(const std::u16string& word);

}  // namespace spelling
}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_SPELLING_H_
