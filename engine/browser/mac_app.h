#ifndef PROJECT_B_ENGINE_BROWSER_MAC_APP_H_
#define PROJECT_B_ENGINE_BROWSER_MAC_APP_H_

#include <cstdint>
#include <string>

#include "base/functional/callback_forward.h"

namespace project_b {

// Creates the NSApplication content's message pump needs.
void InitMacApp();

// Runs quit, which ends the run loop, once the app has launched. Before that macOS may be
// asking whether to reopen the windows after a crash, inside -[NSApplication run] but before
// its loop, and Chromium takes the question's loop for its own: its quit ended the question
// and not the app, and no task ran after it, so no later quit could either. The question is
// closed, unanswered, as the app is going.
void QuitOnceLaunched(base::OnceClosure quit);

// Answers no to the logout, restart or shutdown that waits for this app, if one does
// (refuse_quit in pb_abi.h).
void RefuseSystemQuit();

// Replaces the menu bar with Go's engine.Menu, as JSON. Choosing an item tells Go.
void SetMainMenu(const std::string& json);

// Tells Go which modifiers are held now, from NSEventModifierFlags.
void ReportModifiers(uint64_t flags);

// Runs a PBAppCommand.
void RunAppCommand(int32_t command);

// Tells Go the keys macOS App Shortcuts gives our menu items, now and on every change.
void WatchOSKeyBindings();

}  // namespace project_b

#endif  // PROJECT_B_ENGINE_BROWSER_MAC_APP_H_
