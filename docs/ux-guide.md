# UX guide

How Project B behaves, on the Mac and on a phone. How it looks is
[design-system.md](design-system.md). Each rule says when the owner decided it, in his words
where he gave them, and grows as he decides more. A feature's own doc has the detail; this
guide has the rules every feature follows.

## Anything that takes time

- **Every progress has Retry and Cancel** while it runs, wherever it shows: a bar or a
  percentage, for the updater, a download, an import or anything else. A progress that stops
  moving for long enough ends as failed, with Try again. 2026-11-18, after the updater sat at
  "Downloading 0.2.85… 38%" overnight with nothing to press: "just have retry or cancel button
  whenever we show a progress, seems like a good starting rule to evolve from".
- **A download has Pause and Cancel** while it runs, and Retry only once it is cancelled or
  has failed. It can pause, and a silent one fails by itself after 30 seconds, so Retry on a
  running one only threw away what had arrived. 2026-11-27: "We only have pause and cancel
  and retry only when canceled or error".
- The buttons are quiet text buttons beside the progress, in place of what can't be pressed
  while it runs (Settings' Check for updates, for one). **On a phone a download's are icons**,
  in its bar and on the Downloads page: Pause two bars, Resume a triangle in their place,
  Cancel a square, as stop (a cross is Remove from list), Retry a circular arrow; each a 44px
  round button named for TalkBack and showing its name when held. The name takes the room,
  with no "Downloading" before it. 2026-11-28, approved with the ux review.
- **Stalled means 30 seconds with nothing arriving**, the same for the updater, downloads and
  imports. The updater and an import read "Stopped: nothing arrived for 30 seconds". A
  download is watched by the engine itself, which tries a new connection first, then fails
  saying why in plain words ("Failed: the connection stopped"). A paused download never
  stalls ([daily-driver.md](daily-driver.md)).
- **A download that lost its network waits; it doesn't fail.** On Android it carries on by
  itself once a network is back; one begun on Wi-Fi waits for Wi-Fi, and Resume lets it go on
  over mobile data. It reads "Waiting for Wi-Fi", or "Waiting for network" for one that may
  use either: in the notification's line beside the app's name, which shows folded, with
  "12 MB of 40 MB" as its text; on the Downloads page as "Waiting for Wi-Fi · 12 MB of 40 MB";
  in the bar as "Waiting for Wi-Fi: film.mp4"; on the new tab's Downloads row as
  "film.mp4 · Waiting". Its bar holds still at its last point, and its actions are a paused
  one's, Resume and Cancel. Starting to wait doesn't bring the bar up, so a short drop raises
  nothing; a bar already showing it changes its words in place. Failed stays for what
  waiting can't mend, a full disk for one. 2026-12-16, ux.
- **Waiting on the person is not stalling:** while we wait for their answer, macOS's keychain
  question during an import, for one, no clock runs, the line says what it waits for, and
  Cancel still works.

## Settings

- **Only what works is shown.** A setting that needs work the engine can't do yet is not drawn
  as a row that does nothing; it waits in [todo.md](todo.md). A row a device can't use (Ask
  where to save, Tab layout, the keyboard shortcuts on a phone; Import on a phone, which can't
  read another app's data) isn't drawn there.
- **Sections, one showing at a time**, with search, and a phone reaches every part. 2026-11-18:
  "build both and a flag to switch… once i use it more i can be more sure"; 2026-11-20, the
  one page dropped: "i ahve used them and feel sections make better sense". Each section's name
  stays on one line on a phone. [settings.md](settings.md).
- **Where a choice lives:** each new place a feature shows itself is a switch in Settings, with
  a sensible default, rather than one place forced on everyone. 2026-11-18, on the four places
  bookmarks can show: build them all, with a setting for choosing.
  [bookmark-folders.md](bookmark-folders.md#where-bookmarks-show).
- **Sites by site:** stored data is listed and cleared by site (example.com, with its hosts
  inside), as Safari and Chrome do, since the engine erases cookies by site; clearing one host
  alone would sign the person out of its sister hosts.

## Site names

- **A site's name shows in its own letters unless they could pass for another site's.**
  münchen.example shows as münchen.example, not xn--mnchen-3ya.example; a name that mixes
  scripts or looks like a known site, as exаmple.com with a Cyrillic а does, stays in its xn--
  form, so a lookalike never reads as the real one. The engine decides, with Chromium's own
  check (url_formatter's IDN spoof checker), and everywhere a site's name shows uses the name
  it gives: the address field, the danger notice, the site panel, passwords, downloads,
  bookmarks, the tab list, and Settings' Sites with each site's page. A shell never decodes a name itself. 2026-12-02: "check into punycode and
  implement that if it makesense".
- **A site's port is part of its name**: localhost:54596 and localhost:8080 are two sites to
  a developer, so each has its own name, letter and hue, the same in the web and native
  shells. 2026-12-04, ux.
- **A long name ends in "…"**, the end cut, the status word beside it whole; but a host in
  the address keeps its end and is cut at the start ("…exmple-4nf.blocking.test"), since the
  end names who owns it. 2026-12-02, over a fade: "... is fine"; the host's start cut, ux
  2026-12-05.

## The address at rest

- **The address bar shows the whole address at rest**, with only https:// dropped, since the
  site-panel button already shows a secure connection. www. and any other scheme stay. The host
  and its port are in ink; the path, query and fragment are in --muted, at the same weight. A
  user:pass@ before the host never shows. A long address is cut at its end. A host wider than
  the bar is cut at its start and the path is hidden. While editing, the field holds the full
  address as plain text, at the same weight, so a tap or click changes nothing but the text. A
  screen reader hears the whole address, https:// included. Settings › Appearance has "Show
  only the site's name" to show the host alone on every shell. 2026-12-07: "yes whole and an
  option to show only the domain"; the look, ux.

## Completing an address

- **What is typed completes to an address** visited before, the rest of it shown after the
  caret as if selected, and Enter goes there
  ([daily-driver.md](daily-driver.md#what-the-address-field-suggests-and-when)). In the desktop
  shells the rest is in the field, selected.
- **Both Mobile shells draw the rest, and never put it in the field.** A phone's keyboard keeps
  the word it composes as its own, and edits a completion it finds in the field by an old count
  of it: letters went, and Enter opened a page nobody typed ([fragility.md](fragility.md), "An
  address typed in a burst lost letters"). Drawn, the keyboard has nothing to fight, and it
  works on every Android. Don't make it the field's text to match the desktop.
- So on a phone: the drawn part is in --text on --accent-soft, and gives way at the field's
  edge, what is typed and the caret staying in view. **Enter opens what shows:** with no room for
  the rest, the caret elsewhere or text selected, nothing is drawn, and Enter goes to what is
  typed. A tap on the rest takes it, the caret at its end. Copy and Cut take what was typed.
  TalkBack hears "Completes to" and the whole address, once.
- **Backspace there takes the last letter too, and declines that address** until the field is
  emptied or left, so "exam" can be searched for with example.com visited. While an address
  completes, the search is the second row, a tap away. ux, 2026-12-24, native and then web.

## Panels, sheets and confirming

- **A panel from a button in the address field** (the star's, the key's) hangs from that
  button, at the star panel's width and padding. Enter saves; Escape or a press outside closes
  it. [bookmark-folders.md](bookmark-folders.md#what-the-person-sees).
- **No panel is taller than its room.** It stops 8px inside the window and scrolls, and where its
  last row leads to the rest (Manage passwords, Manage extensions), that row and the title stay
  and only the list between them scrolls. `.ui-hang` in design.css does it. The owner, 2026-12-28:
  "sheets like these should scroll not get cutpff right".
- **A panel's text is one size and one weight under its title.** The title is 14px at 600
  (15px on a phone); everything else is 13px at 400 (14px on a phone), and what isn't picked
  is in --muted, not smaller or bolder. No words where the control already says it: a picture
  to choose has no name under it, only a tooltip and an accessible name. Agreed 2026-12-23
  on the Background panel, which had too much text in too many weights.
- **One primary, on the right.** A choice of Save, Not now and Never has Save filled, Not now
  beside it, and Never as a quiet text button at the left.
- **Danger is red at the last step only:** "Clear all site data…" is an outlined button; the
  red fill is on the confirm in its dialog.
- On a phone the same panel is a sheet (Sheet.svelte), with the same fields and words.
- **A sheet's foot is always in view.** Copy all, Save and the like sit in a foot pinned under
  the sheet's body; only the body scrolls, however long or short what it holds, and the sheet
  ends above the phone's gesture bar. The certificate sheet's Copy all was cut by the screen's
  edge when a short certificate left it just too tall to fit. ux, 2026-12-08.
- **A confirm is ours, never the system's.** Every shell draws it the same way: our surface,
  radius and border, the question as its title, a muted line under it when there is one, then
  Cancel outlined and the answer filled on the right, in the accent, or in --danger for one
  that deletes. Sentence case. On a phone both buttons are 48px each way, the page is dimmed
  behind, and Back or a tap outside is Cancel. Android's own dialog brought capitals and its
  default teal into native Mobile, so native draws its own. ux 2026-12-08.
- **A warning's way past is its quietest answer, and its last.** On a notice (a certificate,
  a site without HTTPS), the safe answer is filled; Go back and Try again are outlined on the
  desktop and accent text on a phone; Open anyway and Continue to site are text in --muted,
  never accent, never filled. A bad certificate's and a dangerous site's Open anyway is behind
  Details, which opens in place and moves nothing
  ([cert-error-page.md](cert-error-page.md#details)). View certificate is accent link text. On a phone they stack full
  width in that order, the way past at the foot. Its slot names one state: Not secure, not
  Failed beside it. ux 2026-12-07, over the built certificate notices.

## Swipes and drags

- **Every swipe and drag shows the person how far it has gone**, in every shell: the thing
  moves with the finger, or an icon forms or fills as it goes. The moment letting go would do
  it is marked: the thing steps to its armed look at once, or the icon completes, with a light
  haptic tick where the phone has one, and it steps back if the finger returns. Let go short,
  it eases back with Motion's ease, with no bounce. A fling does it whatever the distance.
  A drag that moves something, a tab or a bookmark, shows where it will land while it moves.
  With reduced motion nothing follows; the gesture just does its thing. 2026-12-14, his words:
  "every sliding stuff need to show something either move the element or show a forming icon
  or something as we scroll so i know when the slide is enough".
- **A bar at the page's foot swipes away** that way, as the download bar and the
  saved-passwords bar do (`shell/src/ui/swipeAway.js`). After an 8dp touch slop it follows one
  direction only, the one that clearly won: down, or sideways where sideways isn't already the
  bar's own scroll. From the press until it has gone or come back it rides above whatever it
  slides over, the toolbar too. It arms past half its height down or a third of its width
  sideways, and armed its contents step to 0.5 opacity in 100ms while its surface stays solid,
  so nothing beneath shows through its words. 2026-12-14, from "slide off" for download notices
  and "cannot swipe it off" for the passwords bar.

## The phone

- **A group strip's tiles start from the left** and a new tab's tile goes at the end, so
  nothing moves as tabs open; + stays at the far right. **A tile swiped up closes its tab**,
  any tile, as the Swipes and drags rules say; the active tile keeps its ×. 2026-12-22, his
  words: "closing a tab from tab group need to click the small close icon... We can maybe add
  slide up to remove.. also donot space out the tab let's then start from left so that adding
  a new tab doesnot shift".
- **Within the thumb's reach:** what a person taps most sits in the screen's lower two thirds;
  the top third holds what is read, not pressed.
- **The bars hide on scroll** and the page never shows the frame colour where they were
  ([shells.md](shells.md#bars-that-hide-on-scroll)): they slide away as the page scrolls down
  and come back on a scroll up, as phone browsers do. 2026-11-19, over always shown and hiding
  once the page loads: "ok with you".
- **The Tabs page owns the bar.** While Tabs is open, the bar, on top or at the foot, shows no
  address: the pill is one field of its own, "Search tabs or visit a site", with + beside it
  filled with the accent, a 40px circle; the count is drawn pressed and takes the person back to
  their tab, and ⋯ stays. Typing filters the cards, and two rows against the bar open what is
  typed in a new tab: visit the address, when it makes one, and search for it. Enter shows the
  first tab found, or else takes the first row. The page itself has no search and no + of its
  own, only the workspaces and the grid and list buttons. Opening Tabs mid-edit ends the edit and
  the keyboard goes; it comes up as the field is tapped. 2026-12-08: "when in tabs page why
  current url and editing allowed which doesnot make sense right"; the field, 2026-12-17, over
  the empty place there was; the look, ux.
- **A new tab asked for is ready to type in; one found open isn't.** +, the menu's New tab, the
  held tab count's and the Tabs page's + open it with the address focused and the keyboard up:
  the person is going somewhere. The app opened to an empty tab, or the one closing the last tab
  leaves, shows the new tab whole with the keyboard down, its frequently visited sites, its
  Downloads row and the bar's + in sight. A new group's tab too: the group was asked for. The
  start, 2026-12-15; the rest, 2026-12-17; ux.
- **Our pages keep their name in the bar,** with a close that is seen at a glance: a 22px × on a
  round 34px chip in the press colour, 3px inside the pill, its target 48px. 2026-12-17; ux.
- **Paste and go says where it goes.** A held bar gives it first, with what is copied under it as
  it will open: the address, or the search. On a page it goes there in this tab, with Copy link
  and Share after it; on Tabs and our pages, in a new tab, with New tab after it. With nothing
  copied it isn't there, nor for a copied password, which is never shown or searched. What another
  app copied isn't read at the hold, so the row is Paste and go alone and reads it once chosen:
  Android's "pasted from your clipboard" before anyone chose to paste looks like snooping.
  2026-12-17; ux.
- **A page Android ended in the background just reloads.** Coming back to it shows the normal
  loading look and nothing else: no notice, no toast, no "Reloaded" line, so the page seems to
  have stayed, as Chrome on Android does. Until the first paint, the empty page area takes the
  theme's page background, never white in dark. A page that ends while in front still shows
  Crashed. 2026-12-09, from his report of a page marked Crashed after 18 s away; the look, ux.
- **Our pages are tabs**, decided 2026-11-14 ([windows.md](windows.md#our-own-pages-are-tabs-decided-2026-11-14)).
- **Our own pages pinch, and never zoom by themselves.** A person who needs bigger words can
  pinch Settings and the rest as they pinch a web page, and Android's display size makes the
  whole app bigger. The app doesn't follow Android's font size yet; when it does, and our
  pages hold at 1.3 and 2.0, their scale can be fixed, as the phone shell's is. Until then
  the one thing stopped is Android zooming a page in around a field that takes focus while
  the keyboard is up, as a Dialog's next field does ([fragility.md](fragility.md)): a field
  takes no pinch (`design.css`), and Chromium doesn't zoom in around such a field. Decided
  2026-11-25.

## The first start

- **Show what we have built**: the shells as they really look, workspaces and the keys.
  2026-11-18: "it should show the stuff we have built so shell and keyboard stays".
  [onboarding.md](onboarding.md).

## Every screen is in the catalogue

- **Each screen, sheet, popup, menu, notice, dialog and page we design has an entry** in
  `shell/e2e/screens.json`: what it is, when a person sees it in plain words, and the steps
  that bring it up on the mock engine. A refresh of the UI starts from that list, so nothing
  designed once is forgotten. The runner shows every entry in every shell, light and dark, and
  writes which shells showed it (`build/screens/<shell>.json`), and fails when the code has a
  kind no entry covers. It is heavy, so nothing runs it on its own: run `shell/e2e/screens.cjs`
  by hand, with testing's go, before a refresh of the UI and when a change adds a kind of
  screen. `test.sh mock` checks only that `docs/screens.md` matches the catalogue
  (`tools/screens_doc.py --check`). A new screen lands with its entry, and ux reviews the
  words. 2026-12-01: "we should keep a repository for every screen we ever design not the
  exact screenshots but the exact steps to get to that page... this is basically the log of
  every ui in our app".

## Mocks

- Two to four options, each with why it is good and what it costs, and a recommendation.
- Line icons from the design system, never emoji.
- Example sites and names only (example.com, News, Recipes): no real company in a mock, a test or a commit.
