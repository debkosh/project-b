#ifndef PROJECT_B_ENGINE_EXTENSIONS_BROWSER_PAGE_DIALOGS_H_
#define PROJECT_B_ENGINE_EXTENSIONS_BROWSER_PAGE_DIALOGS_H_

namespace project_b {

// Answers alert, confirm, prompt and the leave-page question of an extension's popup, its
// background page and its offscreen page, which //extensions sends to
// AppModalDialogManager. Nothing is shown: alert returns, confirm and prompt hear Cancel,
// and a page that asks before it is left is left. An extension's page in a tab asks as any
// page does (engine/browser/dialogs.h).
void AnswerExtensionPageDialogs();

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_EXTENSIONS_BROWSER_PAGE_DIALOGS_H_
