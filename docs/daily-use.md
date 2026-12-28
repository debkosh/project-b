# What a daily user needs

The features a person expects from a browser they use every day, and where Project B stands
on each. Checked on the 0.2.59 package on macOS, 2026-11-14: the areas `tools/test.sh basics`
covers, one check each, by that run; the rest by hand in the app through the driver. Each
feature is judged in the Standard shell, the default; Curve and Fox are optional styles.
Update this list when a check's result changes or a plan is decided.

**Status:** works, partly or missing. **Plan:** who builds it, or "needs discussion" when nobody
has a plan yet. "Proposed" means the plan is written down but waits on the owner's approval.

The web APIs a page calls whose browser side is Chrome's (badges, the clipboard, permissions,
devices, payments and the rest) are kept one per row, with what a page gets of each on Mac
and Android, in the web-features registry: [web-features.md](web-features.md).

## What stops daily use, worst first

| # | Feature | Status | Plan |
|---|---|---|---|
| 1 | Downloads: saving a file from a link | works in Standard: files go to ~/Downloads, with a Downloads list, and Save Link As opens the Save panel | done, r6 ([daily-driver.md](daily-driver.md#downloads)); Curve and the other shells to come, rule 17; Android later |
| 2 | File upload: a file input opens a chooser | works on the Mac: the system's panel, as a sheet | done, r6 ([daily-driver.md](daily-driver.md#file-upload)); Android already opens its own |
| 3 | JavaScript dialogs: alert, confirm, prompt, and "leave this page?" on close | works in Standard, over the page | done, r6 ([daily-driver.md](daily-driver.md#javascript-dialogs)); the other shells to come, rule 15; Android with the Mobile shell |
| 4 | Right-click menu on a page: open link in a new tab, copy link, copy and save images | works in Standard: drawn by the shell from Go's actions | done, r6 ([daily-driver.md](daily-driver.md#right-click)); the other shells to come, rule 16 |
| 5 | Find in page | works in Standard: Cmd+F, Cmd+G and Shift+Cmd+G, with the match count | done, r6 ([daily-driver.md](daily-driver.md#find-in-page)); the other shells to come, rule 20 |
| 6 | Passwords to sites that ask (HTTP auth) | works in Standard: a Sign in dialog over the page, for a site or a proxy | done, r6 ([daily-driver.md](daily-driver.md#sign-in-to-a-site)); the other shells to come, rule 22; nothing is saved yet |
| 7 | Camera and microphone, for Meet and Zoom on the web | works in Standard: a prompt in the shell, and the page gets its stream once allowed (basics 17) | done, r10 ([daily-driver.md](daily-driver.md#permissions)) |
| 8 | Video full screen | works in Standard: the window goes full screen with only the page, and Escape gives it back | done, r6 ([daily-driver.md](daily-driver.md#video-full-screen)); the other shells to come, rule 21 |
| 9 | Tabs come back, and closed ones reopen | works: the windows and tabs come back at every start by default, the background ones loading when first shown (basics 32); Shift+Cmd+T and History, Recently Closed reopen closed tabs and windows | done, r10 ([daily-driver.md](daily-driver.md#tabs-come-back-and-closed-ones-reopen)) |
| 10 | Bookmarks | works in Standard: the star, Cmd+D, and the Bookmarks page to rename and remove them, in folders | done ([bookmark-folders.md](bookmark-folders.md)) |
| 11 | A history page | works: Show All History (Cmd+Y), grouped by day, with search, removal and Clear history | done, r6 ([daily-driver.md](daily-driver.md#history-and-bookmarks)) |
| 12 | Saved passwords and autofill | passwords work: offered on a sign-in page, saved as you sign in, and listed in Settings; addresses and cards are missing | done for passwords ([password-autofill.md](password-autofill.md)); the rest needs discussion |
| 13 | Printing | works: Print… (Cmd+P, under File, and at the top of the shell's menu), the right-click menu and the page's own `window.print()` open the system's print panel, the Mac's or Android's, with the page as a PDF | done ([daily-driver.md](daily-driver.md#printing)) |
| 14 | Error pages: a failed load, a bad certificate | works in Standard since 0.2.65 and the Mobile web shell after 0.2.74: Go's notice over the page, with Try again, Go back, and Open anyway for a certificate that may be passed | done ([daily-driver.md](daily-driver.md#error-pages-and-certificate-warnings)); Curve and the native Mobile shell to come, rule 32 |
| 15 | A new tab page | works: Standard's box lists the sites visited most and the newest bookmarks before anything is typed; on a phone a new tab shows them as tiles and rows, with All bookmarks and History | done ([daily-driver.md](daily-driver.md#a-new-tab)) |

## Safety, which a person doesn't see until it matters

| Feature | Status | Plan |
|---|---|---|
| Safe Browsing warnings | works on the Mac: the test malware and phishing pages are refused with a warning, Go back and Open anyway (basics 28 and 42), from our open lists checked on the device; Linux and Android until their runs pass | done ([blocking.md](blocking.md#3-safe-browsing)) |
| "Not secure" on http pages | Standard writes it in words at the address field's start, in `--danger`; so do the phone shells, and Curve shows the warning mark with the words in its tooltip (basics 9) | done |
| The address bar hides a password in a URL | works: a user name and password are left out of the address, history, bookmarks and sync (`address` in `core/tabs/tabs.go`) | done |
| Popup blocking | works: one a page opens without a click is blocked and counted, unless its site is allowed (`core/tabs/pagenav.go`) | done ([site-features.md](site-features.md)) |
| Blocked hosts' images and scripts | missing: only navigations are blocked (basics 27) | needs discussion (URL policy, in [todo.md](todo.md)) |

## Less often needed

| Feature | Status | Plan |
|---|---|---|
| Notification permission | works in Standard: a prompt from a press, notifications in macOS's notification centre (basics 16) | done, r10 |
| Picture-in-picture | on a Mac works: a playing video floats when its tab is left, or by the site's own button (basics 36, [popout-video.md](popout-video.md)); on Android too, over the page as another tab opens and over other apps as Project B is left; on Linux missing: NotSupportedError | Linux next |
| A proxy | missing: `--proxy-server` isn't used (basics 26) | needs discussion |
| A second browser context, for automation | missing (basics 23) | needs discussion (in [todo.md](todo.md)) |
| Client certificates | not checked yet (basics 11 needs a test certificate) | needs discussion |
| Captive portals | not checked yet (basics 38) | needs discussion |

## What works

Checked by the same run: zoom (Cmd+= and Cmd+0), back and forward, Cmd+click to a background
tab, a tab closing while it loads, a second navigation winning, page keys not taking the
browser's shortcuts, the address bar keeping focus while typing, clicks landing where they
should, cookies across a restart, internal pages closed to tabs, no shell bridge for pages,
reload after a page crashes, Go's faults logged, a clean quit with a load in flight, updates,
a name on every shell control, resizing, and DevTools off unless switched on. Profiles,
workspaces and the shells have their own checks ([vm-testing.md](vm-testing.md)).
