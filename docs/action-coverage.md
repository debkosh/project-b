# Action coverage

Every action a person can take, where the app offers it, and the tests that do it. Written by
`tools/action_coverage.py` from the code; `tools/test.sh mock` fails while an action has no
test and no reason in `tools/action-coverage-exempt.json` (roles/tester.md).

**302 actions and messages, 294 with a test, 8 exempt with a reason, 0 with none; 29 of Go's actions done by no test of the real app.**

## Go's actions: the menu bar, keys and the shells' own menus

| Action | Offered in | Real app | Tests |
|---|---|---|---|
| `address.focus` Open Location… | menu bar, keys (arshell, chrome, firefox, project-b), arshell, page:welcome | yes | `copy-address.cjs`, `arshell.cjs`, `typed-actions.cjs`, `drive_first_app.py` |
| `app.about` About Project B | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `menu_test.go`, `barmenu_test.go`, `shellmenu_test.go`, `menu-bar.cjs` and 1 more |
| `app.checkUpdate` Check for Updates… | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | `barmenu_test.go`, `imports.cjs` |
| `app.extensions` Extensions | menu bar, fxshell | yes | `extensions_test.go`, `barmenu_test.go`, `memory_test.go`, `extension-marked.cjs` and 12 more |
| `app.hide` Hide Project B | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | `barmenu_test.go`, `commands_test.go` |
| `app.hideOthers` Hide Others | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | exempt: macOS's own: AppKit hides the other apps |
| `app.install` Install This Site… | menu bar, mwshell | **no** | `onewindow_test.go`, `webapps_test.go`, `web-apps.cjs` |
| `app.menuBar` Open the Menu Bar |  | **no** | `commands_test.go`, `menu-bar.cjs` |
| `app.quit` Quit Project B | menu bar | **no** | `leaving_test.go`, `menu_test.go`, `barmenu_test.go`, `commands_test.go` and 4 more |
| `app.settings` Settings… | menu bar, arshell, fxshell, mnshell, mwshell, pbshell, tmshell, mkshell | yes | `app_test.go`, `appwindow_test.go`, `devtools_tab_test.go`, `menu_test.go` and 33 more |
| `app.showAll` Show All | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | exempt: macOS's own: AppKit shows the hidden apps |
| `arshell.commandBar` Open Command Bar | menu bar, keys (arshell), arshell, page:welcome | yes | `app_test.go`, `settings.cjs`, `arshell.cjs`, `drive_first_app.py` |
| `arshell.favorite` Add to Favorites | menu bar, arshell | yes | `arshell.cjs`, `drive_first_app.py` |
| `arshell.newSpace` New Space… | menu bar, arshell | yes | `drive_first_app.py` |
| `arshell.sidebar` Show or Hide Sidebar | menu bar, keys (arshell, chrome, firefox, project-b), arshell | **no** | `commands_test.go`, `arshell.cjs` |
| `arshell.space1` Space 1 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `app_test.go`, `import_spaces_test.go`, `arshell.cjs`, `drive_first_app.py` |
| `arshell.space2` Space 2 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `arshell.space3` Space 3 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `arshell.space4` Space 4 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `arshell.space5` Space 5 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `arshell.space6` Space 6 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `arshell.space7` Space 7 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `arshell.space8` Space 8 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `arshell.space9` Space 9 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `arshell.spaceNext` Next Space | menu bar, keys (arshell), arshell | **no** | `app_test.go`, `arshell.cjs` |
| `arshell.spacePrevious` Previous Space | menu bar, keys (arshell), arshell | **no** | `arshell.cjs` |
| `arshell.splitAdd` Add to Split | menu bar, keys (arshell, chrome, firefox, project-b), arshell | **no** | `settings.cjs`, `arshell.cjs` |
| `arshell.splitRemove` Separate Split | menu bar, keys (arshell, chrome, firefox, project-b), arshell | **no** | `arshell.cjs` |
| `bookmarks.show` Bookmark Manager | menu bar, keys (arshell, chrome, firefox, project-b), mwshell, pbshell, tmshell, page:welcome, ui, mkshell | yes | `pages_test.go`, `big-profile.cjs`, `font-scale.cjs`, `pages-narrow.cjs` and 4 more |
| `bookmarks.toggle` Bookmark This Page… | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | `pages_test.go`, `big-profile.cjs`, `pages-narrow.cjs`, `pages.cjs` |
| `dev.tools` Developer Tools | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `devtools_tab_test.go`, `drive_first_app.py` |
| `dev.viewSource` View Source | menu bar, keys (arshell, chrome, firefox, project-b), page:welcome | yes | `app_test.go`, `drive_first_app.py` |
| `document.openOutside` Open in Another App | menu bar, mwshell, mkshell | **no** | `documents_test.go` |
| `document.save` Save a Copy | menu bar, mwshell, mkshell | **no** | `documents_test.go` |
| `downloads.show` Downloads | menu bar, keys (arshell, chrome, firefox, project-b), mwshell, page:welcome, mkshell | yes | `download_folder_settings_test.go`, `menu_test.go`, `pages_test.go`, `welcome_test.go` and 16 more |
| `edit.copy` Copy | menu bar, keys (arshell, chrome, firefox, project-b), mnshell, ui | yes | `contextmenu_test.go`, `extension_menus_test.go`, `menu_test.go`, `barmenu_test.go` and 5 more |
| `edit.cut` Cut | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | `contextmenu_test.go`, `pbshell.cjs` |
| `edit.delete` Delete | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `download-details.cjs`, `pages.cjs`, `passkey-settings.cjs`, `password-settings.cjs` and 5 more |
| `edit.paste` Paste | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `contextmenu_test.go`, `menu_test.go`, `pbshell.cjs`, `check_clipboard.py` and 1 more |
| `edit.pasteAndMatchStyle` Paste and Match Style | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | exempt: macOS's own: AppKit's editing command, sent to the focused field |
| `edit.redo` Redo | menu bar, keys (arshell, chrome, firefox, project-b), arshell, mnshell, ui | yes | `app_test.go`, `contextmenu_test.go`, `drive_first_app.py` |
| `edit.selectAll` Select All | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | `contextmenu_test.go`, `barmenu_test.go` |
| `edit.undo` Undo | menu bar, keys (arshell, chrome, firefox, project-b), arshell, mnshell, ui | yes | `contextmenu_test.go`, `extension_notifications_test.go`, `check_basics.py` |
| `find.next` Find Next | menu bar, keys (arshell, chrome, firefox, project-b), arshell, mnshell, ui | yes | `find_test.go`, `shellmenu_test.go`, `drive_first_app.py` |
| `find.open` Find… | menu bar, keys (arshell, chrome, firefox, project-b), mwshell, mkshell | yes | `find_test.go`, `shellmenu_test.go`, `shell-contract.cjs`, `pbshell.cjs` and 1 more |
| `find.previous` Find Previous | menu bar, keys (arshell, chrome, firefox, project-b), arshell, mnshell, ui | yes | `drive_first_app.py` |
| `focus.nextPane` Focus Next Pane | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `focus.previousPane` Focus Previous Pane | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `history.show` Show All History | menu bar, keys (arshell, chrome, firefox, project-b), mwshell, page:welcome, ui, mkshell | yes | `contextmenu_test.go`, `no_window_test.go`, `pages_test.go`, `big-profile.cjs` and 5 more |
| `nav.back` Back | menu bar, keys (arshell, chrome, firefox, project-b), arshell, fxshell, mnshell, ui | yes | `tabs_test.go`, `certificate-mobile.cjs`, `certificate-shells.cjs`, `certificate.cjs` and 13 more |
| `nav.forward` Forward | menu bar, keys (arshell, chrome, firefox, project-b), arshell, fxshell, mnshell, ui | yes | `first-app.cjs`, `shell-contract.cjs`, `mwshell-holds.cjs`, `mwshell.cjs` and 3 more |
| `nav.reload` Reload This Page | menu bar, keys (arshell, chrome, firefox, project-b), arshell, fxshell, mnshell, ui | yes | `documents_test.go`, `menu_test.go`, `commands_test.go`, `settings.cjs` and 2 more |
| `nav.reloadHard` Force Reload This Page | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `documents_test.go`, `drive_first_app.py` |
| `nav.stop` Stop | menu bar, keys (arshell, chrome, firefox, project-b), arshell, fxshell, mnshell, mwshell, mkshell | yes | `app_test.go`, `drive_first_app.py` |
| `page.desktopSite` Desktop site | menu bar, mwshell, mkshell | yes | `desktop_site_test.go`, `shellmenu_test.go`, `scan-mobile.cjs`, `drive_android.py` |
| `page.print` Print… | menu bar, keys (arshell, chrome, firefox, project-b), mwshell, ui, mkshell | yes | `contextmenu_test.go`, `print_test.go`, `shellmenu_test.go`, `mwshell.cjs` and 1 more |
| `profile.picker` Profiles… | menu bar | yes | `barmenu_test.go`, `drive_first_app.py`, `check.py` |
| `scan.code` Scan QR code | menu bar, mwshell, mkshell | yes | `scan_test.go`, `scan-mobile.cjs`, `sync.cjs`, `drive_android.py` |
| `tab.close` Close Tab | menu bar, keys (arshell, chrome, firefox, project-b), arshell, pbshell | yes | `app_test.go`, `documents_test.go`, `commands_test.go`, `shellmenu_test.go` and 9 more |
| `tab.copyAddress` Copy Address | menu bar, keys (arshell, chrome, firefox, project-b), arshell | yes | `contextmenu_test.go`, `copy-address.cjs`, `arshell.cjs`, `check_clipboard.py` and 1 more |
| `tab.duplicate` Duplicate Tab | menu bar, keys (arshell, chrome, firefox, project-b), pbshell | yes | `app_test.go`, `settings_messages_test.go`, `suggest_test.go`, `pbshell-groups.cjs` and 3 more |
| `tab.moveToNewWindow` Move Tab to New Window | menu bar, keys (arshell, chrome, firefox, project-b), pbshell, ui | yes | `app_test.go`, `video_test.go`, `suggest_test.go`, `drive_first_app.py` |
| `tab.mute` Mute Tab | menu bar, arshell, pbshell | yes | `video_test.go`, `pbshell-strip-pins.cjs`, `drive_android.py` |
| `tab.new` New Tab | menu bar, keys (arshell, chrome, firefox, project-b), arshell, fxshell, mnshell, pbshell, tmshell, page:welcome | yes | `app_test.go`, `appwindow_test.go`, `menu_test.go`, `no_window_test.go` and 23 more |
| `tab.next` Select Next Tab | menu bar, keys (arshell, chrome, firefox, project-b), page:welcome | yes | `menu_test.go`, `arshell.cjs`, `drive_first_app.py` |
| `tab.pin` Pin Tab | menu bar, keys (arshell, chrome, firefox, project-b), arshell, pbshell | yes | `pins_test.go`, `arshell-tabs.cjs`, `arshell.cjs`, `pbshell-pins.cjs` and 1 more |
| `tab.previous` Select Previous Tab | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `pbshell-tabs.cjs`, `drive_first_app.py` |
| `tab.recentNext` Select Recent Tab | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `tab.recentPrevious` Select Recent Tab Backward | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `tab.rename` Rename Tab… | menu bar, keys (arshell, chrome, firefox, project-b), arshell, pbshell | **no** | `dialogs_test.go`, `suggest_test.go`, `rename-tab.cjs` |
| `tab.reopenClosed` Reopen Closed Tab | menu bar, keys (arshell, chrome, firefox, project-b), page:welcome | yes | `leaving_test.go`, `session_test.go`, `space-drop.cjs`, `drive_first_app.py` |
| `tab.select1` Tab 1 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `commands_test.go`, `shell-contract.cjs`, `fxshell.cjs`, `mnshell.cjs` and 2 more |
| `tab.select2` Tab 2 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `mwshell.cjs`, `drive_first_app.py` |
| `tab.select3` Tab 3 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `tab.select4` Tab 4 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `tab.select5` Tab 5 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `tab.select6` Tab 6 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `tab.select7` Tab 7 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `tab.select8` Tab 8 | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `drive_first_app.py` |
| `tab.selectLast` Last Tab | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `shell-contract.cjs`, `mnshell.cjs`, `drive_first_app.py` |
| `tasks.show` Task Manager | menu bar | yes | `menu_test.go`, `sleeping-tabs.cjs`, `check_sleeping_tabs.py` |
| `tmshell.focusDown` Focus pane below | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `tmshell.cjs` |
| `tmshell.focusLeft` Focus pane left | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `tmshell.cjs` |
| `tmshell.focusRight` Focus pane right | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `tmshell.cjs` |
| `tmshell.focusUp` Focus pane above | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `tmshell.cjs` |
| `tmshell.resizeDown` Move divider down | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `tmshell.cjs` |
| `tmshell.resizeLeft` Move divider left | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `tmshell.cjs` |
| `tmshell.resizeRight` Move divider right | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `tmshell.cjs` |
| `tmshell.resizeUp` Move divider up | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `tmshell.cjs` |
| `tmshell.splitDown` Split down | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `app_test.go`, `tmshell.cjs` |
| `tmshell.splitRight` Split right | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `app_test.go`, `settings.cjs`, `tmshell.cjs`, `tab-drag.cjs` |
| `tmshell.zoom` Zoom pane | menu bar, keys (arshell, chrome, firefox, project-b), tmshell | **no** | `tmshell.cjs` |
| `view.fullScreen` Full Screen | menu bar, keys (arshell, chrome, firefox, project-b), fxshell | yes | `app_test.go`, `commands_test.go`, `arshell.cjs`, `fxshell.cjs` and 2 more |
| `view.tabsSide` Tabs on Side | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | `shellmenu_test.go`, `imports.cjs`, `shell-contract.cjs`, `mnshell.cjs` and 4 more |
| `view.tabsTop` Tabs on Top | menu bar, keys (arshell, chrome, firefox, project-b) | yes | `suggest_test.go`, `imports.cjs`, `shell-contract.cjs`, `mnshell.cjs` and 9 more |
| `view.zoomIn` Zoom In | menu bar, keys (arshell, chrome, firefox, project-b), fxshell | yes | `fxshell.cjs`, `drive_first_app.py` |
| `view.zoomOut` Zoom Out | menu bar, keys (arshell, chrome, firefox, project-b), fxshell | yes | `fxshell.cjs`, `drive_first_app.py` |
| `view.zoomReset` Actual Size | menu bar, keys (arshell, chrome, firefox, project-b), fxshell | yes | `fxshell.cjs`, `drive_first_app.py` |
| `window.bringAllToFront` Bring All to Front | menu bar, keys (arshell, chrome, firefox, project-b) | **no** | exempt: macOS's own: AppKit orders the app's windows |
| `window.close` Close Window | menu bar, keys (arshell, chrome, firefox, project-b), ui | yes | `leaving_test.go`, `check_web_apps.py`, `drive_first_app.py` |
| `window.minimize` Minimize | menu bar, keys (arshell, chrome, firefox, project-b), ui | **no** | `menu_test.go`, `barmenu_test.go` |
| `window.new` New Window | menu bar, keys (arshell, chrome, firefox, project-b), fxshell | yes | `app_test.go`, `appwindow_test.go`, `shellmenu_test.go`, `fxshell.cjs` and 1 more |
| `window.zoom` Zoom | menu bar, keys (arshell, chrome, firefox, project-b), ui | **no** | `tmshell.cjs` |

## What the shells send Go when a person does something

| Action | Offered in | Real app | Tests |
|---|---|---|---|
| `activateTab` | arshell, fxshell, mkshell, mnshell, mwshell, pbshell, tmshell, ui | yes | `leaving_test.go`, `shared_storage_test.go`, `sleeping_test.go`, `thumbs_test.go` and 16 more |
| `addKey` | page:settings | **no** | `app_test.go`, `settings_messages_test.go` |
| `addToGroup` | arshell, mkshell, mwshell, pbshell, ui | yes | `drive_first_app.py` |
| `allowNotifications` | mkshell, mwshell | **no** | `download_offer_test.go` |
| `answerDialog` | mkshell | **no** | `dialogs_test.go`, `documents_test.go`, `passkeys_own_test.go`, `passkeys_test.go` and 1 more |
| `answerLeaving` | mkshell | **no** | `leaving_test.go`, `sleeping_test.go` |
| `answerPasskey` | mkshell | **no** | `passkeys_test.go`, `passkey-settings.cjs`, `scan-mobile.cjs` |
| `appSite` | page:settings | **no** | `webapps_test.go` |
| `askNotifications` | page:welcome | yes | `drive_android.py` |
| `askTabName` | arshell, pbshell | **no** | `dialogs_test.go` |
| `askWorkspace` | page:settings | **no** | `leaving_test.go` |
| `back` | arshell, mkshell | **no** | `fullscreen_test.go`, `suggest_test.go` |
| `backCloses` | mkshell, mwshell | **no** | exempt: not a person's action: the Mobile shell tells the engine whether the back key closes something of its own |
| `background` | mkshell | **no** | `background_test.go`, `background.cjs` |
| `backgroundChoices` | mkshell | **no** | `background_test.go` |
| `backgroundMoves` | mkshell | **no** | `background_test.go` |
| `bookmark` | mkshell | **no** | `bookmark_folders_test.go`, `pages_test.go`, `mwshell-holds.cjs`, `mwshell.cjs` and 2 more |
| `cancelImport` | ui | **no** | `imports_extensions_test.go` |
| `cancelUpdate` | fxshell, page:settings | **no** | `settings_messages_test.go` |
| `captureTab` | mwshell | **no** | `thumbs_test.go` |
| `checkUpdate` | page:settings | **no** | `settings_messages_test.go` |
| `chooseBackground` | page:settings | **no** | `background_test.go` |
| `chooseDownloadFolder` | page:settings | **no** | `download_folder_settings_test.go` |
| `chooseFolder` | ui | **no** | `imports_test.go` |
| `chooseSuggestion` | mkshell, ui | **no** | `app_test.go`, `leaving_test.go`, `suggest_test.go` |
| `clear` | page:history | **no** | `pages_test.go` |
| `clearAllSiteData` | page:settings | **no** | `site_data_settings_test.go` |
| `clearData` | page:settings | **no** | `clear_data_settings_test.go`, `https_first_test.go` |
| `clearDataCounts` | page:settings | **no** | `clear_data_settings_test.go` |
| `clearDownloads` | page:downloads | **no** | `downloads_test.go`, `pages_test.go` |
| `clearSiteData` | page:settings | **no** | `site_data_settings_test.go` |
| `close` | page:downloads, page:report | **no** | `pages_test.go`, `download-details.cjs`, `shell-contract.cjs`, `mwshell.cjs` |
| `closeCloses` | arshell | **no** | `app_test.go` |
| `closeGroup` | arshell, mkshell, mwshell | **no** | `app_test.go`, `leaving_test.go` |
| `closeTab` | arshell, fxshell, mkshell, mnshell, mwshell, page:tasks, pbshell, tmshell, ui | yes | `app_test.go`, `dialogs_test.go`, `fullscreen_test.go`, `leaving_test.go` and 13 more |
| `closeTabs` | pbshell | **no** | `leaving_test.go`, `shell-contract.cjs` |
| `contextMenuChoose` | mkshell | **no** | `contextmenu_test.go` |
| `contextMenuClose` | mkshell | **no** | `contextmenu_test.go` |
| `copy` | page:report | **no** | `report_page_test.go`, `crash-report.cjs` |
| `copyLink` | page:history | **no** | `mwshell-holds.cjs` |
| `copyText` | arshell, mkshell, mwshell | **no** | `suggest_test.go` |
| `crashDetails` | arshell, fxshell, mkshell, mnshell, mwshell, pbshell | **no** | `downloads_test.go`, `crash-report.cjs`, `download-details.cjs` |
| `create` | page:picker | **no** | `picker_test.go` |
| `createGroup` | arshell, mkshell, pbshell | yes | `video_test.go`, `behind.cjs`, `closed-sound.cjs`, `shell-contract.cjs` and 7 more |
| `createWorkspace` | arshell, page:settings | yes | `app_test.go`, `lifecycle_test.go`, `pins_test.go`, `suggest_test.go` and 3 more |
| `delete` | page:history | **no** | `pages_test.go` |
| `deleteDownload` | page:downloads | **no** | `pages_test.go` |
| `deleteWorkspace` | page:settings | **no** | `app_test.go`, `devtools_tab_test.go`, `pins_test.go`, `shared_storage_test.go` and 1 more |
| `dismissCrash` | arshell, fxshell, mkshell, mnshell, mwshell, pbshell | **no** | `crash-report.cjs` |
| `dismissMissing` | page:settings | **no** | `settings_messages_test.go` |
| `done` | page:welcome | **no** | `welcome_test.go` |
| `downloadAction` | mkshell, page:downloads | **no** | `documents_test.go`, `downloads_test.go`, `find_test.go`, `pages_test.go` and 1 more |
| `downloadAgain` | mkshell | **no** | `download_again_test.go` |
| `dragTab` | ui | **no** | `video_test.go` |
| `editBookmark` | page:bookmarks | **no** | `pages_test.go` |
| `editGroup` | arshell, mkshell, mwshell, pbshell, ui | **no** | `app_test.go`, `closed-sound.cjs`, `tmshell.cjs` |
| `editWorkspace` | arshell, mkshell, mwshell, page:settings | **no** | `app_test.go` |
| `extensionAnswerPrompt` | mkshell | **no** | `extensions_test.go` |
| `findBrowsers` | page:settings, page:welcome, ui | **no** | `import_spaces_test.go`, `imports_extensions_test.go`, `imports_test.go` |
| `findClose` | mkshell | **no** | `find_test.go` |
| `findNext` | mkshell | **no** | `find_test.go` |
| `findText` | mkshell | **no** | `find_test.go` |
| `focusShell` | app, arshell, fxshell, mkshell, mnshell, mwshell, pbshell, tmshell, ui | **no** | exempt: not a person's action: a shell asks for the keyboard back when its bar or panel opens |
| `focusTab` | mkshell | **no** | `app_test.go`, `leaving_test.go`, `first-app.cjs`, `shell-contract.cjs` and 5 more |
| `forgetClosed` | mkshell, mwshell | **no** | `mwshell-holds.cjs` |
| `forgetPage` | mkshell, mwshell | **no** | `mwshell-holds.cjs` |
| `forgetSite` | mkshell, mwshell | **no** | `suggest_test.go` |
| `forgetSiteSetting` | page:settings | **no** | `settings_messages_test.go`, `translate.cjs` |
| `forward` | arshell, mkshell | yes | `drive_first_app.py` |
| `goToHistory` | mkshell | **no** | `history_test.go`, `mwshell-holds.cjs`, `pbshell.cjs` |
| `import` | ui | **no** | `import_spaces_test.go`, `imports_extensions_test.go`, `imports_test.go` |
| `importFile` | ui | **no** | `import_spaces_test.go`, `imports_test.go` |
| `keepCookies` | page:settings | **no** | `quit_erasure_test.go` |
| `layout` | mkshell, page:picker | **no** | `app_test.go`, `focus_test.go`, `video_test.go`, `first-app.cjs` |
| `licence` | page:settings | **no** | `licences_settings_test.go` |
| `licences` | page:settings | **no** | `licences_settings_test.go` |
| `listHistory` | mkshell | **no** | `history_test.go`, `mwshell-holds.cjs`, `pbshell.cjs` |
| `makeDefault` | page:settings, page:welcome | yes | `default_browser_settings_test.go`, `drive_android.py` |
| `menuOpened` | mkshell, mwshell | **no** | `settings_prepare_test.go` |
| `more` | page:history | **no** | exempt: not a person's action: the History page asks for its next rows as it scrolls |
| `moveBookmark` | mkshell, page:bookmarks | **no** | `pages_test.go`, `mwshell-holds.cjs` |
| `moveGroup` | mkshell, mwshell | **no** | `mwshell-holds.cjs` |
| `moveTab` | pbshell, tmshell, ui | **no** | `app_test.go`, `lib.cjs`, `shell-contract.cjs`, `pbshell-tabs.cjs` |
| `moveWorkspace` | page:settings | **no** | `app_test.go` |
| `muteTab` | mkshell | **no** | `video_test.go`, `arshell-splits.cjs`, `sound-mark.cjs` |
| `navigate` | arshell, fxshell, mkshell, mnshell, mwshell, pbshell, tmshell, ui | yes | `app_test.go`, `blocking_test.go`, `contextmenu_test.go`, `dialogs_test.go` and 47 more |
| `newFolder` | page:bookmarks | **no** | `pages_test.go`, `mwshell-holds.cjs`, `mwshell.cjs` |
| `newTab` | arshell, fxshell, mkshell, mnshell, mwshell, pbshell, tmshell | yes | `app_test.go`, `dialogs_test.go`, `documents_test.go`, `extensions_test.go` and 48 more |
| `newTabsAt` | arshell, mnshell, pbshell | **no** | `app_test.go` |
| `noticeAction` | mkshell | **no** | `blocking_test.go`, `https_first_test.go`, `report_page_test.go` |
| `notificationsOffered` | mkshell, mwshell | **no** | `download_offer_test.go` |
| `open` | page:bookmarks, page:history, page:picker | **no** | `events_test.go`, `pages_test.go`, `picker_test.go` |
| `openAccess` | ui | **no** | `imports_test.go` |
| `openApp` | page:settings | **no** | `webapps_test.go` |
| `openFolder` | mkshell | **no** | `open_folder_test.go`, `mwshell-holds.cjs`, `pbshell-bookmarks.cjs` |
| `openFolderAnswer` | mkshell | **no** | `open_folder_test.go`, `mwshell-holds.cjs`, `pbshell-bookmarks.cjs` |
| `openHelp` | page:settings | **no** | `help_settings_test.go`, `password-settings.cjs` |
| `openInWorkspace` | page:settings | **no** | `app_test.go` |
| `openLicenceHome` | page:settings | **no** | `licences_settings_test.go` |
| `openWorkspaceSettings` | mkshell, mwshell | **no** | `mwshell-holds.cjs` |
| `passkeyDelete` | page:settings | **no** | `passkey-settings.cjs` |
| `passkeyScan` | page:settings | **no** | `passkey-settings.cjs` |
| `passkeysList` | page:settings | **no** | `passkey-settings.cjs` |
| `passwordCopy` | page:settings | yes | `password_settings_test.go`, `password-settings.cjs`, `drive_android.py` |
| `passwordDelete` | page:settings | **no** | `password_settings_test.go`, `password-settings.cjs` |
| `passwordDismiss` | mwshell | **no** | `password_fill_test.go`, `password-fill-mobile.cjs`, `password-fill.cjs` |
| `passwordGenerate` | mwshell | yes | `password_fill_test.go`, `password-generate-mobile.cjs`, `password-generate.cjs`, `drive_android.py` and 1 more |
| `passwordGenerateBack` | mwshell | **no** | `password_fill_test.go`, `password-generate-mobile.cjs` |
| `passwordGeneratePick` | mwshell | yes | `password_fill_test.go`, `password-generate-mobile.cjs`, `password-generate.cjs`, `drive_android.py` and 1 more |
| `passwordNeverRemove` | page:settings | **no** | `password-save.cjs` |
| `passwordPick` | mwshell | **no** | `password_fill_test.go`, `password-fill-mobile.cjs`, `password-fill.cjs` |
| `passwordSaveAnswer` | mwshell | yes | `password_fill_test.go`, `password-save-mobile.cjs`, `password-save.cjs`, `drive_android.py` |
| `passwordSaveShow` | mwshell | **no** | `password_fill_test.go`, `password-save-mobile.cjs`, `password-save.cjs` |
| `passwordShow` | page:settings | yes | `password_settings_test.go`, `password-settings.cjs`, `drive_android.py` |
| `passwordsClosed` | page:settings | **no** | `password_settings_test.go`, `password-settings.cjs` |
| `passwordsList` | page:settings | **no** | `password_settings_test.go`, `password-settings.cjs` |
| `passwordsManage` | mwshell | yes | `password_fill_test.go`, `password-fill-mobile.cjs`, `password-fill.cjs`, `password-generate.cjs` and 4 more |
| `pasteTarget` | mkshell, mwshell | **no** | `suggest_test.go` |
| `permissionAnswer` | mkshell | **no** | `sites_test.go` |
| `read` | page:tasks | **no** | `sleeping_test.go`, `documents_test.go` |
| `ready` | mkshell, page:bookmarks, page:downloads, page:history, page:picker, page:report, page:settings, page:tasks, page:welcome | **no** | `events_test.go`, `app_test.go`, `bookmark_folders_test.go`, `bookmark_settings_test.go` and 19 more |
| `recording` | page:settings | **no** | `app_test.go` |
| `relaunch` | arshell, fxshell, mkshell, mnshell, mwshell, page:settings, pbshell, tmshell | **no** | `app_test.go` |
| `reload` | arshell, mkshell, mwshell | yes | `drive_first_app.py` |
| `removeApp` | page:settings | **no** | `onewindow_test.go`, `webapps_test.go` |
| `removeBookmark` | mkshell, mwshell, page:bookmarks | **no** | `pages_test.go`, `mwshell-holds.cjs` |
| `removeFromGroup` | arshell, mkshell, mwshell, pbshell | yes | `drive_first_app.py` |
| `removeKey` | page:settings | **no** | `settings_messages_test.go` |
| `renameApp` | page:settings | **no** | `webapps_test.go` |
| `renameBookmark` | mkshell, mwshell | **no** | `mwshell-holds.cjs` |
| `renameTab` | mkshell, mwshell | **no** | `session_test.go` |
| `renameWorkspace` | mkshell, mwshell | **no** | `app_test.go` |
| `resetAction` | page:settings | **no** | `settings_messages_test.go` |
| `resetProfile` | page:settings | **no** | `profile_test.go` |
| `retryUpdate` | fxshell, page:settings | **no** | `settings_messages_test.go` |
| `run` | arshell, fxshell, mkshell, mnshell, mwshell, pbshell, tmshell, ui | yes | `app_test.go`, `contextmenu_test.go`, `desktop_site_test.go`, `dialogs_test.go` and 11 more |
| `save` | page:report | **no** | `downloads_test.go`, `report_page_test.go`, `documents_test.go`, `crash-report.cjs` and 1 more |
| `saveBookmark` | mkshell | **no** | `pages_test.go`, `mwshell-holds.cjs`, `mwshell.cjs`, `pbshell-bookmarks.cjs` |
| `search` | page:history | **no** | `pages_test.go` |
| `setAddressBarPosition` | page:settings | **no** | `settings_messages_test.go`, `mwshell-holds.cjs` |
| `setAutoUpdate` | page:settings, page:welcome | **no** | `app_test.go` |
| `setBlockGroup` | page:settings | **no** | `blocking_test.go`, `settings.cjs` |
| `setBlockList` | page:settings | **no** | `blocking_test.go`, `settings.cjs` |
| `setChannel` | page:settings | **no** | `app_test.go` |
| `setFlag` | page:settings | **no** | `settings_messages_test.go` |
| `setFrameColor` | page:settings | **no** | `app_test.go` |
| `setHidden` | page:settings | **no** | `settings_messages_test.go` |
| `setOneShell` | page:settings | **no** | `app_test.go` |
| `setPhoneShell` | page:settings | **no** | `app_test.go` |
| `setPref` | mkshell, mwshell, page:settings, page:welcome | yes | `app_test.go`, `background_test.go`, `blocking_test.go`, `bookmark_settings_test.go` and 22 more |
| `setProfileName` | page:settings | **no** | `profile_test.go` |
| `setReserve` | page:settings | **no** | `settings_messages_test.go` |
| `setSearchEngine` | page:settings, page:welcome | **no** | `settings_messages_test.go` |
| `setShell` | page:settings | **no** | `settings.cjs` |
| `setSiteSetting` | page:settings | yes | `downloads_test.go`, `http3_test.go`, `location_test.go`, `settings_messages_test.go` and 4 more |
| `setSparkOn` | page:welcome | **no** | `welcome_test.go` |
| `setStart` | page:settings | **no** | `settings_messages_test.go` |
| `setTabLayout` | page:settings, pbshell | **no** | `app_test.go`, `large-screens.cjs`, `pin-drag.cjs` |
| `setTheme` | page:settings | **no** | `app_test.go` |
| `setWorkspaces` | page:welcome | **no** | `welcome_test.go` |
| `share` | page:report | **no** | `crash-report.cjs` |
| `shareLink` | page:history | **no** | `mwshell-holds.cjs` |
| `shareText` | mkshell, mwshell | **no** | `suggest_test.go` |
| `show` | page:tasks | **no** | `sleeping_test.go` |
| `shown` | mkshell, page:picker | **no** | `app_test.go`, `documents_test.go`, `picker_test.go`, `documents_test.go` |
| `sitePasswordCopy` | mwshell | yes | `password_here_test.go`, `site-passwords-mobile.cjs`, `site-passwords.cjs`, `drive_first_app.py` |
| `sitePasswordEdit` | mwshell | yes | `password_here_test.go`, `site-passwords-mobile.cjs`, `site-passwords.cjs`, `drive_first_app.py` |
| `sitePasswordSave` | mwshell | yes | `password_here_test.go`, `site-passwords-mobile.cjs`, `site-passwords.cjs`, `drive_first_app.py` |
| `sitePasswordShow` | mwshell | yes | `password_here_test.go`, `site-passwords-mobile.cjs`, `site-passwords.cjs`, `drive_android.py` |
| `sitePasswordsClosed` | mwshell | **no** | `password_here_test.go`, `site-passwords-mobile.cjs`, `site-passwords.cjs` |
| `sitePasswordsList` | mwshell | yes | `password_here_test.go`, `site-passwords-mobile.cjs`, `site-passwords.cjs`, `drive_android.py` and 1 more |
| `siteTiles` | mkshell | **no** | exempt: not a person's action: the native shell asks Go for the letter tiles of the sites it is about to draw; drive_android's letter tile checks see the tiles it gets |
| `sleep` | page:tasks | **no** | `sleeping_test.go` |
| `sparkAdd` | page:settings | **no** | `sparks_messages_test.go` |
| `sparkDuplicate` | page:settings | **no** | `sparks_messages_test.go` |
| `sparkExport` | page:settings | **no** | `sparks_import_test.go` |
| `sparkImport` | page:settings | **no** | `sparks_import_test.go`, `sparks_messages_test.go` |
| `sparkImportCancel` | page:settings | **no** | `sparks_messages_test.go` |
| `sparkImportKeep` | page:settings | **no** | `sparks_import_test.go` |
| `sparkRemove` | page:settings | **no** | `sparks_messages_test.go` |
| `sparkSetOn` | page:settings | **no** | `sparks_messages_test.go` |
| `sparkSource` | page:settings | **no** | `sparks_messages_test.go` |
| `sparkUpdate` | page:settings | **no** | `sparks_messages_test.go` |
| `suggest` | mkshell, mwshell | **no** | `app_test.go`, `leaving_test.go`, `session_test.go`, `suggest_test.go` |
| `syncBackupDrop` | page:settings | **no** | `sync.cjs` |
| `syncCancel` | page:settings | **no** | `sync.cjs` |
| `syncDetails` | page:settings | **no** | `sync_settings_test.go`, `sync.cjs` |
| `syncDisconnect` | page:settings | **no** | `sync.cjs` |
| `syncGetBucket` | page:settings | **no** | `sync_settings_test.go`, `sync.cjs` |
| `syncNow` | page:settings | yes | `sync.cjs`, `drive_android.py` |
| `syncStartFresh` | page:settings | **no** | `sync.cjs` |
| `timeline` | mkshell | **no** | `timeline_test.go` |
| `translateLanguages` | page:settings | **no** | `translate.cjs` |
| `translateRemove` | page:settings | **no** | `translate.cjs` |
| `ungroup` | arshell, mkshell, mwshell | **no** | `tmshell.cjs` |
| `useKeymap` | page:welcome | **no** | `welcome_test.go` |
| `useTemplate` | page:settings | **no** | `settings_messages_test.go` |
| `webAppReturn` | mkshell | **no** | `web-apps.cjs` |
| `welcomeAgain` | page:settings | **no** | `welcome_test.go` |
