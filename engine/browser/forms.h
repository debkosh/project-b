#ifndef PROJECT_B_ENGINE_BROWSER_FORMS_H_
#define PROJECT_B_ENGINE_BROWSER_FORMS_H_

#include <cstdint>
#include <string>

namespace content {
class RenderFrameHost;
class RenderProcessHost;
class WebContents;
}  // namespace content

namespace project_b::forms {

// The carrier of the page scripts (docs/password-autofill.md, docs/translate.md): each
// script Go gives, named by its world (PBPageWorld in pb_abi.h), runs in every frame of
// every tab's page, in a world of its own, and its messages reach Go stamped with the
// world and with what the browser itself knows of the frame. The carrier knows nothing of
// what a script does. A world that isn't one of PBPageWorld's is dropped wherever it
// arrives, from Go or from a renderer.

// Go's script for world, given once; every renderer is told it, those to come too.
void SetScript(int32_t world, std::string source);
// A renderer is starting: it is told the scripts.
void RendererLaunching(content::RenderProcessHost* host);
// A frame's script of world said kind and json: Go hears it as
// PB_EVENT_PAGE_SCRIPT_MESSAGE, with the world and the frame as the browser knows it.
// Nothing for a frame of no tab, as the shell's pages are.
void FromFrame(content::RenderFrameHost* frame,
               int32_t world,
               const std::string& kind,
               const std::string& json);
// Sends kind and json to the script of world in a frame of a tab's page, when the
// document there is still the one named. False when it isn't.
bool Send(content::WebContents* contents,
          int32_t world,
          const std::string& frame,
          const std::string& document,
          const std::string& kind,
          const std::string& json);

}  // namespace project_b::forms

#endif  // PROJECT_B_ENGINE_BROWSER_FORMS_H_
