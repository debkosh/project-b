# Where Project B is fragile

One short entry for every real bug we fix: what was seen, the real cause in plain words, the
seam that gave way, the fix, and the check that now catches it. Newest first. Written to be
read aloud. Every fix handed to release brings its entry (roles/feature.md); the tester keeps
this page (roles/tester.md).

The seams:

- **Engine and adapter**, our C++ between Chromium and Go. Chromium has rules it doesn't
  check until run time, and breaking one kills a process, and duties it leaves to us; and
  the order in which each side hears of a thing. Twenty-seven so far: StackBlitz, the quit crash,
  the Android blank shell, file uploads on Android, sparks on strict sites, a duplicated
  tab that failed to load, a View Source tab named as its page, a copied image pasting
  empty, dangling pointers at quit on 158, a crash report freed by the wrong allocator, a typed
  letter that ran a menu item, a second Cmd+W that reached nobody, the driver's stats
  that went unanswered, a site with HTTP/3 off looked up outside
  Secure DNS, the Mac's missing net log, Settings zoomed at a cold
  start, a stream's parts cancelled for their referrer, Save offered for a security key on 160,
  a resumed download taken for a new one, page scripts heard as extensions changed, a list of one empty id taken
  for no list, every page on a phone told it was offline,
  a quit that ended macOS's question and not the app,
  a quit that crashed on a message to an extension that never started,
  a question about an extension that lost the keyboard to a press just as it opened,
  a Mac app VoiceOver found nothing in, a task manager with no figures and a crash at quit,
  a question for the location that came twice,
  a page on a phone not told the app was left,
  a last message to developer tools whose tab had gone.
- **The network across sleep.** A download that stops receiving waits for ever unless
  something gives up on it. Two so far: downloads after sleep, the stuck updater.
- **Shell layers.** What lies over the page has to stay under the shell's own menus, and
  back has to close what is open before it leaves. The menu under the crash
  page, the back key out of Settings, a download bar lost under the keyboard, Curve's menus
  under its New Tab. And what a tap and a hold do needs one rule across the shell, not one per
  control. And who has the keyboard is Go's to say, not each field's to ask for. Seven so far: the
  four above, phone taps and holds that did nothing or the wrong thing, a page opened from
  Standard's new tab that didn't have the keyboard, and web Mobile's menu closed by the press
  that opened it.
- **Tooling and test machines.** Shared folders, long-lived emulators, and how the driver
  types. Eighteen so far: the mixed package, the emulators' memory, a pushed file another
  install's, typed keys a Wayland desktop drops, a log permission left to the next part, a
  swipe Android 17's launcher took and dropped, a page's sizes heard out of order, a
  setting the mock lost to a reload, a download one shell's run left to the next, a timing
  test's median on a busy Mac, an emulator that came up with only GLES 2, Android's data
  warning over a page, tests that read across goroutines, gates that never ran the official
  build a published Mac copy is, certificate checks on a public host that went away, the
  160 build stalled on a pipe, a test's hold on the download bar that was only as long as
  what it did inside it, a crash of the app that a phone run passed over, the mock's own
  page feeds using up the browser's connections.
- **Narrow widths.** What sits next to something, or under it, has to be measured against
  a piece that doesn't wrap. One so far: the update line on a phone.
- **A page's own navigations**, which Go rules on, against Chromium's way of starting,
  committing and aborting a load. What Go says of a tab before its page commits, the
  address, has to agree with what it says of the page still shown, its connection. Three
  so far: Stay on this site, the back key in full screen, an http address called secure.
- **The phone's shared storage.** What the app puts in Android's shared folders meets
  other apps' files there, which it can't see. Three so far: a download named as a file
  already in Downloads, Delete on the older of two same-named downloads, a deleted download
  asked about as still there.
- **Android's process lifecycle.** Android ends an app's process when it likes, and
  says why only if asked, and its children too. Two so far: a crash notice after runs that
  never crashed, and a page Android ended in the background called Crashed.
- **Android's accessibility tree.** What a page says in ARIA or HTML has to reach the tree
  TalkBack and the driver read, with its name and its state; Chromium hands it over only as
  fully as the embedder has set it up to. Three so far: the phone's star and folders with no
  names, TalkBack hearing every switch as off, switches named by other words heard with no
  name.
- **A shell is a page.** Our shells are web pages, and Chromium holds them to a page's
  limits: what a page may do only after a click, a shell can't do for an action that comes
  from the menu bar or a key. Two so far: Curve's Copy Address, and a shell that went on
  measuring itself with nothing moving.
- **The phone's keyboard.** It takes half the screen or more, by an amount that differs
  between Android versions, and what a person needs next has to stay in sight above it, and
  what it is composing is its own until the word ends; and when it goes, what stood over it
  goes down with it, from under a finger still on the glass. And Android can zoom a page
  in a little around a field that asks for the keyboard while it is up, unless that field
  takes no pinch. And what is there for the keyboard has to go with it. And it edits a field
  by what it last saw there, which a key since may have changed. Six so far: a
  Dialog's buttons under the keyboard, the keyboard left up by the native star's sheet, the
  first letter typed twice, a tap on a saved login's chip lost, the saved logins' bar left
  behind by the keyboard, letters lost from an address typed in a burst.
  Settings zoomed by itself was first counted here, and was a cold start's layout.
- **Work that takes time.** A rule made for work nobody asked for, such as waiting before
  saying it is busy, doesn't fit a press, which needs its answer at once; and a clock that
  measures how long the work has gone on is not one that measures how long nothing has
  arrived. And a call that may wait on the person must be reached from no thread and no
  job that others wait on. And a wait that is the person's, at a question the OS put up, is
  not ours to end: the question stays, and its answer goes nowhere. Nor is a question put
  to the person for nothing they did. And an answer that depends on the person isn't final:
  what they refused once they may allow at the next asking. And what a person takes back
  while the work is still going is taken back once it is done, not forgotten because there
  was nothing yet to take. And what is made for a person to accept isn't said to be theirs
  until they accept it. And an answer belongs to its asking, not to whatever is on the screen
  when it arrives, and the window it was asked in may be gone by then. And the app's ending
  takes time too: what arrives during it has no window to act in. Twelve so far: Sync now
  that showed nothing, a sync called out of reach
  that wasn't, the app frozen while the desktop asked for its keyring, GNOME's keyring
  broken by our giving up, the keyring's question at every start, a keyring that gave no key
  and nothing said or to try, a backup code kept that nobody saw, a backup code told of
  before it was kept, a backup code's card that took another's answer, the sync set-up moved
  on by an answer to an earlier asking, suggestions answered after their window closed, a
  link or a key after the last window closed.
- **An error as text.** A library's words for what went wrong hold more than we would say
  ourselves: Go names the whole address a request went to, and an address can be a secret.
  What goes to a log, a tooltip or a report has to be looked at as text a stranger may read.
  One so far: the sync token in the log.
- **One sentence for every failure.** A row with one sentence for "it failed" says that
  sentence for failures it doesn't fit, and the person checks the wrong thing. Each failure
  the code can tell apart gets its own words, the rest say no more than that it failed, and
  the error's own words are where a person can read them. One so far: a sync called out of
  reach that wasn't.
- **An id used as a name elsewhere.** An id made in one place, with its alphabet, becomes a
  name in another that allows less. One so far: a passkey whose id starts with an underscore.
- **Data that grows.** What a page or a shell does once per bookmark, login or tab costs
  nothing in a test profile and seconds in a profile of years. Each list drawn, read or sent
  has to be looked at with thousands in it. One so far: a profile of years.
- **A spec's model taken as our rule.** A standard describes a device as it models one, and
  that model can be poorer than what a person expects of a manager they can look into. A
  rule copied from it that deletes or hides something of the person's has to be asked of
  them first. One so far: earlier passkeys for a site gone.
- **A trigger runs under its caller's rules.** What a trigger's own statement says about a
  conflict gives way to the statement that fired it. One so far: a row changed twice before a
  run.
- **What a platform doesn't have.** A thing one OS has no way to do is not a setting the
  person left off. Answered as that, it tells them to fix what they can't, in words written
  for another OS. And a step that waits for a thing has to know the thing can come. Three so
  far: saved passwords Linux couldn't show, passkeys Linux couldn't save, a security key asked
  for that no Flatpak could reach.
- **GitHub as our only server.** The lists and the app's updates are files on GitHub
  releases, put there by its workflows, and GitHub has limits it states nowhere near the
  commands that meet them: uploads in a minute, files in a release, and scheduled runs that
  come hours apart, and a release's file is deleted before its next is uploaded, and
  it answers some deletes with an error. Three so far: block lists three days old, a new profile
  an hour without block lists, lists held up by one delete.
- **What the system keeps longer than the app.** A notification the app puts on the system is
  still there after the app has ended, and a press on it starts the app again: what it needs
  has to be on disk, not in the run that showed it. One so far: a notification clicked after
  Project B had closed.

## One delete GitHub refused held up every block list, 2027-01-01

- **Seen:** by the orchestrator, in the Lists workflow's runs. 17 of the last 60 failed, all
  from 30 December on, and a failed run publishes nothing. The lists were up to
  a few hours late, never broken.
- **Cause:** before it uploads, the workflow deletes the old files from the release, up to some
  eighty in a run. GitHub answered one delete with "HTTP 500", and the script stopped at the
  first error, so the upload after it never ran. All 17 logs end the same way.
- **Seam:** GitHub as our only server. An upload that fails was tried again; a delete wasn't.
- **Why it was missed:** the deletes were written as commands that work or mean something is
  wrong, and the test's own GitHub never refused one. And a failed run tells no session.
- **Fix:** the lists-prune-retry branch. tools/lists/prune.sh tries what is left twice more,
  after 15 seconds and after a minute, takes a file already gone as deleted, and leaves the rest
  to the next run with a warning. A listing that fails still stops the run.
- **Guard:** tools/lists/prune_test.sh, with a delete that fails once, one that always fails,
  one done but answered with an error, and a listing that fails.

## Searches on a phone didn't find as you typed, 2027-01-01

- **Seen:** on an emulator, in the code of 0.3.23. Settings' search, the filters of
  Sites, Passwords and Web features, and the searches of Bookmarks and Downloads did nothing until
  a space or Enter ended the word.
- **Cause:** a phone's keyboard holds the word being typed, underlined, as a composition, and
  Vue's `v-model` on an input takes nothing until a composition ends.
- **Seam:** any Vue field whose page changes as it is typed in. Svelte's `bind:value` doesn't wait.
- **Fix:** one field that reads the input itself (`shell/src/ui/FilterField.vue`).
- **Why it was missed:** the tests filled the field in one go, which makes no composition.
- **Guard:** `searches_as_typed` and `passwords_on_the_phone` in `tools/drive_android.py`, typing with
  the phone's own keyboard; on the mock `settings.cjs`, `pages.cjs`, `download-details.cjs` and
  the shells' contract, with a composition of their own.

## A last message went to developer tools whose tab had gone, 2026-12-29

- **Seen:** by the tester, in a build with Chromium's own checks on: the tools' process stopped as
  their tab closed, on "AssociatedReceiver for blink.mojom.LocalFrame is already bound". A published
  build has those checks off and goes on.
- **Cause:** as the tools' tab closes we detach from the page they are for, and Chromium answers with
  one more message for the tools. By then their frame has let go of its connection, so passing the
  message on opened a second.
- **Seam:** engine and Chromium: a frame can still be asked for once it is no longer live.
- **Fix:** nothing is said to the tools once their frame isn't live, as in Chrome's own
  (`DevToolsScreens::Call`).
- **Why it was missed:** our code is after content_shell's, which has no such guard, and not Chrome's.
  The app's log was looked through after every run, but the process doesn't always stop, 42 times in 88
  closings, and each run closed the tools only a few times.
- **Guard:** drive_first_app's `devtools` part closes them in every way, many times over
  (`devtools_closing_checks`), and the look through the app's log finds it.

## A panel with 13 logins ran off the window's foot, 2026-12-28

- **Seen:** by the owner, in Fox on a Mac: the key's "Passwords for" panel went past the window's foot,
  with Manage passwords cut through and out of reach. It was so in all five desktop shells, and in a
  short window the extensions' menu, and Standard's workspaces, did the same.
- **Cause:** a panel under a button is as tall as what it holds unless told otherwise, and each had to be
  told by itself. These were not. Fox's downloads and site settings had a limit that guessed how far
  down the panel starts, 80px, and were 4px too tall under Fox's two bars.
- **Seam:** narrow widths, for height: what hangs from something has to be measured against the window.
- **Fix:** one rule, `.ui-hang` in design.css: fixed to the window, its button found by a CSS anchor, 8px
  inside the window's foot, scrolling. The logins and the extensions are lists of their own between a
  title and a last row that stay.
- **Why it was missed:** the panel's checks had two logins, or opened none with ten, in a window 700 high.
- **Guard:** shell/e2e/panels-scroll.cjs: every shell's panels with long lists, in windows 700 and 400 high.

## Go had extensions on and the engine had them off, on Android, 2026-12-28

- **Seen:** in the first Android build with extensions, before any release: the first question
  Go asked about them ended the app.
- **Cause:** Android passed none of the profile's flags to content, as docs/flags.md said, so
  the two sides read one flag differently.
- **Seam:** Go and the engine: a flag both read, which reached one.
- **Fix:** Android adds the flags' switches before content starts, as the Mac does
  (`core/cmd/lib/switches_android.go`).
- **Why it was missed:** no flag built into Android had mattered to content before.
- **Guard:** drive_android's `extensions_on_the_phone`: turned on in Settings, they are there.

## Every extension with a page was an invalid manifest, on Android, 2026-12-28

- **Seen:** in the same build: an extension with a page or a script was refused.
- **Cause:** our `ContentClient` was made as the browser started. Android declares the URL
  schemes earlier, as the library loads, so `chrome-extension:` was never declared and its
  addresses had no origin.
- **Seam:** engine and Chromium: when content first asks for our client.
- **Fix:** content makes it from its own hook, `MainDelegate::CreateContentClient`, on every
  platform.
- **Why it was missed:** the Mac asks for the schemes after the start, so the order never showed.
- **Guard:** the same part adds one from the store and opens its popup.

## The phone's bar came and went without end at a page's end, 2026-12-28

- **Seen:** by the owner, in native Mobile with the address at the foot: a flick up on a short
  page, and the bar kept coming and going. On Android 14 it did at the end of any page the
  flick reached, about ten times a second, long after the finger was gone. In web Mobile, a
  page left with less to scroll than the bar's height never brought its bar back, and one slow
  to draw its new size had the bar come and go too. Stable 0.3.20 had all three.
- **Cause:** the bar's room makes the page taller, and a page at its end then moves back up.
  Content reports that as a new direction, and native took it for the person's: the bar came
  back, the page got shorter and moved down, and the bar went again. Web let such a direction
  go for 300 ms from the resize, which a slow page outlasts; and content says each direction
  once, so the person's own, after, never came.
- **Seam:** engine and adapter: a page moved by its size, told as a page moved by a person.
- **Fix:** the engine keeps back a direction that comes while the page draws a new size, or
  just after, and sends it when a finger starts to scroll that way (`PageTab::Resizing`).
- **Why it was missed:** the rule was found for web Mobile and written in docs/shells.md, and
  native, drawn from the web shell's design, didn't take it. The driver scrolled only the
  middle of a very tall page, whose end no swipe reached.
- **Guard:** drive_android's `bar_at_a_pages_end`, in both Mobile shells: a page that scrolls
  less than the bar's height, a short one, and one slow to draw its new size.

## A question drawn in new colours took a tap before they had been seen, 2026-12-27

- **Seen:** by drive_android's question_redrawn on Android 14, in one of eight tries: a site's question
  in native Mobile was open as the phone went dark, and a tap on Allow this time that should have been
  too early was taken.
- **Cause:** as the phone goes dark or light, Android lays a picture of the old colours over the app and
  fades it out. The question drawn again under that picture started its half second as it was
  attached, not as it was seen. In that try it was attached 75 ms after the change, the fade ran from
  357 to 496, and the tap came at 691: 616 ms by the app's clock, with the new colours on
  screen for 334 at most. Over ten tries the fade ended 260 to 421 ms after the question was attached.
- **Seam:** Android's window: what the app has drawn isn't yet what the person sees.
- **Fix:** a question drawn again as the colours change waits a second (`Wait.REDRAWN`), and nothing that
  starts a wait again can make it end sooner than it would have. A phone whose fade ends more than
  half a second after the question is attached would still leave it less than half a second in sight.
- **Why it was missed:** the wait was written from the app's own clock, and nobody had asked when
  Android shows what the app has drawn. The part passed most of the time, and an earlier failure
  was put down to a tap Android had dropped.
- **Guard:** question_redrawn, whose taps wait for the fade to end: five runs of five on Android 14,
  and one each on 10, 16 and 17.

## A site's question for the location came twice, 2026-12-26

- **Seen:** by drive_android's page_location, on Android 16 and 17, once pages were told that the app
  was left. Android had refused the app the location, our sheet waited, and back from Android's
  settings with nothing turned on, Android's question came again over the sheet.
- **Cause:** Chromium drops a page's request for the location as the page is hidden, and makes it again
  as it is back. Go took that for a second question: it asked Android at once where the site was
  allowed, and else put the same question behind the one that waited. The answer to the first reached
  no page.
- **Seam:** engine and adapter: a request can end in the engine while its question is still open here.
- **Fix:** the same request again, from the same tab, page load and site, joins the one not answered
  yet and has its answer (`sites.Manager.Request`), as Chrome has it.
- **Missed:** the test left the app once for each page, and a new tab's page wasn't told of the first
  leaving. A tab left and come back to does the same, and nobody had tried that either.
- **Guard:** core/sites' TestTheSameRequestAgainJoinsTheOneThatWaits, and page_location: the sheet after
  Android's settings, the app allowed there, and the app left twice while the site's question waits.

## In native Mobile a new tab's card filled the page over a scene, 2026-12-26

- **Seen:** in drive_android's picture of native Mobile with a scene and one visited site: the card
  covered the whole page, and its Background row was gone, below the foot. It was so whenever the last row of
  sites or bookmarks wasn't full.
- **Cause:** a gap in that row was a plain View as high as its words need, and a plain View that wraps
  takes all the height it is offered. Without a scene the page scrolls and offers none. Over one it is
  stretched to the screen, so the card can sit at the foot, and offers all of it.
- **Seam:** shell layers.
- **Fix:** a gap has no height.
- **Why it was missed:** the part and the pictures had no visited site on the card in native.
- **Guard:** drive_android's new_tab_background visits a site first, and has Background right under it on
  the card, in both Mobile shells.

## Android's three buttons stayed dark on the dark theme's bar, 2026-12-26

- **Seen:** in pictures of three-button navigation in dark, both Mobile shells: Back, Home and
  Recents the same grey as in light, 3 to 1 on our near-black. The home line turned white.
- **Cause:** the window's style asks for dark buttons, for the time before Go gives the theme. That is
  kept on the window, and we asked for light ones by clearing a flag on our own view, which leaves
  the window's as it is.
- **Seam:** Android's window, its style and its views' flags.
- **Fix:** `BrowserWindow.java` sets both bars' icons on the window itself (WindowInsetsControllerCompat).
  Before Android 11 those are among the flags a page in full screen replaces, so they are set again
  as it ends.
- **Why it was missed:** the emulators use gestures, whose home line picks its own colour from what
  is under it.
- **Guard:** drive_android's navigation_buttons, with three buttons, in both Mobile shells: light,
  dark as the app runs, light again, and after a page in full screen in each.

## The Background panel's colour slider opened weaker than its colour, 2026-12-26

- **Seen:** by ux, in pictures of the panel on Dunes: web Mobile's slider muted with a tan knob, native's
  vivid with an orange one, for the same Sky. A drag right after opening made the sky as weak.
- **Cause:** the slider takes the picked part's strength when it has none yet, and in the web shells
  the panel started with the least one, 0.05, so the part's was first read when a part or a scene was pressed.
- **Seam:** shell layers.
- **Fix:** it starts with none, as native's (`backgroundPanel.js`).
- **Why it was missed:** the checks dragged the slider and read that a colour was kept, not which;
  and a soft part, as Peak's sky, looks nearly the same.
- **Guard:** behind.cjs, in every web shell: the slider is the same as the panel opens and once Sky is pressed.

## The native panel's switches had a track nobody could see, 2026-12-26

- **Seen:** in drive_android's pictures of the Background panel in native Mobile, light: a round knob
  with next to nothing behind it, so on and off were told apart by its place and colour alone.
- **Cause:** they are Android's own Switch with our tints, and it draws its track fainter than the
  tint it is given. Ours was the accent's soft tone, a thin wash already: 245, 251, 254 on white.
- **Seam:** shell layers.
- **Fix:** Background.kt draws the design system's switch, as the web shells do: an outlined track,
  filled when on, and a small dot. Its first drawing, never released, set the dot in with an
  InsetDrawable, which Switch seems to take for the dot's shadow: the dot covered the track's end and the
  track shrank. It is drawn whole now (Dot).
- **Why it was missed:** the panel's pictures were looked at for the scenes, joined small, and no
  check read a switch.
- **Guard:** drive_android's new_tab_background reads the track beside the sheet, and the dot
  inside it, in both Mobile shells.

## Aurora's moon lay low on the left, unlit, 2026-12-26

- **Seen:** by ux, in the pictures of the new backgrounds in dark: a dull grey disc low on the left,
  where the other scenes have a bright moon. It never moved, and was there by day too.
- **Cause:** a scene is given the time only if it has a sky, and sature took that for having a sun.
  Aurora has a moon alone, so it was drawn with no time: the start of the moon's way, at new moon.
- **Seam:** a library's answer that means less than its name.
- **Fix:** sature 0.2.1: a sun or a moon is a sky.
- **Why it was missed:** the scene's own tool draws it with a time, so it looked right there; the
  grey disc was in the app's pictures, and was taken for the moon as drawn.
- **Guard:** sature's TestAMoonAloneIsASky.

## Web Mobile's menu closed by the press that opened it, 2026-12-26

- **Seen:** by drive_android's new_tab_background, on Android 16: on a new tab in web Mobile, ⋮
  pressed once opened the menu's More page. By hand, a press as long as a finger's opened More,
  or the menu came and went and ⋮ seemed dead, with animations and without. In the published
  Dev too, and in every one since 2026-12-08.
- **Cause:** while the address is edited, as on every new tab, ⋮ and the tab count act as the
  finger goes down, as the bar drops from under it once the keyboard goes (92360a458). The
  lift's click was let go only if it came to the button. But the sheet lies under the finger by
  then, so it came to the dim behind it, which closes it, or to More, its last row, just where ⋮
  was.
- **Seam:** shell layers.
- **Fix:** Toolbar.svelte lets that one click go wherever it lands. The count shares the code and so
  the fix; it wasn't seen to fail without it.
- **Why it was missed:** the fix of 2026-12-08 was tested on the count alone, and in the mock with
  a press and a click given to the button itself, where a real lift doesn't always land. The
  driver's menu() pressed ⋮ again when nothing opened, and took it for a tap lost in drawing.
- **Guard:** press-opens-mobile.cjs: a real touch, down, a wait and up, on ⋮ and on the count while
  the address is edited, with animations and with them removed.

## A shell that went on measuring itself with nothing moving, 2026-12-25

- **Seen:** by background.cjs, in web Mobile: winding the page's clock forward by half an hour took
  over nine minutes. A probe then showed that a fade cut short left Standard, Curve and web
  Mobile asking for 16 to 20 frames a second, for as long as the window was open. That this is
  what held the test up is likely, not shown. What in ordinary use cuts a fade short, and how
  often, isn't known: a download's turning ring, the first guess, doesn't.
- **Cause:** while something moves, the shell measures its layout every frame, and it counted what
  moves by the events that say it began and ended. An element taken out of the page as it moves
  says so where the page no longer hears it, so the count never came back to none. And a layout
  measured between frames, as another tab is shown, forgot that a frame was already asked for: each
  tab shown while something moved added one more a frame, 3 to 7 after four.
- **Seam:** a shell is a page.
- **Fix:** sdk/regions.js keeps which elements move, and forgets one that is out of the page; and
  only the frame itself clears the mark that one is asked for.
- **Why it was missed:** nothing looks wrong. The layout goes to Go only when it has changed, so
  each frame's work was done and dropped, and no test looked at a shell at rest.
- **Guard:** quiet-frames.cjs: in every web shell, no frames are asked for at rest, after a fade
  that ended, and after one taken out of the page midway; and one a frame while something moves,
  with tabs shown meanwhile.

## A question about an extension that Escape didn't close, 2026-12-25

- **Seen:** by extension-marked.cjs, on the day it began to press as a question comes up, before
  the build with that question was out. Then in the real app, on purpose: pressed in the first
  12 ms or so after a question about an extension is drawn, it stayed open, and Escape no longer
  closed it. Each of the eight presses that fell there did that.
- **Cause:** a question takes the keyboard as it opens, and the window hears a frame later which
  part of it the question covers. A press between the two goes to the page, though the question
  is drawn there already, and the page takes the keyboard with it.
- **Seam:** the order in which each side hears of a thing.
- **Fix:** takeKeyboard in sdk/keyboard.js asks for the keyboard a second time, behind the
  layout that has the question in it. A press after that is the question's. The button that has
  the keyboard is focused again too if it lost its ring by the press.
- **Why it was missed:** the driver's presses wait until the window says the place is the
  shell's, and so did we when we thought of a press that comes too soon: we took it to land on
  the question. The first browser test that didn't wait had an empty tab behind it, which is the
  shell's too.
- **Guard:** extension-marked.cjs presses at once, before that wait, over Settings, in all five
  desktop shells, and looks for the keyboard; then it waits, and presses on the question itself.
  extension-updates.cjs waits too, so its presses are known to be on the question.
- **The same elsewhere:** a page's own dialog (an alert, a sign-in, a leave question) and a
  passkey's card took the keyboard once as they opened too. Found by reading, and they use
  takeKeyboard as well. page-dialog-keys.cjs holds the shell's next frame back, so its press
  surely comes first. A site's permission question never takes the keyboard, so has none to lose.

## A page opened from Standard's new tab didn't have the keyboard, 2026-12-25

- **Seen:** by the split view session, on a Mac while trying VoiceOver, and then without it. In
  Standard, an address typed on a new tab opened its page, and Space scrolled nothing: the keys
  went to the shell until the page was clicked. From the address field, and in Curve, Fox,
  Minimal and Terminal, the page had them.
- **Cause:** Go gives a page the keyboard when another tab becomes the active one. A new tab
  that loads an address is the active one already, so Go gave it nothing. The other layouts'
  fields, and Standard's own address field, ask for the page themselves as they are left; the
  box on Standard's new tab didn't.
- **Seam:** shell layers. What a shell must remember to ask for, one of its fields will not.
- **Fix:** the new-tab-keyboard branch. Go gives the page the keyboard as a load the person asked
  for starts in the active new tab, so no field has to ask (docs/windows.md, Focus is Go's). An
  extension's load there leaves it, as someone may be in the middle of a word.
- **Why it was missed:** the driver opens nearly every page of Standard's through that box, but
  asked which page had the keyboard only after a tab was closed, and its scripts talk to the page
  directly, with no key. The Go test covered a new tab, and stopped before an address went in.
- **Guard:** app's TestAPageLoadedInANewTabHasTheKeyboard and
  TestAnExtensionsLoadInANewTabLeavesTheKeyboard, and drive_first_app's "and its page has
  the keyboard", after the first address typed on a new tab.

## Nothing could be dropped on a page on a Mac, 2026-12-25

- **Seen:** by the ux session, with a real mouse in a test Mac. A page heard a drag of its own start
  and end, and never that anything was over it or dropped. So a file from Finder, a card on a board
  and a bookmark moved onto a folder all did nothing, in 0.3.17 and 0.3.18 alike.
- **Cause:** AppKit finds where a drag goes by itself. It takes the topmost view that accepts drags,
  and never asks our `hitTest:`, which is what sends a press to the page. Topmost was the shell's
  view, which lies over every page, so the shell got every drag.
- **Seam:** engine and adapter.
- **Fix:** the page-drags branch. A view of ours lies over them all (`PBDropView` in
  `window_mac.mm`), takes every drag, and passes it to the view a press there would reach. A drag
  that began in the shell stays with it: Standard's tabs carry their number as text, and without
  that a page that takes any drop was given the number.
- **Why it was missed:** we took the container's `hitTest:` for the one answer to what is under the
  pointer. The one check that dragged in a page with a real mouse asked only whether the app was
  still running afterwards, not whether anything landed.
- **Guard:** the VM's drags checks (`tools/vm/check.py`), with the real mouse and a file from Finder.

## Cmd+Q while macOS asked about reopening windows left the app for good, 2026-12-24

- **Seen:** by testing, on macOS 26.6.2 in a test Mac. The app had crashed just after a start,
  so the next start came with macOS's question, "it unexpectedly quit while reopening windows".
  Cmd+Q closed the question and not the app, and Cmd+Q did nothing from then on.
- **Cause:** macOS asks inside the app's launch, before the app's own loop runs, and the question
  runs a loop of its own. Chromium counts loops to know its own, and with none before it took the
  question's for it: the quit ended that one, and Chromium, sure it had quit, ran no task again.
  So no later quit could work either.
- **Seam:** engine and adapter.
- **Fix:** the mac-quit branch. A quit before the launch is over closes the question and waits;
  the app ends once it has launched.
- **What stays:** macOS still asks. Marking our windows as not for it to restore, the one setting
  Apple documents, didn't stop it, so we don't. And while the question is up, Quit in the app's
  menu and a quit from outside the app do nothing until it is answered, as before. Nor does the
  window's red close button: two real clicks left the window and the question as they were, and
  with no question one click closed the window (0.3.18 in a test Mac, 2026-12-25). Whether the
  button works once the question is answered is not tested.
- **Why it was missed:** every quit we test comes long after the launch, and macOS asks only when
  the last crash came within a few seconds of a start.
- **Guard:** drive_first_app's quit part, on a packed app in a test Mac. It makes macOS ask, checks
  that the question is up, and presses Cmd+Q.

## A crash of the app that a phone run passed over, 2026-12-24

- **Seen:** by the pop-out video session, on a trial build that was never released. The app
  died each time it was opened again from its small video window, and drive_android ended
  with "no Go panic or Chromium FATAL in Android's log", passed.
- **Cause:** that check read only what Go and Chromium write themselves. A segmentation fault
  is neither: Android writes "Fatal signal" for it, under libc. A Java exception that ends
  the app is "FATAL EXCEPTION", under AndroidRuntime.
- **Seam:** tooling and test machines.
- **Fix:** the android-crash-check branch. The driver reads those lines too, for every
  process of the app's, and fails the run on one, with its stack. libc cuts a process's name
  short, so the name comes from Android's own line on each process it starts. A page's
  renderer, in its sandbox, leaves no line from libc, only its crash report, whose first lines
  name it: the driver reads those too. What a run crashes on purpose passes by its process: one the driver ended itself, and
  one that logged chrome://checkcrash's own line.
- **Why it was missed:** the check was written for a Go panic, and its name says just what it
  looks for, but it was read as "nothing crashed". Most parts would notice the app gone from
  what they do next; one that only looks for a window to be gone passes on a dead app too.
- **Guard:** tools/go_panics_test.py, in tools/test.sh, with that crash's own lines, a
  renderer's, a Java exception and the crashes the parts make. A run that saw no process of
  the app's start fails, as it couldn't have seen one die either.

## A page opened in a new tab left the address field empty and focused, 2026-12-24

- **Seen:** in a picture of Fox from a real window, a script having opened three pages in new
  tabs: the page had loaded, and the address field had the keyboard and was empty.
- **Cause, read in the code:** a tab opened straight at an address was made, shown and only
  then loaded, and had no address until the engine said its load had started. A shell takes a
  tab with no address for a new tab. Fox's field took the keyboard, and as it was focused the
  address that came a moment later wasn't written in it. A link a page or another app opens,
  and a restored tab, had their address from the start.
- **Seam:** "no address" meant both a new tab and one whose load hadn't started. Go told them
  apart (`tabs.Blank`), and no shell could.
- **Fix:** the tab has its address before it is first shown (`bound` in core/tabs/tabs.go).
- **Why it was missed:** the mock engine starts a load at once, inside the same turn, so no
  shell on it ever saw the tab without its address.
- **Guard:** `TestATabMadeToLoadAnAddressHasItBeforeItsLoadStarts`, on an engine whose load
  never starts; it failed without the fix.

## With four pages shown, the mock heard nothing more from the shell, 2026-12-24

- **Seen:** in the first run of the split tests, a split's Take Out of Split and Separate All
  did nothing, and the pages stayed where they were when the sidebar was made narrower. The
  tab lists still followed what the test sent to Go itself.
- **Cause:** a browser keeps six connections to one host. Each mock page shown holds one for
  good, the feed of its state, and so do the window's page and the shell. Four pages took all
  six, so every send of the shell's after that waited for a free one, without an error. The
  real app has no such feeds: the engine calls the shell and takes its sends itself.
- **Seam:** tooling, the mock playing the engine's side over HTTP. No test before splits had
  more than two pages shown in one window.
- **Fix:** the tab-split branch. A mock page asks for its feed at a host of its slot's own,
  page0.localhost and on, all of them this computer (core/cmd/dev/mock_page.html).
- **Guard:** pbshell-splits.cjs, which takes tabs out of a split of six by its menu, and
  arshell-splits.cjs, which separates one of four.

## A security key asked for that could never be heard, 2026-12-17

- **Seen:** by the feature session, reading what passkeys do on Linux, then on 0.3.15 in a
  Debian VM. A site that wants a security key got "Plug it in and touch it", and so did a
  sign-in on a site with no passkey saved. The card was still there after 68 seconds, past the
  site's own limit of 60, with nothing a person could do but Cancel.
- **Cause:** a Flatpak sees only the devices its manifest names, and ours names the graphics
  card. A security key is a hidraw device, which needs all devices. And a phone needs
  Bluetooth, which the app can't reach there either. The engine had nothing to find and no way
  to say so, and Go drew the step as it does on a Mac.
- **Seam:** what a platform doesn't have.
- **Found with it:** words that named "this Mac" on Linux.
- **Fix:** the linux-passkey-no-key branch. The system says whether it can use a security key,
  on Linux from the sandbox's own /.flatpak-info. Where it can't, no card offers one, and a
  site that needs one gets a card that says so and ends its wait. A person who gives the app
  all devices has the steps as before.
- **Why it was missed:** the steps were designed and tried on a Mac, and the mock always had a
  key to offer. Linux's checks save and use our own passkeys, which work there.
- **Guard:** passkeys_own_test.go's two security key tests and passkeys.cjs's, with a mock that
  has no key, and platform_linux_test.go's TestAllDevicesInFlatpakInfo.

## An address typed in a burst lost letters, and opened another page, 2026-12-17

- **Seen:** by a feature session's test on Android 17: a long address typed by one `input text`
  into the phone's address field, while it completed a visited one, showed with one to eight
  letters missing. On one emulator 6 of 6 visited addresses lost some, and 2 of 6 new ones;
  0.3.15 did the same. On Android 14 none did.
- **Then with a simulated USB keyboard,** 2026-12-24, on Android 16 in web Mobile: long
  addresses that complete as they are typed, 60 ms from key to key, then Enter. 10 of 63 opened
  another page, one to five letters short; with the fix none of the same 63. On Gboard's own
  keys none of 300 lost a letter, without the fix. By `input text`, 1 of 50 did on the
  published 0.3.17.
- **The first counts were wrong, both ways.** Short random addresses hardly ever completed, and
  400 of them showed nothing. Then 25 of 100 long ones went wrong, and about half of those were
  the phone's: its buffer for a keyboard holds 64 events, 16 presses, and when Android falls
  behind it drops them all before any app sees them. Exactly 16 letters are missing then, and
  its log says "Detected input event buffer overrun". Any test that types long text by `uinput`
  can meet it: read the log after each try, set the try aside, let go of every key, as a lost
  let-go leaves a letter repeating, and type it again. 14 tries were set aside with the fix and
  14 without.
- **Cause:** Android 17's Gboard takes the field's completion away itself before it puts some
  text in. It moves the caret to the end and deletes as many letters as the completion had when
  it last looked. A letter that went in since makes that too many, and goes too. The field's own
  events showed it: in one run eight such deletes were the eight damaged addresses, letter for
  letter. Android 16's losses fit it; their events weren't read.
- **Seam:** the phone's keyboard, which edits a field by what it last saw there.
- **Fix:** the web-completion branch: web Mobile draws the rest of the address after what is
  typed, as native does, and the field only ever holds what was typed
  ([ux-guide.md](ux-guide.md), "Completing an address").
- **Tried before, and not merged:** the address-letters branch held back a delete, over a
  completion, that starts in a letter typed less than 150 ms before. Visited addresses still
  lost a letter in 1 of 10: a guess at time, where the completion's place was the fault.
- **Why it was missed, and then left:** the drives type short addresses, and nothing read a long
  one back. Once found it was written here as "no person has been seen to lose one", from 20
  tries on Gboard's own keys, with no other keyboard tried, and it was judged by the letters
  missing, not by the page Enter then opens. A drive's third ask going to /a, noted in go() on
  2026-12-03, was likely the same fault.
- **Guard:** mwshell.cjs holds the field to what was typed, by keys and by a composing keyboard,
  and Enter to what shows; drive_android's phone_completion does both Mobile shells.

## The driver ended the shell's renderer for the page's, 2026-12-16

- **Seen:** by release, in a gate's run on emu-29: drive_android's
  a_page_ended_in_the_background failed, the page never loading again back in front, in a part
  that had not failed before. It held a Stable while the app was looked at for it.
- **Cause:** the driver took the app's renderer with the lowest pid for the shell's, as the
  shell's starts first. Android's pids start again from low numbers after 32768, and they did
  between the shell's renderer, 32612, and the page's, 527. So it ended the shell's, which came
  back as it should, and the page, never ended, had nothing to load again.
- **Seam:** tooling and test machines. A pid says which process it is, not when it started.
- **Fix:** the drive-renderer-order branch. The driver orders the renderers by when each
  started, from its /proc stat.
- **Why it was missed:** it only goes wrong when the pids start again in the ten seconds or so
  between the two, once in tens of thousands of processes on an emulator left running.
- **Guard:** tools/renderer_order_test.py, with that run's pids, which fails on the old order.
  It runs in tools/test.sh.

## A notification clicked after Project B had closed, 2026-12-16

- **Seen:** by the feature session, in its trial of pushes on an emulator: a tap on a site's
  notification, the app having ended since it was shown, opened Project B and not the site's
  page. Ordinary alerts had it from their first day, on a Mac too.
- **Cause:** Go and the engine each kept a list of the notifications shown, in memory, and
  dropped a click on one not in it. A new run's lists are empty. Content had kept the
  notification, with its service worker, in the profile all along.
- **Seam:** what the system keeps longer than the app.
- **Found with it:** a site that tags its notifications gives them one id in every workspace it
  is open in, so a click could reach the same site in the wrong one, with another login.
- **Fix:** the late-taps branch. Go passes every click on, with the workspaces' ids, and the
  engine reads the site from the notification's own id and asks each workspace's storage when
  it kept it: the newest gets the click, as the system shows the last one. One a page showed
  itself, with no service worker, has no page left to hear it, so its click starts the app alone.
- **Why it was missed:** every check clicked a notification with the app that showed it still
  running, and the design said where a click goes but not what happens after the app has ended.
- **Guard:** drive_android's alerts_after_the_app, in Main and in Work with one tag, and
  check.py's alerts, after a quit; sites_test.go's
  TestANotificationOfAnEarlierRunIsClickedAndClosed.

## Clear cookies when the app quits cleared nothing with Main alone, 2026-12-16

- **Seen:** by the feature session, reading the code after its own copy of it crashed. With Clear
  cookies when the app quits on, and no workspace but Main, as most profiles are, a quit
  erased nothing. It was so from the switch's first day, 2026-11-18.
- **Cause:** Go names the workspaces to erase to the engine as one comma-separated text, and
  Main's id is the empty one. Main alone is then the empty text, which Chromium's SplitString
  takes for no list at all, so the engine had nothing to erase and quit at once. With a
  second workspace the text has a comma, and both are found.
- **Seam:** engine and adapter. An empty id is a value on one side and nothing on the other.
- **Fix:** the late-taps branch. Workspaces cross to the engine as a list with its length, so no
  id can be lost on the way.
- **Why it was missed:** the check on the real engine had two workspaces, to see that each is
  erased, and Go's tests see the list before it becomes text. The simplest profile was never
  tried.
- **Guard:** drive_first_app's quiterase, with Main and Work and with Main alone, which failed on
  the build before the fix.

## A phone's download failed as its Wi-Fi went, 2026-12-16

- **Seen:** while testing the fix below: a 40 MB download said Download failed within seconds
  of the phone going from Wi-Fi to mobile data, and stayed so once Wi-Fi was back. The app
  before that fix did the same.
- **Cause:** on Android content leaves resuming after a lost network to the embedder: its
  AutoResumptionHandler does nothing unless it is made and told of each download, as Chrome
  does. We never made it, so every interruption was an end.
- **Why it was missed:** the download checks stall, pause and end the app, but none took the
  network away. On a desktop content resumes by itself, and the docs said the same of a phone.
- **Seam:** engine and adapter: a duty Chromium leaves to the embedder, as below.
- **Fix:** the commit that adds `MakeAutoResume` (engine/android/downloads_android.cc), and a
  waiting state from the engine to every place a download shows (daily-driver.md, "Its
  network goes").
- **Guard:** drive_android.py download_waits_for_its_network: Wi-Fi goes in the middle of a
  download, and it waits, asks the server for nothing over mobile data, and arrives whole.
- **Known limit:** one the app's end cuts short still needs Retry.

## Every page on a phone heard it was offline, 2026-12-16

- **Seen:** by him, on his Galaxy A55: a site he uses failed to open with ERR_FAILED in 13
  milliseconds, at every reload, with the phone online. His report had no network events for
  the failed load.
- **Cause:** the site has a service worker, which answers from its cache alone when
  navigator.onLine is false, and the page wasn't in it. In our Android app navigator.onLine
  was false on every page and every start, since the first Android build. Content makes its
  network notifier at start, and on Android it can only make the one that hears Android's
  networks if the embedder names it. Chrome, WebView and content shell each do; we never did,
  and nothing says so: content quietly makes one that starts at no connection and waits to be
  told otherwise, and no one tells it. Most sites never ask, so they worked.
- **Not the cause:** the log's "Child process's classpath doesn't match, but main process's
  package hasn't changed", ten times in his report. It is in healthy runs on Android 17 too,
  beside pages that load; it is no sign of a broken renderer.
- **Why it was missed:** the Java half was copied from content shell, and the C++ half, one
  line in its browser_main_parts, was not. No check ever read navigator.onLine on Android: web_apis checks
  that calls are answered, not that this answer is true.
- **Seam:** engine and adapter: a duty Chromium leaves to the embedder, and says nothing of
  when it isn't done.
- **Fix:** 9f62d2d26 on android-online-state: BrowserMainParts names the factory, and
  Java's watch on the networks starts once native is up, as Chrome's does.
- **Guard:** drive_android.py pages_hear_the_network: a page hears it is online on a plain
  start and on one whose process began in the background, offline as the phone's networks go
  off, and online as they come back.

## A test that threw left its server running, 2026-12-16

- **Seen:** a mock engine still running hours after a whole mock run, its parent gone. In
  that run settings.cjs had waited 30 s for a row and thrown.
- **Cause:** an uncaught throw ends Node, but not the server it started. lib.cjs kills its
  server then; settings.cjs and picker.cjs start servers of their own and didn't.
- **Seam:** tooling, a test's server outliving the test.
- **Why missed:** the server is stopped on a test's last lines, which a pass and a failed
  check both reach. Only a throw skips them, and nothing looked for servers after a run.
- **Fix:** both kill their server in process.on('exit'), however the test ends.
- **Guard:** none of its own. A small script with a stand-in server left it running without
  that line and ended it with it. A test that starts its own server needs the line too.

## The download bar's test hold that was a tap on a quiet Mac, 2026-12-15

- **Seen:** mwshell.cjs, in the download bar's part, now and then could not find Pause
  after the bar was held through its pictures, and the run ended there with no FAIL line.
  Twice in single runs under load, never in a gate; then three runs in three on a quiet Mac.
- **Cause:** the test pressed the bar's name, ran its checks and took its pictures, and
  lifted. The bar takes a press on its name shorter than half a second as a tap, which opens
  Downloads, where the bar hides. The hold was only as long as what the test did inside it:
  under load that took longer than half a second, and on a quiet Mac it took about 360
  milliseconds, so the lift was a tap.
- **Seam:** tooling and test machines. A test's own timing changed with how busy the Mac was.
- **Fix:** the dl-hold-diag branch. The hold lasts the shell's own hold time, ui/holdName.js's
  HOLD, now the one number the bar uses too, and a fifth of a second more. Its check reads
  what the shell heard from the shell's window, not through the bar, and names the page
  and any sheet open when the bar is gone.
- **Guard:** mwshell.cjs's "let go, it is still there, with Pause", which on a quiet Mac
  failed on the old hold every time, and now says what took the bar if it goes again.

## A new profile went an hour without block lists, 2026-12-15

- **Seen:** by the tester, in gate-dq's basics on 2026-12-14: area 43 failed with "the test
  lists didn't load in 90 s: errors [blocking: the manifest isn't signed with the lists'
  key]". The Lists workflow had replaced the manifest at 09:38 UTC, inside the check's window.
- **Cause:** the release's manifest and its signature are two files, and GitHub can't
  replace a release's file in one step: gh's upload deletes the old file, then uploads the
  new. So in each publish a new manifest can stand beside the old signature, or one of the
  two be missing. (We thought for a second or two; it is up to a minute, as below.) The app took that as a manifest not ours, rightly,
  and then waited for its next hourly check: a profile with lists kept them, and a new one
  had none for an hour. It was always so, but rare while GitHub ran the workflow two or
  three times a day. Since 2026-12-09 a watcher starts it each hour, and the feature session
  that made it hourly didn't think of who reads the release while it changes.
- **Seam:** GitHub as our only server. Nothing there changes two files together, or even one
  without a moment's absence.
- **Why a retry, not one signed file, as we saw it then:** a single file would still be
  deleted before its next is uploaded, so the gap would be a 404 in place of a bad signature,
  with the same hour's wait. Wrong by half: it needs both, as below.
- **Fix, the first:** the lists-ask-again branch. core/blocking asks again after five seconds, three
  times, for a manifest that isn't signed or is missing with its signature, before the
  hour's wait. And the workflow deletes a list's file one run after the manifest stopped
  naming it, not in the same run, so an app that took the manifest a moment before the new
  one still finds its lists.
- **Again, 2026-12-16:** gate-sg's run on the Android 10 emulator failed the same way, with
  the retry in. Four asks over fifteen seconds all met a pair that didn't match, the last
  three after both files were up.
- **Cause, measured 2026-12-17:** GitHub goes on serving a replaced file's old copy, each file
  for its own time. After one publish the new signature came with the old manifest for 45
  seconds, until 57 seconds after the upload; after the next the two changed together. The
  minute is what we saw, not something GitHub promises.
- **Why it was missed:** the second or two was reasoned from how the upload works, and never
  measured on GitHub. The test's release had the same guess in it, so the retry passed.
- **Fix, the second:** the lists-one-file branch. The release also has `manifest.signed`, the
  signature and the manifest in one file, and the app reads only that. An old copy of it is
  still a matching pair, however long GitHub serves it. The retry stays for the moment the
  file is missing. Apps up to 0.3.16 read the two files, and can still meet this.
- **Guard:** core/blocking's TestAManifestMissingForAMomentIsAskedForAgain and
  TestAManifestThatCantBeTakenIsLeftToTheNextHour, on a release that has only the one file;
  tools/lists' tests, which check the one file against the two on every publish; and
  tools/lists/prune_test.sh, which holds the workflow to uploading the manifest last and to
  keeping the files of the manifest in the release.

## The saved logins' bar left behind by the keyboard, 2026-12-14

- **Seen:** by Sudipta on his phone, in the web Mobile shell: "The autofil stuff stays there
  have to click somewhere in the page cannot swipe it off". The bar of saved logins at the
  page's foot stayed with the keyboard gone, over the page, until he tapped the page.
- **Cause:** the bar went only when a login was picked, Manage was pressed, or the page said
  its field was left. Closing the keyboard, with the back key or the keyboard's own, leaves
  the field focused, so the page says nothing, and the bar stayed. Chrome's keyboard
  accessory is there to extend the keyboard and is hidden when the keyboard closes; ours
  had no such rule, and no gesture of its own to close it.
- **Seam:** the phone's keyboard: what is there for the keyboard has to go with it.
- **Fix:** the bar steps away when the keyboard goes down by itself and comes back with it,
  as Chrome's does; a touch on the bar, which takes the keyboard down to pick a chip, keeps
  it. With the keyboard down, the back key or a swipe down closes it, the swipe following
  the finger as the download bar's does (shared `ui/swipeAway.js`), over the toolbar while it
  is dragged, so its fade once letting go would close it stays in sight.
- **Why it was missed:** the bar's tests brought the keyboard down only from a finger on a
  chip, where the bar has to stay; none closed the keyboard and looked for the bar after.
- **Guard:** password-fill-mobile.cjs: the keyboard going down by itself takes the bar,
  coming up brings it back; the back key closes it; a short swipe eases it back, a sideways
  one leaves it, a swipe past half its height fades it and closes it.

## Page scripts heard as extensions changed, 2026-12-14

- **Seen:** read from the code by a cleanup audit of the repo, then shown on a Mac build of
  main: with the Extensions flag on, a sign-in page's password field brought no list of saved
  logins. The same drive with the flag off filled as always.
- **Cause:** two of the engine's events had the same number, 50: a page script's message,
  which the form script and translate send, and the extensions' "changed". Go hands a number
  to the extension events first once the flag is on, so every page script message went to
  the extension manager as "changed", and filling and translate heard nothing.
- **Seam:** engine and adapter: the event numbers, kept by hand in two headers and two Go
  files, with nothing checking that they differ.
- **Fix:** "extensions changed" is 57, free on both sides.
- **Why it was missed:** the extensions took 50 to 56 on 2026-11-11, in a header of their own
  that only a build with extensions includes; saved logins' fill took 50 on 2026-11-22, the
  next free number in pb_abi.h, read there alone, and page scripts kept it. Every filling and
  translate test runs with the flag off, and the extensions drive never fills or translates.
- **Guard:** core/abi's TestNoTwoEventsShareANumber, run by the mock's Go step with the
  extensions tag, fails on any number used twice, in Go or in engine/abi's headers. The
  desktop drive's fillingext part fills with the flag on; on main it failed, its list never
  shown.

## A resumed download taken for a new one, 2026-12-13

- **Seen:** on a phone emulator, a plain download whose connection dropped showed
  "Cancelled", not "Failed"; another went on as "big-video (1).mp4". Looking for why Retry
  "gets stuck" on a phone, from Sudipta's report.
- **Cause:** Chromium resumes a download whose connection drops by itself, and asks the
  embedder for its target again each time it resumes. Go took that for a new download of a
  file already downloading: it held it and asked "is already downloading", and any answer
  but Download again refused it, which Chromium calls cancelled; when let through, its own
  file counted as taken, so it was named " (1)". Chrome's delegate answers a target it already
  gave with the same one.
- **Seam:** engine and adapter: a duty Chromium leaves to us, answering a resumed download's
  target as it was.
- **Fix:** a download the engine already placed goes on in its own file, with no question
  (`downloads.Manager.Resuming`, before `holdRepeat`).
- **Why it was missed:** every download in the tests ran to its end; none dropped and was
  resumed, and the mock engine never asks for a target twice.
- **Guard:** core/app's TestAResumedDownloadKeepsItsFileAndIsNotAskedAbout asks for a running
  download's target again: it was held, now it is its own file.

## Save offered to a page that wanted a security key, on 160, 2026-12-13

- **Seen:** on the first Chromium 160 build, the real app's passkey part: a page making a
  passkey on a key apart from the device (authenticatorAttachment "cross-platform") was
  offered Save in Project B, not the step for a security key or a phone. Never released.
- **Cause:** since 160, content starts the discovery we give it, which finds our own
  authenticator, for every request, and leaves out ours only when one is chosen. The
  adapter took "ours was found" to mean "ours may be offered". On 158 content started ours
  only where this device was among the request's transports.
- **Seam:** engine and adapter: what content's delegate is told, read as a promise it no
  longer makes.
- **Fix:** on chromium-160, `PasskeyRequest::OnTransportAvailabilityEnumerated` doesn't offer
  ours when the page asks for a cross-platform key. A first fix that read the request's
  transports took Save from every page: content leaves this device out of them whenever it
  has no platform discovery of its own, which is always so for ours.
- **Guard:** drive_first_app's passkey_checks, "and one that wants a key apart from the
  device gets the key step", which caught it, and its checks that other pages get Save,
  which caught the first fix.

## The first Chromium 160 build sat still for six hours, 2026-12-13

- **Seen:** moving to Chromium 160, the Mac build stopped doing anything near its start: four
  resource steps (grit) at 0% CPU for six hours, while the build's log kept growing. Ops saw it.
- **Cause:** 160's grit sends each resource to zstd through a pipe and reads the compressed
  copy back through another, and on this Mac (macOS 26.7.3) that stalls both ways: grit
  blocked writing, zstd blocked writing back. A small script did the same about one run in
  three, with Python 3.9, 3.11 and 3.14 alike and with cat in zstd's place, and under a build's
  load every grit step stalled. 158's grit never piped resources, so 158's builds never met
  it, and Chromium's main branch has the same code. The two security agents this Mac runs may
  be why; that isn't shown. Separately, grit forks workers while its threads run, and a forked
  worker can wait for ever on a lock: Chromium's own switch turns that off.
- **Seam:** tooling: a build step that waits on another program with no limit, and a watcher
  that took a growing log for progress, though siso prints a dot every 30 seconds while it
  waits.
- **Fix:** on chromium-160, our one patch to Chromium, to grit, not the browser:
  tools/chromium-patches/grit-files-not-pipes.patch hands the data in temporary files, and
  tools/build.sh puts it in before each Mac build. It sets GRIT_DISABLE_MULTIPROCESSING=1 too.
  Killing a stuck zstd and building again was tried first; under load every pass stalled again.
- **Guard:** tools/chromium-upgrade.sh stops a build in which siso has finished no step for 30
  minutes and lists what was still running (it caught the second stall), and build.sh stops
  when the patch no longer applies to a new Chromium (docs/chromium-upgrade.md, "Our
  patches").

## A phone's address bar read as a line, under a fake cutout, 2026-12-24

- **Seen:** on Android 10 with the emulator's fake cutout on, the drive's tap on web Mobile's
  address field focused nothing, and the suggestions part never started.
- **Cause:** there Android 10's uiautomator cuts every box it reads at the screen's height less
  the bars, with the cutout taken off twice: on a 2400-pixel screen everything ended at 2148,
  not 2274, in Android's own Settings and launcher too. The address bar read as a line one pixel
  tall, and a tap on its middle fell on its edge. The app draws and takes touches in the right
  place.
- **Seam:** tooling and test machines.
- **Fix:** the drive taps the field where it is drawn (`type_in_bar`).
- **Guard:** the same part run with the cutout on. Before calling a wrong box ours, read
  Android's own apps the same way.

## A Linux build sat still on one grit step, 2026-12-24

- **Seen:** the first Linux build on 160.0.8195.60 stopped at step 13,690 of 30,301, with nothing
  running. One grit step, webui_resources, had slept since the build's first minute, at 0 s of
  CPU; the build went on around it for an hour and three quarters, until all that was left
  needed it.
- **Cause:** 160's grit compresses resources on eight threads, each starting zstd. Container
  pb's Python is x64 under Rosetta, and there the whole process stops in the kernel's PI futex
  wait (`rt_mutex_schedule`), as Go's tools did before `asyncpreemptoff`: Rosetta's own lock is
  the likeliest, not shown. That step alone, five at once on six cores, hung in 14 of 23 runs.
  With the Mac's files-not-pipes patch it hung in 3 of 92, in the same wait with no zstd left
  running; with no threads as well, in 0 of 70, and with no threads and the pipes kept, in 0 of
  70. One at a time it never hung in 40, so a quiet try shows nothing. The pak was the same,
  byte for byte, every time.
- **Seam:** tooling: the Mac's fix for the same grit step (2026-12-13) went into the Mac's build
  alone. The container's builds had passed, so nobody asked whether they could stall too.
- **Fix:** `tools/chromium-patches/apply.sh` puts the patches in for all three builds, and in
  the container also `rosetta/grit-no-threads.patch`; both scripts there set
  `GRIT_DISABLE_MULTIPROCESSING=1`, as the Mac's does. That step takes about 14 s, not 5.
- **Guard:** a patch that no longer applies stops the build, in the container too. Nothing in the
  build itself ends a step that hangs: whoever waits on a container build watches
  `siso_localexec`, and ten minutes without a line is a stall.

## A stream's parts cancelled for their referrer, 2026-12-10

- **Seen:** on a phone, a video site's stream failed every time with "the connection
  stopped", before and after its parts were asked for as its player asks. The report of the
  failed download, new that day, named the error of each try: `ERR_BLOCKED_BY_CLIENT`, at
  once, from our own app, the host never asked.
- **Cause:** the engine's fetch sent the download's page as its referrer, under the web's
  default policy, which allows only the page's origin to another site. The network service
  checks a request's referrer against its policy before it sends it, and cancels one that
  says more, with that error. A download's page is the referrer Chromium gave its link, cut
  by the page's own policy: our test pages had none, so theirs was the origin already, and
  every check passed; the video site gives its whole address, so its download's page was
  that address, and every part was cancelled.
- **Seam:** engine and adapter: a rule Chromium checks only at run time, a request's
  referrer within its own policy, met only by an address a stricter page never gives.
- **Fix:** the fetch computes its referrer from the page's address under the policy it
  sends, as Chromium does for a page's own request (`URLRequestJob::ComputeReferrerForPolicy`):
  the whole address to the page's own site, its origin to another.
- **Why it was missed:** the fetch's test pages, and the reasoning about them, took a
  download's page as an origin; nothing asked what a page with another policy hands over. A
  failed download had no report until that day, so the error itself was never seen, and the
  first fix, the CORS request, guessed at the host.
- **Guard:** the desktop drive's stream page gives its whole address, as the video site's
  did, and `stream_checks` checks that each piece reaches the host with the page's origin
  alone as its referrer: the old fetch's pieces never reach it.

## Settings zoomed by itself, found, 2026-12-10

- **Seen:** about eleven times since 2026-11-19, on the Android 10 emulator, in the phone's
  sync and passwords runs. Each time the app had just been started cold by a sync link, and
  Settings stood four times its size, so the run's next tap landed on nothing. In gate-cs the
  sync passphrase Dialog was zoomed so far that Turn on sync was never in sight, and the run
  said its backup code "never showed". The other runs passed.
- **Cause:** the `tab.page_scale` line caught it. Settings' tab went to a scale of 1 with its
  view 1 by 1, and to 4 as the view came back to 412 by 795. A shell's first layout, sent as
  it mounts and before Go's state reaches it, lists no tab. For no page the phone's window
  set the pages' margins to the whole window, and as a shell measures in whole CSS pixels
  and the window is 411.43 wide, the margins left each page a pixel. A page of ours that
  happened to be laying out in those few milliseconds, as Settings is when a link opens it
  at a cold start, was laid out a pixel wide, and Chromium, keeping what showed as the page
  widened again, zoomed it in to the most it allows, four times. A layout with no tab comes
  at other times too, as a tab closes, and the runs' logs show pages a pixel wide then; but
  only at a cold start was a page of ours laying out in that moment.
- **Seam:** engine and adapter: a page sized to the shell's layout before the shell knew
  which tab it shows.
- **Fix:** a layout that shows no page now hides the shown page where it is, at its size,
  and the next layout that shows it brings it back (`BrowserWindow.setLayout`).
- **Why it was missed:** the margins were written for a page rectangle, and nobody asked what
  they do with none; the 1-pixel page was invisible, which looked like hiding it. In November
  and December the zoom was read as the keyboard's and then as a rescale nobody could make
  happen, because nobody had a line from the moment it happened; the line added on
  2026-12-02 named it at its next showing.
- **Guard:** half a guard. The phone's sync run now checks, after each cold start, that no
  page of ours was zoomed without a touch, so it fails on this with its own words rather than
  as a step that never showed; it can't make the race happen, so it fails only on a run that
  meets it. The November rule on fields stays, for its own reason: Android's small zoom
  around a field taking focus with the keyboard up, which our pages never make
  (design.css). That rule never stopped this zoom.

## A page Android ended in the background called Crashed, 2026-12-09

- **Seen:** on a Samsung A55 with Android 17, Sudipta left the app for 18 seconds just after
  a page loaded. Android ended both renderers for memory: the shell's, which came back by
  itself, and the page's. Back in the app, the page was marked Crashed and waited for a
  Reload.
- **Cause:** every death of a page's renderer marked its tab Crashed. On a phone, Android
  ends a background app's renderers whenever it wants their memory, and that is no crash.
  Chrome on Android tells the two apart by where the page was, not by why it ended: hidden,
  or the app not in front, the tab only needs a reload; in front, it shows its crash page.
- **Seam:** Android's process lifecycle: an end that isn't a crash, of a child this time.
- **Fix:** page_tab.cc copies Chrome's rule (TabWebContentsObserver). A page whose renderer
  ends while it is hidden, or while the app isn't in front, is set to need a reload and
  gets no notice. Content reloads it from its history entry as it is shown again, so its
  scroll and form come back, and the app coming back in front reloads one shown all along,
  as Chrome's TabImpl.show does. Killed in front, it is still Crashed.
- **Guard:** drive_android's a_page_ended_in_the_background: a page scrolled and typed
  into, Home, its renderer killed, back in front: it loads again by itself, scrolled and
  holding its text, with no Crashed. the_page_renderer_dies still kills one in front and
  wants Crashed.

## The block lists stopped updating for three days, 2026-12-09

- **Seen:** by nobody for three days. Found on 2026-12-09 while reading the lists release
  for other work: its manifest was of 2026-12-06 23:28 UTC, and the Lists workflow's five
  scheduled runs since had each failed. Every copy of the app kept the block lists and the
  Safe Browsing lists of the 6th.
- **Cause:** GitHub refuses uploads to a release past about 180 in a minute, "You have
  exceeded a secondary rate limit", and the workflow uploaded five at a time with no pause.
  A list that changes sends about ten files: itself, a patch from each of its last eight
  versions, and the archive of those. The workflow is scheduled hourly, but GitHub starts
  it every six to fifteen hours, so many lists change between runs. Up to the 6th a run
  sent about 110 files in 18 seconds and passed. On the 7th, nine hours after the last, 21 lists
  had changed, and the upload was refused at 31 seconds. A failed run publishes no
  manifest, so the next run found more lists changed and sent more: 29 by the 9th. And
  each failed run left the files it had sent, which only a run that passes deleted: the
  release reached 999 files of the 1000 GitHub allows, so a run that got past the first
  limit would have met the second.
- **Seam:** GitHub as our only server. The upload step was written for an hourly run with a
  few lists changed, and the limit shows only when many change at once.
- **Why three days:** a failed scheduled run tells only GitHub's own mail. No session reads
  the workflow's runs, and the release check, tools/lists-vs-brave.py, printed each Safe
  Browsing list's last change but flagged one only after seven days.
- **Fix:** the lists-upload-pace branch. The workflow uploads forty files, then waits half a
  minute, and a batch that is refused waits two minutes and goes again, three times. Before
  uploading it deletes the files that neither the manifest in the release nor the new one
  names, a failed run's leavings (tools/lists/prune.sh).
- **Guard:** tools/lists-vs-brave.py, which release.sh runs at every publish, now says when
  the release was last published, and in capitals when that is a day or more ago;
  lists_vs_brave_test.py holds it to that. docs/releasing.md tells the releaser to send it
  to the orchestrator. And a watcher on a machine of the owner's reads the release each hour
  and tells his phone when it is more than three hours old or the last run failed
  ([blocking.md](blocking.md), Building and publishing them).

## Certificate checks failed when a public test host went away, 2026-12-08

- **Seen:** gate-om's phone drives failed a_certificate_view: untrusted-root.badssl.com
  answered ERR_CONNECTION_RESET for both shells on emu-29 and mkshell on emu-37, minutes
  after the same host had loaded, and again on a rerun; curl from this Mac timed out on one
  try in six. The APK's network and TLS libraries were the published Dev's, to the BuildID.
- **Cause:** every certificate that fails, on the desktop and the phone, came from
  badssl.com, someone else's public server, loaded once. When it reset or went quiet, the
  check failed on its network, not on the app.
- **Seam:** tooling and test machines: checks that lean on a host we don't run.
- **Fix:** on r4-local-certs: tools/test_certs.py makes a self-signed certificate and a root
  nobody trusts for each run, and serves them on this Mac: to the desktop by
  --host-resolver-rules, to a phone as its proxy through adb reverse. Those cases no longer
  touch a public host. An expired certificate and one for another name stay on badssl.com,
  as only a root the device trusts gives those errors, and a load there that fails before
  any certificate comes says SKIP with why, after two more loads on a reset; a gate isn't
  failed by a SKIP, but a batch that touches certificates sees them run before it publishes
  (roles/release.md). The phone keeps one badssl.com load as an info line.
- **Guard:** the checks themselves. Proved on the official gate-om app and APK: every check
  passed on the local certificates; with badssl.com mapped to a closed port, both public
  cases said SKIP and the run passed. Moving to a short local certificate also showed a
  sheet bug the long public chain had hidden: mwshell's certificate sheet cut Copy all at
  the screen's bottom (sent to ux).

## Failure reports on the Mac had no net log, 2026-12-07

- **Seen:** the tester found "(no net log is kept)" in a failed load's report on the Mac,
  where the reports promise the net log's account of the request. app.log said "net log:
  ERR_INSUFFICIENT_RESOURCES", and every drive profile's netlog-0.json was empty. It
  happened on every start on the Mac, and never on Linux or Android.
- **Cause:** the net log asked Chromium's exporter to keep itself to 20 MB. To do that the
  exporter first makes a scratch folder in the temp folder, inside the network service. On
  the Mac that service always runs sandboxed, and its sandbox lets it write only under the
  copy's folder, so the folder was refused and the log never started. Linux doesn't
  sandbox the service by default, and Android's runs in the app.
- **Seam:** engine and adapter: a Chromium piece whose default needs a folder our sandbox
  doesn't give, failing in a warning no check read.
- **Fix:** on mac-net-log: the exporter runs unbounded, and the engine looks at the running
  file's size every 10 seconds; once past 10 MB the log goes on in the other file, so the
  two keep about 20 MB (engine/browser/net_log.cc).
- **Guard:** drive_first_app.py's failed_load_checks, in the crashes part: a refused load's
  Details must have the net log's account of the request. Nothing on the desktop read a
  report's net log before; only Android's a_failed_load_has_details did.

## A published Mac build's crash reports had no message and no symbols, 2026-12-08

- **Seen:** the crashes part's report check failed on a published Dev copy only: a
  renderer's CHECK left a dump with the process and the frames, but no "Check failed"
  message. The same check passed on every local and gate build.
- **Cause:** a published Mac build is Chromium's official build, and there a CHECK crashes
  at once and writes no message, to keep the code small. Its libraries ship stripped, and
  the unstripped copies Chromium leaves in out/rel went with the next release build, so
  such a report's frames could never be named either. Android and Linux ship builds that
  aren't official, and keep the message.
- **Seam:** tooling and test machines: no gate ran the official build. A gate's app came
  from plain tools/build.sh, so only a published copy behaved this way. From the gate after
  gate-mn, a gate's app is built with RELEASE=1, as published.
- **Fix:** on mac-symbols: release.sh keeps a published Mac build's unstripped copies by
  version, each checked against the shipped binary's UUID, so tools/symbolize.py names its
  frames. On check-message-official: the driver's checkpage says whether the build writes
  CHECK messages, and the check asks for one only then.
- **Guard:** drive_first_app's crashes part, in every gate's desk run on its official app:
  the report has the process and the frames, and no Message line.

## A site with HTTP/3 off was looked up outside Secure DNS, 2026-12-07

- **Seen:** on a phone with Secure DNS set to Secure, a site failed with a QUIC error, and
  after HTTP/3 off for it, through the app's tunnel, its connection closed just after the
  TLS hello. Proven on an emulator whose own DNS lied about a test host: direct, the host
  loaded over Secure DNS; with HTTP/3 off for it, the load failed, and the lying DNS server
  had been asked. Turning HTTP/3 off quietly took the site off Secure DNS: a privacy leak,
  and on a network whose DNS blocks, a failure.
- **Cause:** Chromium hands a proxy the host's name, not an address, and the tunnel dialed
  that name with Go's net.DialTimeout, which asks the system's resolver, never Secure DNS.
- **Seam:** the engine and Go: a duty Chromium leaves to a proxy, the lookup, taken up in
  Go without the engine's Secure DNS.
- **Fix:** on tunnel-secure-dns: the tunnel looks a name up only through the engine, the new
  resolve_host and PB_EVENT_HOST_RESOLVED, the profile's network context's ResolveHost, so
  with the same Secure DNS, mode and cache as a load. A name it can't find is refused, never
  tried another way, and the tab shows ERR_NAME_NOT_RESOLVED, as without the tunnel.
- **Guard:** core/tunnel's TestItLooksNamesUpOnlyThroughItsResolver asks for a .invalid
  name, which no system resolver has and the test's resolver answers: the old tunnel,
  dialing the name, failed it with 502. core/app's TestTheTunnelLooksSitesUpThroughTheEngine
  goes through the mock engine and checks the name's error on the tab. drive_android's
  http3_off_for_a_site loads a host the emulator's own DNS answers falsely.

## A wrong clock's warning that timed out on a phone, 2026-12-07

- **Seen:** on an Android emulator dated 2020, on the office network, example.com said it
  took too long to answer after 30 seconds, instead of "Your clock is behind". Found by the
  wrong-clock part of the Android drive.
- **Cause:** under a wrong clock no certificate path is valid, so Chromium's verifier goes
  on looking for another one: it fetches the issuers the certificates name, over plain
  http. The office network drops port 80 without a word, so each fetch waits 10 seconds,
  and the TLS handshake's 30-second limit ends the page first. Today's Chromium does the
  same on the same network: its net log ends the page at 30.0 seconds, as ours does, and
  only its auto-reload of error pages (components/error_page) shows its clock page later,
  from the verifier's answer that came meanwhile. In our app, Try again does the same.
  Where port 80 is refused, as on most networks, the fetches fail at once and the warning
  shows at once. Our first reading, that Android's own verifier did the fetching, was
  wrong: the app was already on Chromium's.
- **Seam:** none of ours: Chromium's behaviour on a network that drops port 80, met by a
  test that assumed a network that refuses it.
- **Fix:** none in the app (decided 2026-12-07). A person on a network that drops port 80
  still sees "took too long" under a wrong clock, until Try again; whether the app reloads
  failed pages by itself, as Chromium does, is an open decision. The drive refuses port 80
  on the emulator while the clock's part runs, so it tests the warning, not the office
  network; that rule fixes nothing for a person.
- **Guard:** drive_android's a_wrong_clock: the clock's warning within 30 seconds of the
  bare name, with port 80 refused.

## The driver's stats went unanswered, 2026-12-07

- **Seen:** in gate-ce, in Linux headless twice and then in the Mac app run: the driver's
  stats command got no answer within 60 seconds, in browsing_checks. Every check before it
  passed, and so did the parts after it.
- **Cause:** stats times a tab's DidChangeVisibleSecurityState a million times, twice.
  The certificate work made that call word the page's whole certificate chain as JSON,
  parsing each certificate and hashing it, before asking whether anything had changed. On
  an https tab, at over 30 microseconds a call, the two loops ran past the wait. A person's
  tab paid the same cost on each security change of a page, far less often.
- **Seam:** engine and adapter: a content callback that comes often, doing work on each call
  that only a change needs.
- **Fix:** on cert-stats: the tab keeps the certificate itself, compares it by its bytes,
  usually the same object, and words it as JSON only when it changed
  (engine/browser/page_tab.cc, ReportConnection).
- **Guard:** browsing_checks' stats, with its 60-second wait, on Linux and the Mac: a
  hooked call now takes under a microsecond.

## An http address was called secure until its page loaded, 2026-12-07

- **Seen:** in the release check of HTTPS first, the real Mac app, right after Continue to
  site on a site with only http: the tab's address was the http one, with no warning over
  it, but its connection still said secure and its title was the site's name, not the
  page's. A person would see the address with no Not secure beside it, and the site panel,
  opened then, would say the connection is secure, for as long as the http page took to
  load. No lock showed; no shell draws one.
- **Cause:** Go moves the tab's address to the http one as soon as the https try fails,
  before any page commits, while the tab's connection was only the engine's word on the
  page shown, which was still the https page before it. The engine speaks again only when
  its page's state changes, at the commit. Under the warning itself it was the same.
- **Seam:** a page's own navigations: what Go says before a commit next to what the engine
  says of the page still shown.
- **Fix:** on https-first-conn: the tab keeps the engine's word apart, and Connection is
  made from it each time the tab changes, an http address's always insecure (core/tabs,
  `changed`). Going back to the https page is secure again with no new word from the
  engine, whose page never changed. And check_basics 49 waits for the page to commit, its
  title and its connection, not for the address to change first.
- **Guard:** core/tabs' TestAnHTTPAddressIsNeverSecure feeds the sequence itself: an https
  page the engine called secure, the http try that fails, Continue to site and the http
  navigation's start with no commit, then back. It fails on the code before the fix, at
  "under the notice: secure".

## "Crashed last time" after the app was killed, on the Mac and Linux, 2026-12-07

- **Seen:** in a Mac test VM, "Project B crashed last time" at the start after the VM was
  stopped with the app open, and again at the first start after an installer quit the
  running copy to replace it. Neither run had crashed, and the kept log held only its
  first line.
- **Cause:** a crash.log left behind is the sign of a crash, and a clean quit deletes it.
  Android says why a process ended, so a run it ended is told from a crash. The Mac and
  Linux say nothing, and there every left log was a crash: a Force Quit, a shutdown that
  didn't wait, the power lost, a kill. The two entries on Android's notices knew this of
  a desktop and kept it, as a native crash there leaves only the log's first line too.
- **Seam:** the process lifecycle again: an end that isn't a crash, on systems that keep
  no record of it.
- **Fix:** on killed-not-crashed: where the system gives no reason, a left log is a crash
  only with what a crash leaves (`leftACrash` in core/crash): Go's report after the log's
  first line, a crashpad dump of that process written since, read by the process id in the
  dump, or macOS's report of it. With none, the log goes and the timeline says the run was
  killed. And SIGTERM, which a shutdown and an installer send, is a quit like any other
  (`quitWhenAskedToEnd`, core/cmd/lib).
- **Guard:** core/crash's tests: a killed run, a panic, a dump of that process, a
  renderer's dump, an older dump, macOS's report of it and of another process. And
  tools/linux/check_one_binary.py, in the real Linux app: a panic and a C++ fault still
  bring the notice, SIGKILL brings none, and SIGTERM quits cleanly.

## Go's race detector found 57 races, all in tests, 2026-12-06

- **Seen:** nothing in the app. The first `go test -race` over core, made by release in
  gate-tl, reported 57 data races and failed seven tests, four of passwords' and three of
  core/app's.
- **Cause:** the tests, not the app. Passwords' save tests kept each offer to save in a
  slice written on the settle timer's goroutine and read on the test's, with no lock: 52 of
  the 57. Three core/app tests read from their own goroutine what the engine's main thread
  wrote: a variable set by posted work, twice, and the Downloads list while a Save added to
  it. The app posts an offer to its main thread and keeps its managers there.
- **Seam:** tooling, tests that pass by timing where they need a hand-over between
  goroutines.
- **Fix:** the go-races branch: a lock in the save tests' rig, and the three app tests
  settle the engine, or ask on its main thread, before they read.
- **Guard:** the first Go step of `tools/test.sh mock` runs under `-race`, so every gate
  and publish does. It took 70 seconds against 54 plain, and 102 with an empty
  build cache, the most a first run after Go's sources change can cost. The second Go step and a
  gate's own stay plain, and core/perf's timing test, which the detector slows past its
  limits, is left out of the mock already.
- **Not known:** whether one of the three was the core/app failure below, its output lost.

## A core/app test failed once and was not seen again, 2026-12-05

- **Seen:** one whole Go run on 2026-12-03 failed in core/app, and its output was lost, read
  only through its last lines. Not reproduced in 54 runs since, 48 of them beside an engine
  build: 42 whole Go runs and 12 of the package alone. Nothing was changed.
- **If it fails again:** keep the run's whole output and send it to the orchestrator. Whole
  Go runs go to a file for this.

## The big-profile timing test failed on a busy Mac, 2026-12-05

- **Seen:** core/perf's TestABigProfileIsAsQuick failed in 33 of 42 whole Go runs made beside
  an engine build, at a load of 42 to 52, and once before in gate-gp's Go step. Two sections
  went over, each by a little: "address field: s" took 5.04 ms against a limit of 4.99, and
  "bookmarks page: search" held the main thread just over its 2.1 ms. On a quiet Mac it
  passed.
- **Cause:** the test, not the app. It took each section's median of five starts, for the
  small profile and the big one, and held the big one to four times the small one's time
  and a little more. A busy machine only adds to a time, and adds to some starts and not
  others, so the median of five moved with the load, and not for both profiles alike.
- **Seam:** tooling, a time measured on a shared machine.
- **Fix:** the perf-measure-under-load branch. The test takes the quickest of the five starts
  for each section, and the shortest hold, the start the machine disturbed least. The
  limits stay as they were.
- **Guard:** the same test. With the bookmark search slowed by 2 µs a bookmark, it fails on
  both search sections, 13.7 ms against 3.6. Run in turn, in the five rounds made while the
  load was 40 or more, the median failed 3 and the quickest none.
- **And then:** the quickest start was not enough either. In gate-dg, with this fix, the
  test failed once more in a mock's Go step run beside other work, "address field: s" at
  6.05 ms against 4.72, and passed 3 of 3 alone straight after. No measure makes a
  wall-clock limit hold on a busy machine, so the mock's two Go steps now leave this test
  out (tools/test.sh, `-skip`), and it runs in a plain go test and a gate's own Go step.

## Android's data warning came down over a page and took a tap, 2026-12-05

- **Seen:** app-link-chain's run on emu-37 failed "a tapped tel: link opens the phone's
  dialer" on its first tap after a restart. The picture shows Android's "Data warning: You've
  used 13.80 GB of data" over the top of the page, on the link.
- **Cause:** the emulators' SIM counts all their traffic as mobile data, 13 GB, against
  Android's own 2 GB warning, so the warning comes down as a heads-up about a minute after
  each boot. It fails a check only when it lands on a tap.
- **Seam:** tooling and test machines: an emulator's own notice, outside the app, over it.
- **Fix:** the r4-data-warning branch. restart-emulators.sh sets the network policy to no
  warning, marked as set rather than inferred, and restarts Android's system process to read
  it. Android resets an inferred policy to the carrier's warning at each start, and emu-16k
  boots from a snapshot that takes back the file, so restarting the emulator didn't hold.
- **Guard:** the restart, before every Android group; the same tap passed in app links' next
  two runs.

## An emulator that came up with only GLES 2, 2026-12-04

- **Seen:** after a macOS update restarted the Mac, a gate's Android 10 drive on emu-29
  failed 54 checks with "ran to its end", and its launch check failed: the app aborted on
  every start with "GPU process isn't usable. Goodbye."
- **Cause:** emu-29 had booted the moment the Mac came up and offered apps only OpenGL ES
  2.0 (ro.opengles.version 131072), where every other boot gives 3.1. Our app needs GLES 3
  and falls back to nothing. A restart brought 3.1 back. Why the boot chose 2.0 is a
  guess: the host's graphics not yet ready.
- **Seam:** tooling and test machines: restart-emulators.sh checked the GPU by starting the
  app, and a release's launch check leaves the app uninstalled, so nothing looked.
- **Fix:** the r4-gles3-check branch. restart-emulators.sh reads ro.opengles.version after
  boot and restarts the emulator again while it is under 3.0, with or without the app. It
  also refuses an emulator given without its port, as a bare name had adb wait 18 minutes
  on a serial that doesn't exist.
- **Guard:** the check itself, on every restart; each restart since prints the app
  starting or the GLES level it refused.

## A typed letter ran a menu item, and the Mac app crashed, 2026-12-04

- **Seen:** a desktop drive's filling part ended with "app exited": the app crashed while
  the driver typed a new password, second-horse-staple, into a page. The Mac had moved to
  macOS 26.7.3 two and a half hours before; every earlier pass of that step was on the older
  macOS. It came once in four runs of that part on the unfixed engine.
- **Cause:** the dump's main thread was inside macOS's own dictation code, called from the
  menu bar matching a key, called from our `Window::HandleUnhandledKey`. That function
  offered the menu bar every key a page didn't use, plain letters too. macOS adds items of
  its own to Edit, and its Start Dictation shows in the menu listing with a bare d for its
  key. The d of "second" is the one letter typed that matches it; the dump names the item's
  action, not the key. A plain letter ran a menu item every time; macOS crashing inside
  that item was the part that came only sometimes. AppKit itself offers the menus only keys
  that carry Command or Control; we offered them all.
- **Seam:** engine and adapter: a duty content leaves to us, what to do with a key the page
  didn't use, done more widely than the system does it, so the system's own menu items,
  which we don't write and which change with macOS, could be run by typing.
- **Fix:** the plain-keys-skip-menu branch. `HandleUnhandledKey` offers the menu bar a key
  only when it carries Command or Control, as Chromium's own browser window does
  (`EventUsesPerformKeyEquivalent`). The dictation item stays.
- **Guard:** `tools/drive_first_app.py driver` adds a menu item of its own whose key is a
  bare j (the driver's `menukey`), types j and d into a page's field, and checks both
  reach the field, the item never ran and the app is still up. Before the fix the item
  ran, 3 rounds of 3; with it, never in 3. The filling part types a d too.

## A second Cmd+W that reached nobody, 2026-12-04

- **Seen:** the first real-app runs on the Mac: Cmd+W pressed twice quickly closed one
  tab (docs/architecture-review.md). Later the menu bar's own Cmd+W caught the second
  press there, so the VM saw two close; on Linux nothing catches it, found by reading.
- **Cause:** the shell chose where the keyboard went when the active tab changed, and said
  so only once it had drawn the change. Cmd+W took the closed tab's page out of the window
  at once, and the next tab's page came in only with the shell's next layout, so for that
  moment nothing had the keyboard, and a key pressed then went to no one.
- **Seam:** engine and adapter, the order each side hears of a thing: the decision was a
  round trip through the shell, and the window was left without a keyboard holder while it
  ran.
- **Fix:** Go gives the keyboard to the tab it makes active, in the same turn, and the
  engine gives it to the shell until the layout shows that tab, then to the tab. The shells
  no longer ask for it as the tab changes (docs/windows.md, Focus is Go's).
- **Why missed:** the mock gives every key to Go wherever the keyboard is, and the Mac's
  menu bar hid it in the real app; the driver had no way to press a key twice before the
  shell answered.
- **Guard:** app's TestCmdWTwiceBeforeTheLayoutClosesTwoTabs, the shell contract's rule 2,
  and drive_first_app's "Cmd+W twice at once closes two tabs", whose key command now
  presses a key several times in one go.
- **And then:** gate-fo's real-app extensions run failed "the popup closes when the
  keyboard goes elsewhere". An extension popup closes when its page loses the keyboard,
  unless the window's shell has it, so a press on the shell's button doesn't close it first.
  chrome.tabs.create from the popup made a tab the layout didn't show yet, so the engine
  held the keyboard in the shell for it, the popup saw the shell had it and stayed, and
  nothing asked again once the tab took it. The popup now also closes while the shell only
  holds the keyboard for a tab (focus_waiting). Missed because this fix's runs left out
  drive_extensions, the one run that opens a tab from inside a popup; it is the guard.

## A page's sizes heard out of order, 2026-12-02

- **Seen:** in gate-gp, page_full_screen failed on Android 10 with "it covers the whole
  screen": the page said 1081x2275, where the screen is 2400 tall. The screenshot was the
  page's green edge to edge. Alone, the part passed 3 of 3.
- **Cause:** the test page tells the driver its size in a fetch each time it changes. In
  that run it sent 2275, then the full 2401, and the driver heard 2275, 2401, then 2275
  again: an earlier fetch arrived last. The driver took the last one to arrive as the
  page's size. The app gave the page its whole screen; nothing in the app was wrong.
- **Seam:** tooling and test machines: a driver reading a page's state from separate
  requests has to order them by when the page sent them, not when they came in.
- **Fix:** the page numbers each size it sends, and the driver takes the highest number.
  Test only.
- **Guard:** page_full_screen on Android 10 and 17, with the size it settled on in the
  part's output; a fetch out of order no longer changes the answer.

## A swipe Android 17's launcher took and dropped, 2026-12-02

- **Seen:** in gate-cr, download_outlives_screen failed on Android 17 with "the app's card
  never left the recent apps", the app's card in the middle of the screen, untouched, its
  download still running. Alone, the part passed 3 of 3.
- **Cause:** the launcher's own log shows each of the driver's four flicks land on our card:
  its dismiss controller took the touch and logged that it was committing the dismissal,
  began the animation, and cancelled it 400 ms later, with no task removed. The app has no
  say in a swipe from the recent apps. Under load it happened every time for a minute; on a
  quieter Mac it still dropped the first two flicks after the app started, and took the
  later ones. The driver's earlier fix found the right card; flicking it again found the
  same drop.
- **Seam:** tooling and test machines: a check of what the app does once a person closes
  it leans on the launcher actually closing it.
- **Fix:** swipe_away still flicks the card up to four times; after four dropped flicks, on
  Android 12 and later, it removes the app's task by its id with am stack remove, and says
  in the part's output that no real swipe was used. Compared in logcat on Android 14 and 17,
  the two removals are the same for the app: its activity ends with reason remove-task, its
  process and its download service stay, and it ends once the download is done. The app has
  no onTaskRemoved to tell them apart.
- **Guard:** download_outlives_screen and stream_download, three rounds on Android 17 and
  one on Android 10, all passing, none needing the removal by id; and the line in the
  output whenever a run does.
- **Seen again, the other way, 2026-12-24:** page_notifications failed on Android 17 with the
  same words, beside a full build. The launcher did take the card away, 6.1 s after the flick,
  and swipe_away waits 6 s: it then looked three minutes for a card that was gone. It now asks
  whether the app is still among the recent apps before each new try and before it gives up.

## Suggestions answered after their window closed, 2026-12-02

- **Seen:** in a gate's Mac run the app's log held a Go panic as the app quit: a nil
  pointer in the tabs' ActiveIn, called for the suggestion list. No check failed on it, as
  the driver had already asked the app to quit; it was found by reading the log for
  something else.
- **Cause:** the address field's list is asked for in a window, and history answers on its
  worker, so the list is made on a later turn. The window had closed in between, here the
  last one, which quits. Making the list asks which tab that window shows, and ActiveIn
  read the window's record without looking whether there was one. A person meets it by
  typing in the address field and closing the window, or quitting, within the same moment.
- **Seam:** work that takes time: an answer made on a later turn, for a window that may be
  gone by then.
- **Fix:** ActiveIn answers zero for a window that is gone, as it does for one with no tab.
- **Guard:** app's TestSuggestionsAnswerAfterTheirWindowClosed asks for a list and closes
  the window in the same turn, a second window and then the last. Without the fix it stops
  with the gate's own panic. No driver check reads the app's log for a panic after it asks
  the app to quit, which is why a run passed over this one.

## The store asked after it closed, 2026-12-02

- **Seen:** not in a run. Found by reading, with the entry below.
- **Cause:** as the app stops, the store closes its worker's queue. A feature's goroutine
  or timer that outlives that moment, the passwords' and passkeys' lists read off the main
  thread, an import, the wait after a sign-in was sent, could still ask the store for a
  job, and a send on a closed queue stops a Go program. The native side's order did not
  need reading to know it: these run on threads of Go's own, whatever the main thread does.
- **Seam:** work that takes time: what was started before the app's ending may ask after it.
- **Fix:** the store takes no job once closed: Do leaves it undone, and Wait says the store
  is closed.
- **Guard:** store's TestAJobAfterCloseIsNotRun, which stopped with "send on closed
  channel" before the fix.

## A link or a key after the last window closed, 2026-12-02

- **Seen:** not in a run. Found by reading, after a suggestion list answered for a closed
  window stopped the app at quit in a gate's log.
- **Cause:** closing the last window quits, and the app lives a moment longer, on the
  desktop while what quitting erases is erased. A link handed over by a second copy or by
  the OS, a key, a menu's item or a download to open that arrives in that moment asked for
  the window in front, got none, and opened a tab or a page of ours in it: the tabs wrote
  to a window's record that wasn't there.
- **Seam:** work that takes time: the app's ending takes time too, and what arrives during
  it has no window to act in.
- **Fix:** with no window, the app leaves a key, a menu's item, a hand-over and a
  download's opening undone.
- **Guard:** app's TestNothingActsOnceTheLastWindowClosed, one case for each way in: a link
  and a page of ours handed over, New Tab's key, the menu's New Tab, Settings and History,
  and a download opened. Each stopped the test with a nil pointer before the fix.

## A crash report freed by the wrong allocator, 2026-12-02

- **Seen:** in the first phone run of crash and error reports, on Android 14 and 17, the
  app quit as a crashed page's Details was tapped. Android's log said the C library's free
  aborted on a pointer whose tag "was truncated", from libcore.so. On the Mac it passed.
- **Cause:** the adapter made the dumps' text with strdup, and Go freed it with C.free. On
  Android the content library's malloc is Chromium's own allocator, not the C library's,
  so the C library's free can't take it back; on the Mac both reach one allocator.
- **Seam:** engine and adapter: memory that crosses between the content library and Go
  has to go back to the allocator that made it, as PBGoCalls' free already says the other
  way round.
- **Fix:** PBEngineCalls has free_string, the adapter's own free, and Go frees the dumps'
  text with it.
- **Guard:** drive_android's the_page_renderer_dies and a_renderer_check_fails, which open
  a crashed page's report, on Android 14 and 17; and tools/abi_frees.py in the mock group,
  which fails on any C.free in Go of what the adapter made, or free() in the adapter of
  what Go made. It found two more, both on the desktop only, where one allocator served:
  the extensions' list and the driver's Go stats.

## A log permission left to the next part, 2026-12-02

- **Seen:** in the first phone run of crash and error reports, on Android 14 and 17, the
  part a_renderer_check_fails stopped under Android's "Allow Project B to access all device
  logs?" over the home screen, and said a node it needed wasn't on the screen. That part
  never asks for the log.
- **Cause:** the_page_renderer_dies grants the app READ_LOGS, which adb allows on a phone we
  develop on, and took it back only at its last line. A step before it failed, so the grant
  stayed, and the next part's report read every app's log and Android asked first.
- **Seam:** tooling and test machines: a part that changes the emulator for itself and
  leaves the putting back to its own success.
- **Fix:** the part's steps run inside a try whose finally revokes READ_LOGS, whatever they
  did.
- **Guard:** the three crash parts on both emulators after the fix, all passing, the
  question shown only where the part granted the log.

## Settings zoomed by itself again, cause still open, 2026-12-02

**Found on 2026-12-10: see "Settings zoomed by itself, found", above.**

- **Seen:** once more on the Android 10 emulator, on 2026-12-02, in the phone's passwords
  run, with three emulators busy side by side. The app had just been started cold by a sync
  link. Settings stood at four to five times its size, close to the most a page can be
  zoomed, and a tap on Scan QR code landed on nothing. The run's earlier taps still landed,
  as the driver taps a thing where the phone says it is, so the page may have been zoomed
  from its first layout. The part then passed three times of three.
- **Cause:** not known, and the November entry below read it wrongly. By Chromium's code a
  field taking focus can zoom a page only until its caret is of a readable height, about
  once for a field of ours, never four times; and since November's rule no field of ours can
  be zoomed that way at all. A double tap zooms no further than that either. So the rule
  fixed nothing that had been seen, which is why the zoom came back.
- **Tried, none of them zoomed Settings:** a Dialog's step changed 96 times with the keyboard
  up; six real double taps on a Dialog's title; and Settings first laid out on a display 400
  wide and then widened, as Android's pages are rescaled when their width changes after
  the first layout (`RotationViewportAnchor`). The last is not ruled out: a page of ours did
  not overflow at 400 wide, and the rescale needs one that does.
- **Seam:** the phone's start, most likely: what a tab's page is told of its size, and when.
- **Fix:** none yet. A tab now writes a line in the timeline, `tab.page_scale`, as its page
  leaves a scale of 1, as it comes back, and at each half it moves between, with its view's
  size, whether it was loading and the last input it took. The next time a run shows a page
  of ours zoomed, grep its logcat for that line: what stands just before it is the cause.
- **Why it was missed:** my miss. In November I took the first path in the engine that could
  zoom a page for the cause, without asking whether it could zoom one this far, and wrote a
  rule against it that no check had been seen to fail without.
- **Guard:** none for the zoom. The line is checked by nothing: it is there to be read.
  November's rule stays for now, as it does close one of the engine's three ways to change a
  page's scale and costs a pinch only on a field; it goes, in its own change, if the line
  shows the zoom to come another way and nothing has needed it.

## Phone taps and holds that did nothing, or the wrong thing, 2026-11-30

- **Seen:** in the ux pass of every tap and hold in the Mobile shell: a hold on a tab in the
  group strip closed it, and a tap on the open one closed it too, so a double tap lost a
  tab; while editing the address, the page's own row did nothing, and its Edit did nothing
  once the field was cleared; on the Downloads page a running or failed row was a button
  switched off.
- **Cause:** each was drawn for one case and never asked what a finger expects of the
  rest: the strip's favicon was its own close button, the row's Edit only moved the caret
  in whatever the field held, and the row's button was the Open of a finished file.
- **Seam:** shell layers: what a tap and a hold do was decided control by control, with no
  rule across the shell.
- **Fix:** one rule (docs/shells.md, What a hold gives): a hold on anything that is a page
  gives the link sheet, with its own rows after; the strip's hold gives the tab's menu, its
  open tab's tap does nothing and its × is a target of its own; the row and its Edit put
  the whole address back; a running or failed download's row opens its ⋮ sheet.
- **Guard:** mwshell.cjs (the strip's tap and hold), mwshell-holds.cjs (every hold, the
  page's row after Clear), download-details.cjs (a tap and a hold on a running and a failed
  row).

## A profile of years, 2026-11-30

- **Seen:** he asked, through ux, that lots of history, passwords and bookmarks never slow
  the app. With 5,000 bookmarks and passwords, a tap in the phone's address field took 1.1
  seconds of the main thread, Settings' Passwords 3 seconds on the phone and 0.8 on a Mac,
  and the Bookmarks page and the phone's new tab page about half a second.
- **Cause:** every test profile held a handful. The phone's field drew a tile for each
  bookmark; Passwords, Sites and Bookmarks drew every row; the shells read the whole bookmark
  list for each folder at every draw; a session's 200 tabs each told every subscriber of the
  tab list; the field's suggestions sorted every bookmark at each letter; Settings got every
  bookmark for a list of folders.
- **Seam:** data that grows.
- **Fix:** rows and tiles drawn as they are scrolled to, each bookmark list indexed once,
  restored tabs told once, the suggestions' bookmarks made once a change, Settings sent the
  folders; the commits on branch big-profile, numbers in docs/benchmarks.md.
- **Guard:** TestABigProfileIsAsQuick in Go's tests and shell/e2e/big-profile.cjs in the mock
  run, each against a profile of 100,000 pages, 5,000 bookmarks and passwords and 200 tabs;
  both fail on the code before.

## A driver answer cut in two under load, 2026-11-27

- **Seen:** in Stable 0.3.13's desk run, drive_first_app stopped in links_checks with a
  Traceback: getTabs' answer was cut-off JSON, "Unterminated string ... char 494", so the
  parts after it never ran. The same driver ran clean in four gates that day; three phone
  runs were loading the Mac.
- **Cause:** the engine writes the driver's answers to stdout and Go writes the timeline to
  stderr, and the driver read both through one pipe. A pipe keeps a write whole only up to
  512 bytes; getTabs with several tabs is longer, and with the pipe full a timeline line
  ("tab.first_paint tab=7") landed inside the answer, in app.log as in the reply.
- **Seam:** the driver and the app's output: two writers sharing one pipe.
- **Fix:** the driver reads stdout and stderr through a pipe each, into the same app.log, and
  counts the app gone once both close, so its last lines, a crash at quit among them, are in.
- **Guard:** a stand-in app answering long on stdout while flooding stderr: the old driver got
  25 of 500 answers cut, the new one none of 2,500; then links, timeline, quit and driver on
  the real Linux app, three times.

## A sync link's address nobody heard, 2026-11-26

- **Seen:** by the passwords session on emu-37, before the branch was handed over. A sync
  link's Dialog showed its server address as text, and Android's tree gave that paragraph as
  "Server address", its label, with the address nowhere: TalkBack would have said the label
  twice and never the one thing to check before Connect. Two parts of drive_android, which
  look for the address by its text, failed on it.
- **Cause:** the paragraph was named by its label, with aria-labelledby, as a field is. A
  name on a paragraph is read in place of its text.
- **Seam:** what a screen reader is given is not what the page shows, and the mock checks
  read the page. A name belongs on a control; text that is to be read carries none.
- **Fix:** the paragraph has no name, and its label is plain text before it. The host's
  labels, each one piece so that a long host wraps only after a dot, have no role, so the
  address is still one text. The title, made of the same pieces, was given by Android as
  "Sync with sync. example. test?", a space after each dot: its pieces are kept from a
  screen reader, which gets the sentence whole from text kept out of sight.
- **Guard:** sync.cjs, "its text is what a screen reader is given, with no name over it" and
  the title "is one sentence for a screen reader", both seen failing; and on a phone
  drive_android's sync_on_the_phone, which reads the title and the address in Android's tree.

## The main checkout's shell packages emptied through a link, 2026-11-26

- **Seen:** the hotfix Dev publish's mock failed at once: the main checkout's
  shell/node_modules was an empty folder, from 12:32.
- **Cause:** at 12:32 the tester ran `npm ci` in project-b-r4/shell, whose node_modules was a
  link to the main checkout's, as eight other worktrees' still are. npm ci clears
  node_modules entry by entry before it installs, so it emptied the linked folder, then laid a
  folder of its own in r4.
- **Seam:** shared node_modules by link, and a command that clears what it installs into.
- **Fix:** tools/shell-npm-ci.sh runs npm ci only where it's safe: it refuses when
  shell/node_modules is a link (unlink first; rm removes only the link), and when another
  worktree's links here (use npm install, which adds and never clears). Never npm ci by hand.
- **Guard:** the script, tried with a link in place: it refused and the folder kept its 43
  entries. For the main checkout it names the eight linked worktrees.

## Test builds that updated themselves mid-run, 2026-11-26

- **Seen:** once Stable 0.3.11 was out, drive runs of branches that sat before the 0.3.11
  bump failed steadily on every emulator. downloads' "a tap on the notification opens the
  file" landed on the app, then "the app is gone"; keyboard_bars and page_full_screen read
  the page 170 px short. Main's APK passed the same parts.
- **Cause:** a test build is a release to the updater, by VERSION. One older than the
  published release found it at its first check, a minute in, and downloaded it. Its
  notification sat beside the download's, Android grouped them, and the tap opened the
  group's summary, whose Back left the app; Mobile's update bar took 64 px of the page.
- **Seam:** the drive and the real release manifest: a test build checks the live channel.
- **Fix:** drive_android's clear_data turns the app's automatic updates off after each data
  clear, as a person can in Settings (the updater's settings.json, auto_update false).
  update_on_the_phone clears the data itself, so it still updates as a new profile does.
- **Guard:** with that, downloads passed 14 of 14 twice with a 0.3.10 APK on Android 14,
  where it failed every time before.
- **Again, 2026-12-25:** relaunch_on_the_phone installed a newer Dev in the middle of a run.
  run-as refuses a signed build ("package not debuggable"), and clear_data never read its
  answer, so updates had stayed on. It now writes the file as root where run-as refuses, with
  the app's owner and label, reads it back, and prints a note if it isn't there. With 0.3.19 on
  the Dev channel, on Android 10 and 16: switched on, the app had a newer Dev within a minute;
  switched off, nothing.

## A Dev build that never started, 2026-11-26

- **Seen:** the first Dev build on Chromium 158, 0.3.11-dev.202611250935, ended at every
  start on every Android: on a phone after it updated, and on the Android 14 and 16
  emulators from a fresh install. Android said the app "closed because this app has a bug".
  The test builds of the same code, which every drive ran, started.
- **Cause:** on Android Chromium takes its own version from the app's versionName
  (`version_info::GetVersionNumber()` is `apk_info::package_version_name()`), and ours is
  the release, from VERSION. A Dev build's, "0.3.11-dev.…", is no version to
  `base::Version`, so it has no parts, and the user agent's first build, for the first
  page's network context, took part 0 of none: from 158 libc++'s hardening ends the process
  there. A test build's "0.3.10" read as version 0, so every Android build told sites it was
  Chrome/0.0.0.0, and Sec-CH-UA "Chromium";v="0".
- **Seam:** Chromium and the embedder: a value of Chromium's own that Android Chromium reads
  from the app, which assumes the app is Chrome.
- **Fix:** on android-chromium-version: the build writes Chromium's version, from
  //chrome/VERSION, into `ChromiumVersion`, and `BrowserApplication` hands Chromium the app's
  own package with that version in it (`ApkInfo.setBrowserPackageInfo`, as WebView hands it
  its own) before Chromium first reads it. Android keeps ours for Settings and the updater.
- **Guard:** drive_android's browsing checks that a page is told Chrome/ and the major in
  CHROMIUM_VERSION. The published APK never ran anywhere before it went out: the release
  installs and starts it on an emulator before publishing it, as no test build carries a
  release's version.

## Settings zoomed by itself on a phone, 2026-11-25

**Its cause is read wrongly: the four-times zoom was a cold start's layout, see "Settings
zoomed by itself, found", 2026-12-10, above.** The path named here zooms a page only a
little, to a readable caret. The rule made here stays for that alone: our pages never zoom
by themselves (docs/ux-guide.md, "The phone").

- **Seen:** twice on the Android 10 emulator, in the phone's sync and passwords runs, on
  2026-11-24 and 2026-11-25. The keyboard was up, a sync Dialog moved to its next step, and
  as that step's field took focus Settings grew to about four times its size, one word
  filling the screen. The next tap of the run landed on nothing. A person would have had to
  pinch it back.
- **Cause:** read from Chromium's code, not made to happen. Android's input code asks a page
  to bring its focused field into view, and to zoom in around it, in three cases; one is a
  field asking for the keyboard while it is up already, which is what a Dialog's next field
  does (`ImeAdapterImpl.onShowKeyboardReceiveResult`). Blink then zooms unless the page
  counts as made for phones at that instant, which it tells by the layout being as wide as
  the screen (`VisualViewport::ShouldDisableDesktopWorkarounds`), or the field takes no pinch
  (`can_zoom`, set where the field is scrolled into view). Our pages are made for phones,
  so the zoom is rare: it needs the two widths out of step in that instant. Why they were,
  twice, on Android 10, is not known.
- **Seam:** the phone's keyboard.
- **Fix:** every field of ours takes no pinch (`touch-action` in `design.css`), so that zoom
  can't run on one, whatever the page is taken for. Our pages still pinch everywhere else,
  as they have to while the app doesn't follow Android's font size (docs/ux-guide.md, "The
  phone"). The viewport line every page of ours has is now written once, by the build.
- **Why it was missed:** my miss, twice. The pages were written for the desktop, and nobody
  asked what Android does to a page's field. And when I saw the zoom the first time I
  couldn't make it happen again and set it down as "mine if it returns", without reading
  what in the engine zooms a page.
- **Guard:** half a guard, and said so. The zoom could not be made to happen on an emulator,
  on the app before the fix either: a web page with no viewport line was not zoomed around
  its field, with one field or with a second taking focus under the keyboard. So no check
  has been seen to fail for the zoom itself. `shell/e2e/sync.cjs` checks that the fields of
  a Settings Dialog take no pinch, and fails without the rule. `tools/drive_android.py`,
  Settings keeps its size, shows only that a Dialog's second field taking focus with the
  keyboard up leaves Settings its size, and that a pinch still makes Settings and a web page
  bigger. **A zoomed Settings seen after this fix means the reading above is wrong**: look
  then at what else changes a page's scale, starting from the three callers of
  `scrollFocusedEditableNodeIntoView`.

## Passkeys Linux couldn't save, 2026-11-25

- **Seen:** by the Linux session, in the headless run of the Chromium 158 stack. A page
  asking whether the device can keep a passkey heard yes, the card offered Project B with
  Save, and Save answered "Set a password first": "Project B checks it's you with your Mac's
  password before using a passkey. Set one in System Settings, then try again." Nobody on
  Linux could save a passkey in Project B, or sign in with one that sync had brought.
- **Cause:** the same as the saved passwords', a day after they were fixed: Linux has no
  check of the person, its `verifyPerson` answers no screen lock, and the passkeys' check
  asked it all the same.
- **Seam:** what a platform doesn't have.
- **Fix:** his decision, 2026-11-25, after weighing our passkeys only with sync on, behind
  the sync passphrase: treat them as passwords are on Linux. Where the OS has no check, a
  passkey asks none: Save saves and a passkey signs in at the press, the keyring being what
  stands before it. A keyring that gave no key ends Save with the keyring's line, where it
  said "Something went wrong". And since a Linux keyring gives its key to whoever runs as
  the person, which a Mac's keychain and a phone's keystore don't, Settings' Passwords and
  Passkeys say on Linux that an administrator of the computer, or a program running as the
  person, can read them, with a help page behind Learn more.
- **Why it was missed:** my miss. When Passwords was fixed for Linux I changed the one caller
  I had been shown and didn't look for the others of the same check; there was one, and it
  was mine too. And the mock's Linux passed every check it was asked, where the real one
  refuses, so no mock run could show it.
- **Guard:** core/app's `TestOurPasskeysWhereTheOSHasNoCheck` and
  `TestSavingAPasskeyWithTheKeyringLocked`; `shell/e2e/passkeys.cjs` run as Linux, and as
  Linux with its keyring locked; the Linux runs of `passkey-settings.cjs` and
  `password-settings.cjs` for the line and its Learn more. The mock's check now answers as
  Linux's does. Seen to fail without the fix, the mock run with the very card: "Set a
  password first". Checked on GNOME (Ubuntu 24.04, Wayland, the keyring locked after an
  automatic login) by the Linux session, 2026-11-25, on a build of cc0a2c43 with a listed
  profile: Save brings the desktop's own question to unlock the keyring, and once it is
  unlocked the passkey is made with nothing more asked; a press on the passkey's row signs
  in at once; and Settings' two lines read as written, their Learn more opening the help
  page's address. The Linux headless run saves and signs in too
  (`tools/drive_first_app.py`'s passkey part, on a folder with a key of its own).

## A page's field typed into as Gboard comes up, 2026-11-25

- **Seen:** on emu-29 (Android 10), with the 158 candidate: one passwords_on_the_phone run
  typed "saver@example.org" into a page's field and got "ssaver@example.org", and in a loop of
  about sixty go() calls one never showed its address in the field. In 58 typings straight
  after the keyboard said it was shown, with and without a saved login's chip, none doubled.
- **Cause:** open. Both spots type the instant the field or the keyboard reports ready, and
  Gboard on Android 10 may still be coming up then, so its first composed letter can land
  twice or not at all. Not yet shown either way.
- **Seam:** a test driver typing on a ready signal the keyboard gives before it takes input.
  Not the address bar's doubled letter of 2026-11-20, which was the field's completion.
- **Fix:** none yet. If it shows again in anyone's run, keep the screenshot and logcat and send
  them to passwords.
- **Guard:** none yet.

## The sync set-up moved on by an answer to an earlier asking, 2026-11-24

- **Seen:** by nobody; found by reading, after the backup code's card below, and then made to
  happen in the test. Connect to a slow server, Cancel, open the set-up again and ask
  something else: when the first bucket's answer came, the Dialog took it and went on to
  "Choose a sync passphrase" for an address it had just refused.
- **Cause:** the same as the card's: the Dialog counted its openings, which tells an answer
  from before a Cancel only until it asks again. And the answers went to every Settings
  page, not the one that asked.
- **Seam:** work that takes time: an answer belongs to its asking.
- **Fix:** what the Dialog asks carries a number from one counter for the page, Go's answer
  brings it back and goes to the asking page alone, and the Dialog takes the answer to what
  it asked last. The link's proposal and the backup code's card use the same number.
- **Why it was missed:** my miss: one pattern, written twice, and I looked for it in the
  second place only when the first one failed.
- **Guard:** `shell/e2e/sync.cjs`: with the mock's server held, Connect, Cancel, Set up…
  again and an address Go refuses at once, then the server let go; the Dialog stays where
  it is. Seen to fail by its name without the fix.

## A backup code's card that took another's answer, 2026-11-24

- **Seen:** in my own runs of Settings' Sync, two of eight on a busy Mac: the backup code's
  card, opened a second time, went away by itself. For a person: Cancel while it says
  "Making your backup code…", then Make one… again before the first code is made. The card
  shows a code and shuts a moment later; that code was the first card's, already taken
  away, and the second card's own code was left on the bucket with nobody having seen it.
- **Cause:** the card dropped an answer only if it had been asked before the card last
  opened or shut. It asked again on opening, and from then every answer passed, the ones to
  the first card's making and to its taking away among them. Go answers in turn, so those
  came first.
- **Seam:** work that takes time: an answer belongs to its asking, not to whatever is on
  the screen when it arrives.
- **Fix:** each thing the card asks has a number, Go's answer brings it back, and the card
  takes the answer to what it asked last and no other.
- **Why it was missed:** my miss. I counted openings, which tells an answer from before a
  Cancel only until the next question, and no test opened the card again while an earlier
  answer was still on its way. The fix for a code kept unseen made it show: before it, a
  card left while making sent nothing, so there was one answer fewer to mistake.
- **Guard:** `shell/e2e/sync.cjs`: with the mock's server held, Make one…, Cancel, Make
  one… again, then the server let go; the code the card shows is saved, and Check… says it
  is the bucket's code. Seen to fail by its name without the fix.

## A backup code told of before it was kept, 2026-11-24

- **Seen:** by the Linux session's run of Settings' Sync, once, on a busy Mac: Make one… left
  the page as the test pressed it and didn't come back. For a person: skip "Save your backup
  code" while it still says "Making your backup code…", and the row says "No backup code",
  then "Backup code, Made 24 Nov 2026" with Check… and New code…, then "No backup code"
  again, the middle one for as long as the server takes to hear the code is gone.
- **Cause:** the status Go sends the page told of the bucket's newest backup code, and a
  code just made is in the bucket before anyone has said they saved it. So the row told of
  it the moment it was made, behind its own card, and after the card was left, until the
  drop's run ended. In the test the server was held just then, so it never ended.
- **Seam:** work that takes time: what is made for a person to accept isn't theirs yet.
- **Fix:** the status leaves out the code just made until "I've saved it" keeps it
  (`Manager.backup`). While its card shows, and while it is being taken away, the row says
  what was there before: the older code, or none.
- **Why it was missed:** my miss, twice. When I wrote the backup code I took the bucket's
  codes for the person's, and no test looked at the row while the card was up. And the fix
  before this one sent the drop sooner without my asking what the row says between the
  making and the drop; its test passed on a row read too early.
- **Guard:** `core/sync/backup_test.go`: the status with a code made and not kept, dropped,
  dropped while being made, and made beside a kept one. `shell/e2e/sync.cjs`: from the
  set-up's Skip for now until a code is at last saved, the row is watched and never offers
  New code…; and Cancel while the code is being made is seen to send the drop. Both seen to
  fail without the fix.

## Typed keys a Wayland desktop drops, 2026-11-24

- **Seen:** on ub3, a GNOME desktop under Wayland, drive_first_app's visit() timed out on 0.3.10:
  the address it typed never reached Standard's address bar. Enter, Escape and Tab still acted.
- **Cause:** the driver, not the app. The driver's type command (engine/browser/driver_linux.cc,
  SendKey) makes key events and hands them to the window. Under Wayland a field takes text only
  from the input method's commit, so a made-up character key gives no text. Keys typed through
  the desktop itself, as deskrig types them, do reach the field.
- **Seam:** a test driver sending input past the desktop's own input path.
- **Fix:** visit() sends the shell's own navigate message on Linux under Wayland (49023eb7).
  Open: the driver could put a character's text into the focused field itself, through its
  text input client, so that every typed check works there; that needs a Linux engine build.
- **Why it was missed:** the Linux checks ran headless in a container, with no input method in
  the way; linux.md's step 3 notes the gap, but no driver check ran on a real desktop until the
  web features audit.
- **Guard:** none yet beyond the fix: a check that types into a field on Linux under Wayland
  still fails, and says so.

## Dangling pointers at quit on Chromium 158, 2026-11-24

- **Seen:** by release, in the quit check on the 158 candidate: the download finished and
  the app quit cleanly, but its log had 92 reports that "a raw_ptr is dangling", all at quit,
  where 155 had none in every run that day.
- **Cause:** our main delegate held content's client first and the renderer and utility
  clients after it, so C++ destroyed it last. Content's client keeps raw_ptrs to those two,
  and by then they were freed; its destructor let go of pointers to freed memory, which
  Chromium's dangling-pointer check reports. The order was the same on 155; 158 is what
  made the check fire.
- **Seam:** engine and adapter: the order our objects end in, against pointers content keeps.
- **Fix:** content's client is declared last in MainDelegate, so it goes first, before
  anything it points at.
- **Why it was missed:** my miss. The upgrade tests the engine interface, tools/test.sh app,
  as he scoped it; the quit check reads the log after quitting and is in release's run only.
  I didn't run it on 158 before handing over.
- **Guard:** tools/check_quit_after_download.py fails on "dangling" in the app's log after
  quit (tools/test.sh quit); it caught this one, and passes with the fix.

## A backup code kept that nobody saw, 2026-11-24

- **Seen:** by release, as a test of Settings' Sync that failed now and then while the Mac
  was busy with a build: after Skip for now on "Save your backup code", the card said
  "Backup code, Made 24 Nov 2026" where it should have offered to make one.
- **Cause:** the code is made as its card opens, which takes a round trip to the server.
  Leaving the card dropped the code only if the page already had it. Left sooner, by Skip
  for now, Cancel or Escape while the card still said "Making your backup code…", the code
  was made all the same and never dropped. The bucket then had a backup code nobody had
  seen, and the row said there was one. A person who skipped would believe they had a way
  back in, and after New code… and Cancel the bucket had two.
- **Seam:** work that takes time: what a person takes back while the work is still going.
- **Fix:** leaving the card sends the drop whether the code has come or not. Go does what is
  asked of sync in turn, so the drop follows the making, and with nothing made it does
  nothing.
- **Why it was missed:** my miss. I wrote the page to drop what it held, and thought of the
  making as instant: every test's server answered at once, so Skip always came after the
  code. Only a loaded machine made the press come first.
- **Guard:** `shell/e2e/sync.cjs`: with the mock's sync server slow, Cancel while the card
  says it is making the code, then the card opened again and left; the row still offers to
  make one. Seen to fail by its name without the fix, and to pass with it; and the whole
  test, under a load average of 24, failed before the fix at the check release saw.

## Saved passwords Linux couldn't show, 2026-11-24

- **Seen:** by the Linux session on GNOME, while it checked the keyring's line. In Settings'
  Passwords on Linux, Show and Copy answered "Set a screen lock on this device to show
  passwords", whatever the person did, and the page said they would be asked for "Touch ID
  or your Mac's password". Nobody on Linux could see or copy a password they had saved.
  Filling one into a site worked.
- **Cause:** Linux has no check of the person a Flatpak can ask, and its `verifyPerson`
  answered as a Mac with no password set does: no screen lock. The page's sentence had two
  wordings, a phone's and a Mac's, and Linux got the Mac's.
- **Seam:** what a platform doesn't have.
- **Fix:** his decision, 2026-11-24: on Linux show them, the keyring being what is asked.
  `system.CanVerifyPerson` says whether the OS has a check: false on Linux. There Show and
  Copy ask none and nothing holds; opening the password asks the keyring for the device
  key, which the desktop has the person unlock. The page says "Your keyring unlocks them."
  where it spoke of the check.
- **Why it was missed:** Passwords was built for the Mac and the phone, each with a check,
  and its tests' device always had one. When Linux came, the stub was written as "until a
  portal does it" and nobody went through Passwords' own page there; I didn't either, until
  the Linux session's note.
- **Guard:** core/app's `TestSettingsPasswordsWhereTheOSChecksNobody`, and
  `shell/e2e/password-settings.cjs` run once as Linux: the page's words, Show and Copy with
  no check asked, and the keyring's line on the row when the keyring gives no key. Checked
  on GNOME 46 by the Linux session, 2026-11-24, on a build of f3fe73b5: the line over the
  list; Show and Copy, the password pasting from the system's clipboard; with the keyring
  locked at a start nothing asks until Show, which brings the desktop's question, the app
  answering meanwhile, and Unlock shows the password; Cancel leaves the keyring's line on
  the row, and Show asks again.

## A keyring that gave no key, and nothing said or to try, 2026-11-24

- **Seen:** reading the code while the two entries below were fixed, not in a report. On
  Linux the desktop's keyring gives no device key when the person says no to its unlock
  question, and when GNOME's keyring is refusing everything until the next login. With sync
  on, Settings' Sync then showed "Set up sync" as though sync were off, and nothing asked
  again until a restart. Passkeys came up as an empty list. Passwords said only that a
  password couldn't be opened.
- **Cause:** the answer was one more error with no name. Sync's start ran once, so an
  answer that a second asking would have changed was final for that run of the app.
- **Seam:** work that takes time: an answer that depends on the person taken as final.
- **Fix:** the answer has a name, `keys.ErrKeyring`, made of oskit's `ErrNoPortal` where the
  app asks for the device key. Sync stays on and says it can't start, with one line for
  both causes, as the app can't tell them apart: "Your keyring is locked. Unlock it when
  asked; if it doesn't ask, log out and back in." Try again asks the keyring again. The
  same line is on Passkeys with Try again and in the set-up Dialog. A password's row has it
  too, and on Linux reaches it since the entry above: until then Show and Copy stopped
  before the keyring, at the screen-lock line.
- **Why it was missed:** every test's device key always came. The Linux checks answered the
  keyring's question each time.
- **Guard:** core/keys' `TestAKeyringThatGaveNoKeyIsAskedAgain` and core/sync's
  `TestAKeyringThatGivesNoKeyAtStart`: sync on with no host and the problem named, and its
  server opened once the keyring gives the key. Not guarded: the pages' words, which no
  mock can reach, as the mock's device key always comes. Checked on GNOME by the Linux
  session, 2026-11-24, on a build of a03b3cf5: `keyring_linux.go` compiles; Cancel gives
  "Sync can't start" with the line, and Try again asks again and sync runs once unlocked;
  Passkeys says the line with Try again; a keyring broken by a killed app says the line at
  once, at each Try again. A person's own quit while the question is up no longer breaks
  the keyring: the app stays, with no window, until the question is answered, and ends
  then. Nothing is said on a web page where a fill or a passkey doesn't happen for this.

## The keyring's question at every start, 2026-11-24

- **Seen:** by the Linux session reading 0.3.10 on GNOME: a profile that had ever sealed
  anything, a saved password or a passkey, asked the OS for the device key at every start,
  with sync off too. On a desktop that logs in by itself the keyring is locked, so its unlock
  question came up from nowhere at each start: the question most likely to be left up while
  the person quits, which breaks gnome-keyring (the entry below).
- **Cause:** sync's start opened the profile key first and only then looked whether sync was
  on, because what says so, its address, is sealed.
- **Seam:** work that takes time: a question put to the person for nothing they did.
- **Fix:** whether sync is on is told by its address being kept at all, which opens nothing.
  With sync off a start asks for no key; the first ask follows the person's own action. A
  profile key that doesn't open is then found when sync is turned on, and says so there.
- **Why it was missed:** on a Mac and on a desktop whose keyring opens at login the ask is
  silent, so it cost nothing anyone saw; no test counted the asks.
- **Guard:** core/sync's `TestAStartAsksForTheDeviceKeyOnlyWithSyncOn` counts them: none at
  a start with sync off, one or more with sync on. `TestALockedProfileKeyFoundWhenTurningSyncOn`
  wants a locked key said when sync is turned on, and mended by starting fresh. Both fail on
  the code as it was. With sync on, the question still comes at start, as the run does.
  Checked on GNOME by the Linux session, 2026-11-24, on a build of main with the keyring
  locked: with sync off and a saved password a start put up no question, and the passwords
  list came without one.

## GNOME's keyring broken by our giving up, 2026-11-24

- **Seen:** on Linux 0.3.10 under GNOME (Ubuntu 24.04, gnome-keyring 46): the "unlock the
  login keyring" question left up for more than two minutes and then answered. From then on
  nothing could be sealed or opened: an import said "skipped 1", for that person and every
  later start of the app, until they logged out and in.
- **Cause:** the request for the device key gave up after two minutes when its caller set
  no limit, and the app sets none. Giving up closed the portal's Request, but GNOME's
  question stayed up. Once the person answered it, gnome-keyring answered every later
  request for a secret, from any app, "The operation was cancelled", at once and with the
  keyring unlocked, until it started again at the next login. The Linux session's probe took
  the two halves of giving up apart: closing the Request alone sets it off, closing the pipe
  the secret is written to does not. The fault is gnome-keyring's; we set it off.
- **Seam:** work that takes time: a limit of our own on a wait that is the person's.
- **Fix:** `oskit/secret` on Linux waits for as long as the question is up and never closes
  its Request, whatever its caller's context says, as the Mac's keychain request already
  did. Nothing freezes while it waits, since the app asks off the main thread and outside
  the store's jobs (the entry below).
- **Why it was missed:** the limit was there against a portal that never answers, which
  nobody had seen, and nobody asked what ending the wait leaves behind. The tests' portal
  answers at once, and no check on a real desktop waited two minutes at the question.
- **Guard:** the reason is written at the call in `oskit/secret/secret_linux.go`, and the
  call can no longer be ended from outside. No automated test holds a real keyring's
  question; the Linux session's probe on GNOME is the check: the question up for three
  minutes, then unlocked, and the key arrived, as it did for two requests after. The same
  on a build of main, 2026-11-24, with sync on: the question came at start and stayed up
  three minutes while the tabs and Settings kept answering, sync ran after the unlock, and
  an import begun meanwhile finished after it, with one question for the two. Not guarded,
  and not ours to guard: a process that quits or is killed while the question is up, whose
  requests the portal closes itself.

## A pushed file labelled for another install, 2026-11-23

- **Seen:** on the test emulators after a long day of runs, drive_android's bookmark_star failed
  on every build: the menu's Bookmark saved nothing, then "the app is gone". A restart of the
  emulator cleared it, and it came back after more runs.
- **Cause:** the driver, not the app. profile_file writes bookmarks.json and prefs.json into
  the app's data as root with `adb push`, then fixes their owner. adbd labels each file it
  pushes for the app's SELinux category, from a list of packages it reads once and keeps; once
  an upgrade check had uninstalled and installed the app, the app had a new category and adbd
  went on using the old one. The app was then denied its own files: the store never made its
  bookmarks table, and nothing could be bookmarked. Proven on emu-16k: after a reinstall the
  app's folder was c221, and a file pushed next was c220.
- **Seam:** a driver writing into an app's private data as root, fixing one kind of ownership
  and not the other.
- **Fix:** profile_file runs `restorecon -RF` on the app's folder after its chown (8ca72878).
  restorecon is a new process each time, so it labels with today's category.
- **Why it was missed:** the failure looked like the app dying, and a restart cleared it, so it
  passed as built-up emulator state for a day. The passwords session found the SELinux denial
  in the run's saved logcat.
- **Guard:** the fix itself, on every profile_file call, and the tester's restart of the
  release emulators before each release's Android group (roles/tester.md).

## Earlier passkeys for a site gone, 2026-11-23

- **Seen:** by Sudipta, on webauthn.io: he made several passkeys for the site over some days,
  and only the latest was there.
- **Cause:** saving a passkey deleted the one already kept for the same site and the same
  account, by the site's user handle, and a sign-in listed only the newest of two for one
  account. That was the design, not a slip: WebAuthn models an authenticator as holding one
  passkey per site and account, and Apple's and Google's managers replace as well. A site
  normally stops a second one by naming the first as one to leave out; webauthn.io forgets a
  registration after a day and then names none, and its user handle is made from the
  username, so the same username on a later day replaced the earlier passkey. The delete
  synced, so it went from every device.
- **Seam:** a spec's model taken as our rule.
- **Fix:** `Make` in `core/passkeys` deletes nothing, and `List` has every passkey of the
  site. A sign-in's card keeps one account's passkeys together, each saying when it was
  made (`ownOrder` and `ownRows`, `core/app/passkeys_own.go`). The passkeys already replaced can't be brought back.
- **Why it was missed:** the test said the wrong thing on purpose: it wanted the first passkey
  gone after a second for its account. The rule was in the design's table of calls, as one
  clause, and was never put to Sudipta as a choice.
- **Guard:** `TestMakeKeepsListAndCount` (`core/passkeys`) makes two for one account and a
  third for another, and wants all listed and each signing;
  `TestTwoPasskeysForOneAccountAreBothOffered` (`core/app`) saves two through the Save card
  and wants both rows at a sign-in, and the older one signing;
  `TestOwnRowsOrderAndWhenMade` holds the rows' order and words;
  `TestSeveralPasskeysOnOneSiteSync` (`core/sync`) wants all three on a second device;
  `shell/e2e/passkeys.cjs` saves a second for one account and wants both rows on the card.
  Each fails on the code as it was.

## The app frozen while the desktop asked for its keyring, 2026-11-23

- **Seen:** on Linux 0.3.9 under KDE: importing a passwords file from Settings brought
  KWallet's question for its password, and while it waited the desktop marked Project B's
  window "Not Responding" and nothing in the app answered.
- **Cause:** a profile's key is opened the first time something is sealed with it, and
  opening it asks the OS for the device key, which may wait on the person: a keyring or
  wallet to unlock on Linux, the Mac's keychain after an update. Two things then waited with
  it. The import kept its logins on the main thread, though keeping them was written to run
  on a worker; and every seal ran inside a store job, so the store's one worker waited too,
  and with it anything that waits on the store. On a Mac and on most Linux desktops the OS
  answers at once, so nothing showed.
- **Seam:** work that takes time: a call that may wait on the person, reached from a thread
  and from a job that must not wait.
- **Fix:** the import keeps its logins on a worker and answers on the main thread, its
  step's clock stopped meanwhile. `keys.Ready` makes or opens the profile key, and saving a
  login, changing one, bringing logins over, making a passkey and turning sync on each call
  it before their store job, so the job itself asks the OS nothing.
- **Guard:** core/app's `TestKeepingPasswordsNeverHoldsTheMainThread` has a store that waits
  as a keyring does, from a browser and from a file, and wants the main thread still running
  and the import done after the answer. core/passwords'
  `TestTheDeviceKeyIsAskedOutsideTheStore` has a device key that waits, and wants the store
  still answering while it does, for saving, changing and bringing over. Both fail on the
  code as it was. Checked on KDE with 0.3.10, 2026-11-24: with KWallet's question up, for a
  new wallet and for a closed one, the window and Settings keep answering and the login
  arrives once the wallet opens.

## A field pressed before its page was told, 2026-11-22

- **Seen:** before filling was released, on the real Mac app: a press on a sign-in's field
  right after its page appeared brought no list, and nothing brought it later. The real
  app's check had passed in the morning, and failed three times in three once main had moved
  under it.
- **Cause:** the form script tells a page's fields a tenth of a second after the page
  changes, as pages change in bursts, and told a press at once. A field pressed inside that
  tenth, or focused by the page as it appears, as an autofocus is, was a press on a field Go
  hadn't heard of, so Go offered nothing. The morning's runs happened to press later.
- **Seam:** the order in which each side hears of a thing: the page's script and Go.
- **Fix:** the form script tells the fields, as they are at that moment, before every press
  it tells (`tellFields` in `core/forms/page/forms.js`).
- **Guard:** `shell/e2e/form-script.cjs` puts a form on a page and focuses its field in the
  same breath, and wants the fields told, that field among them, before the press; it fails
  on the script as it was. `tools/drive_first_app.py filling` presses a real page's field as
  soon as it has loaded.

## A tap on a saved login's chip lost, 2026-11-22

- **Seen:** on a phone, before filling was released: a tap on a saved login's chip, in the
  bar over the keyboard, filled nothing. The keyboard went down and the chips stayed. A
  second tap filled. The emulators' check passed most times and missed now and then.
- **Cause:** a touch on the shell takes the keyboard from the page, so the keyboard goes
  down and the bar over it goes down with it, while the finger is still on the glass. The
  click that follows a tap is aimed at where the finger is, and the chip was no longer there.
  `adb shell input tap` is down and up at once, so it nearly always beat the keyboard; a
  press of 150 milliseconds, as a finger's, missed four times in four.
- **Seam:** the phone's keyboard, and a shell control that stands over it.
- **Fix:** the chips and Manage take a tap as the finger coming up where it went down, told
  to the control it went down on, wherever that control has gone (`tap` in
  `shell/src/apps/shell/mwshell/PasswordBar.svelte`), and stop the click that would follow
  it onto whatever the bar left there. A click with no finger before it, a screen reader's,
  still picks.
- **Guard:** `shell/e2e/password-fill-mobile.cjs` holds a finger on a chip, takes the
  keyboard down under it, and lifts it: the login fills and the address field isn't opened;
  it fails on the bar as it was. `tools/drive_android.py` taps the chips with `finger`, down
  for 150 milliseconds, on the emulators.

## The first letter typed twice, 2026-11-20

- **Seen:** on Android 10, typing an address in the phone's field showed its first letter
  twice: "localhost" became "llocalhost". Found by drive_android on Dev 0.3.9-dev.202611201508,
  where 24 parts of Android 10's run failed at typing; Android 17 passed.
- **Cause:** the field completes what is typed with the rest of an address, put in the field
  after the caret. Android 10's Gboard holds the word it is composing as its own, and when the
  field's text changed under it, it typed the word again over the completion.
- **Seam:** the phone's keyboard: what it composes is its own until the word ends, and the
  page may not rewrite the field under it.
- **Fix:** while the keyboard composes, Go's answer lists rows and completes nothing; the
  input that ends the word asks again and completes. The same in Standard, for a desktop's
  input methods (`Address.svelte`, `AddressBar.vue`, 0c5e1630).
  Since 2026-12-24 web Mobile completes while the keyboard composes too, drawn outside the field.
- **Guard:** mwshell.cjs composes a letter and checks the field holds only it while Go's answer
  lists a completion, and that it completes once the word ends; it failed without the fix.
  drive_android's browsing on Android 10 types into the field.
- **Missed:** the branch was tested with Gboard on Android 16 only, which composes otherwise,
  and drive_android wasn't run on it before handover, as its handover said. A phone shell
  change now runs the drive_android parts it touches before handover, a change to typing on
  Android 10, and release's gate runs it in full on both emulators (roles/feature.md).

## The keyboard left up by the native star's sheet, 2026-11-19

- **Seen:** in the native Mobile shell, Enter in the bookmark sheet's name saved the bookmark
  and closed the sheet, but the keyboard stayed up over the page with nothing to type into.
  With the bars stepping aside for the keyboard, the toolbar went too, so Menu was out of
  reach until the back key put the keyboard away. Found by drive_android's bookmark_star on
  Android 14, once the driver could find the shell with the toolbar aside.
- **Cause:** the native shell closes a sheet by taking its views away. Android doesn't put
  the keyboard away when the view that has it goes, so it stayed up for a field no longer
  there. The web shell's sheets are a page's, and Chromium does put it away.
- **Seam:** the phone's keyboard: it follows the focused view, and a view taken away with the
  focus leaves it behind.
- **Fix:** on keyboard-bars-again: a sheet closing with its field focused puts the keyboard
  away (`MobileNativeShell.kt`, open).
- **Guard:** bookmark_star in the native shell opens the menu after Enter in the name, which
  needs the toolbar back.

## The sync token in the log, 2026-11-19

- **Seen:** nobody saw it. Reading the code for Sync details showed that a sync run that
  failed wrote the bucket's whole address into the profile's timeline, and showed it in the
  Sync row's tooltip. An address from the memd page carries the bucket's token in its path,
  and the timeline's last lines go into a crash report, which a person may post in public.
- **Cause:** sync logged and showed a failed run's error as Go worded it, and Go's error for a
  request names the whole address it went to. Status showed only the host everywhere else.
- **Seam:** an error as text: a library's words for what went wrong hold more than we would
  say ourselves.
- **Fix:** on sync-token-out-of-log: `sync.Words` gives an error's text with a request's
  address cut down to its host, and the status, the page's answers and the timeline use it.
- **Guard:** `TestAFailedRunsWordsLeaveTheTokenOut` in `core/sync` signs a device out and
  finds no token in the status or the timeline, having first seen that Go's own error has it.

## A sync called out of reach that wasn't, 2026-11-20

- **Seen:** on the Mac, in a new profile, he turned sync on against a bucket that already held
  his other devices' data. The passphrase was taken, the dialog closed, and the Sync row said
  "Couldn't reach the server" with Try again. The server answered him at once in a browser.
- **Cause:** the row had one sentence for two things that aren't it. Any run that failed, for
  whatever reason, read "Couldn't reach the server", the server's own 500 and a row that
  couldn't be written among them. And any run still going after 30 seconds read the same,
  from a clock in the page that measured how long the run had gone on, not how long nothing
  had arrived; a first sync against a full bucket can take longer, and Try again then cut the
  working run short and started it over. His Mac hit the first: the run failed on a passkey
  (the next entry), which the server's log, every request answered 200, and then the
  profile's own log showed. Sync details showed a failed run's own words only once it was
  opened.
- **Seam:** one sentence for every failure; and work that takes time, a clock on the wrong
  thing.
- **Fix:** on sync-says-what-failed. `core/sync` names a server's own failure (`ErrServer`)
  apart from no answer, and ends a request with nothing going or arriving for 30 seconds as
  stalled (`ErrStalled`, in the http client it wraps), so a long run whose requests are
  answered never stalls. The row says what a failed run was by the status's `problem`
  (`syncRun.js`), keeps no clock of its own, and goes on saying "Syncing…" while a run does.
  Sync details shows a failed run's own words under its row and on the state's card, and the
  run going on with how long and which request it waits on. The words are the request and
  then the cause (`sync.Words`), without the sentence over again.
- **Guard:** `core/sync` (`TestAFailedRunSaysWhatItWas`,
  `TestARunStallsOnlyWithNothingArriving`): a 500 is `server`, a 400 has no name, no answer is
  `unreachable`; a run slower than the stall wait whose requests are answered ends well, one
  with nothing arriving ends `stalled`, and Sync details names the request it waited on.
  `shell/e2e/sync.cjs`: the row's words for each, the tooltip, a held run that goes on saying
  it syncs and then ends as stopped, and Sync details showing each failed run's words with
  nothing opened and a run going on with its count.

## A passkey whose id starts with an underscore, 2026-11-20

- **Seen:** the failed run above. The profile's log: "sync: passkeys _bNi…: guid: letters,
  digits and ._:~- up to 128, not starting with underscore", at every run, with the wait
  between them growing to half an hour. Nothing of the profile synced.
- **Cause:** a passkey's guid in sync was its id, random bytes named in base64url, whose
  first letter is an underscore one time in 64. synckosh keeps guids that start with an
  underscore for its own items and refuses one, and one refused item fails the whole run.
  The passkeys' tests made a few passkeys, never one of those.
- **Seam:** an id from one place used as a name in another, each with its own alphabet.
- **Fix:** at first, in 0.3.6, `core/sync` put a `~` before such a key. Since the move to
  random guids the seam is gone: an item's guid is `synckosh.NewGUID`'s, the credential ID
  is in the item's sealed private part, and no id of ours is used as a name of synckosh's
  ([sync.md](sync.md)).
- **And so no one row can do it again:** a row sync can't hand over is set aside with why,
  and the rest goes (`drain` in `core/sync/run.go`, the marks' `stuck` column); Sync details
  names it. `TestARowThatCantBeSentIsSetAside` and `TestAnItemTheServerRefusesIsNamed`.
- **Guard:** `TestAPasskeyWhoseIDStartsWithAnUnderscoreSyncs` in `core/sync` makes passkeys
  until one's id starts with an underscore, syncs it to a second profile, signs nothing away,
  and deletes it there. `TestTheServerHoldsNothingReadable` has every item's guid a UUIDv7.

## A row changed twice before a run, 2026-11-20

- **Seen:** in the same log, between the failed runs: "store: UNIQUE constraint failed:
  sync_changes.collection, sync_changes.key", many times. Each was a write the store refused:
  a page visited again, or typed again, while its first visit still waited to go out. The
  visit wasn't counted. With runs failing the wait was long; with sync well it is the ten
  seconds between sync's looks, so it has lost repeat visits since sync was released.
- **Cause:** the trigger that marks a changed row wrote the mark with `INSERT OR REPLACE`.
  SQLite runs a trigger's statements with the conflict handling of the statement that fired
  it when that statement has one, and an upsert's `DO UPDATE` is an update that aborts. So a
  second change of a marked row, through an upsert, failed on the mark's unique pair and took
  the feature's own write with it. History, typed addresses and bookmarks all write that way.
  The tests changed each row once between runs.
- **Seam:** a trigger's body runs under its caller's rules, not its own.
- **Fix:** on sync-says-what-failed: the trigger deletes the row's mark and writes it again
  (`triggers` in `core/sync/run.go`). Triggers are made again at each start, so a profile has
  the new ones once it runs the new app.
- **Guard:** `TestARowChangedTwiceBeforeARunKeepsBoth` in `core/sync`: a page visited and
  typed three times and a bookmark edited twice between two runs keep every change, the
  store logs no refusal, and the run leaves no mark.

## Sync now that showed nothing, 2026-11-19

- **Seen:** on a phone with sync on against a real server, pressing Sync now changed nothing
  on screen. He couldn't tell whether it had synced.
- **Cause:** the row said "Syncing…" only once a run had gone on for a second, so that sync's
  own runs every few seconds wouldn't flicker. A run a person asked for took the same rule, and
  against a quick server it was over before the second passed. The row already read "Last
  synced just now" from the run before, so it stayed word for word the same.
- **Seam:** work that takes time: a rule made for work nobody asked for, applied to a press.
- **Fix:** on sync-now-feedback: a run a person asked for, with Sync now, Retry or Try again,
  says "Syncing…" at once and for a second at least, with Sync now still under the finger but
  disabled, then when it last synced or what went wrong (`Sync.vue`).
- **Guard:** `shell/e2e/sync.cjs` presses Sync now against a quick server and checks the row
  says "Syncing…" at once with the button disabled, then "Last synced just now" with Sync now
  back. On a phone, drive_android's sync part presses Sync now and sees the server asked.

## A Dialog's buttons under the keyboard, 2026-11-19

- **Seen:** on Android 17, in Settings' Sync, with the passphrase typed twice and the
  keyboard up, the Dialog's Cancel and Turn on sync were out of sight. A person had to put
  the keyboard away, or scroll inside the Dialog, to find them. The release run for 0.2.107
  found it: the Android driver's tap landed beside the button and only put the keyboard
  away, so sync was never turned on. On Android 10, whose keyboard is shorter, they stayed
  in sight.
- **Cause:** a Dialog was one box that scrolled as a whole when it had less height than it
  needed. With the lower field focused, the page scrolled that field into view and the
  buttons under it went below the edge. Android 17's keyboard leaves that little room.
- **Seam:** the phone's keyboard: how much height is left over it is known only on the
  device.
- **Fix:** on dialog-phone-keyboard: a Dialog keeps its title and its buttons in place and
  only what is between them scrolls (`ui/Dialog.vue`), and the Mobile shell's dialog for a
  page's prompt or sign-in does the same (`PageDialog.svelte`), as the design system's "On
  a phone" says.
- **Guard:** `shell/e2e/sync.cjs` gives the passphrase Dialog 380px of height, and
  `shell/e2e/shells/mwshell.cjs` a page's sign-in 300px; each checks the title and the
  buttons are in sight and only the body scrolls. On the device, drive_android's
  sync_on_the_phone taps Turn on sync with the keyboard up.

## Delete on the older of two same-named downloads, 2026-11-19

- **Seen:** on a phone, with two downloads of one name in the list, the second shown as
  name (1) in the phone's Downloads, Delete on the older one deleted the newer one's copy
  and left its own. Open and Share on the older one had opened and shared the newer one
  since 0.2.106. The phone check of Delete found it.
- **Cause:** a phone moves a finished download's file to the shared Downloads, so its
  place in the app's own folder is empty again. Go gave the next download of that name
  the same place, and the app finds each download's copy in the shared Downloads by that
  place, so the second copy took over the first's.
- **Seam:** the phone's shared storage: a name the app's own folder no longer holds is
  still a download's.
- **Fix:** on dd-batch-0.2.109: a new download's place skips every one a download in the
  list has, not only running ones (`free`, core/downloads/downloads.go), so each keeps
  its own.
- **Guard:** `TestTheSameNameAfterItsFileMovedGetsItsOwnPath` in Go; drive_android's
  downloads part deletes the older one and checks the newer copy stays.

## A download bar lost under the keyboard, 2026-11-19

- **Seen:** in the batch for 0.2.109, on a phone in the Mobile shell, a download started
  from the address bar showed no bar at all, and so never offered notifications. The phone
  check of the offer found it.
- **Cause:** two features met on the bar. The keyboard work hides the bars under the page
  while the soft keyboard is up, and the download bar drops the news that comes while it
  is hidden, so it never comes back over what the person went on to. Enter in the address
  ends editing a moment before the keyboard goes, and the download's first news came in
  that moment.
- **Seam:** shell layers: hidden because the person moved on, against out of the way for
  a moment.
- **Fix:** on dd-batch-0.2.109: the keyboard puts the bar away rather than hiding it
  (`away`, shell/src/apps/shell/mwshell/DownloadBar.svelte): it keeps its news out of
  sight and shows it once the keyboard goes, its time and the offer's one showing starting
  then.
- **Guard:** shell/e2e/shells/mwshell.cjs: a download starting with the keyboard up keeps
  its bar out of sight, then offers notifications; drive_android's
  download_notifications on a phone.

## Curve's Copy Address that couldn't copy, 2026-11-19

- **Seen:** in the real app, Curve's Copy Address from the menu bar said "Could not copy",
  and the clipboard kept what it had. The new real-app check found it while the action
  coverage's owed tests were worked off; no test had run it from the menu before.
- **Cause:** Curve wrote the address with the page's own clipboard call. Chromium lets a
  page write the clipboard only just after a click or a key press in that page, and the menu
  bar's action reaches the shell as a message from Go, with neither, as Shift+Cmd+C's does.
  The sidebar's copy button worked, as it is a click.
- **Seam:** a shell is a page: a page's limit, met by an action that isn't the page's.
- **Fix:** on arshell-copy-address: the shell sends Go `copyText`, and Go puts the text on the
  clipboard, as it does a context menu's Copy Link. Every Copy Address of Curve's goes that
  way: the menu bar's, the sidebar's, and its menus' (`menus.js` `copy`).
- **Guard:** arshell.cjs runs Copy Address from the menu and finds the address on Go's
  clipboard; in the real app, drive_first_app's arshell part runs it and check_clipboard.py
  finds the address on the Mac's clipboard.

## A copied image pasting empty, 2026-11-19

- **Seen:** on the long-press menu's branch, on Android 14, Copy image put the picture on the
  clipboard, and Android's own preview and the keyboard showed it, but pasted into one of our
  pages it arrived as a PNG of no bytes. The driver's new check found it; the mock can't, as it
  has no clipboard.
- **Cause:** Chromium on Android reads an image from the clipboard through its content URI, and
  refuses a URI of its own app unless it is the copy it recorded making, a defence against a
  page reading the app's files through the clipboard. It records its copies only through an
  image file provider the embedder sets, as Chrome does. We set none, and our menu put the image
  there with Android's clipboard directly, so Chromium had no record of it. By the same gap,
  from Chromium's code and not tried, a page's own copy of an image was dropped.
- **Seam:** Engine and adapter: a duty Chromium leaves to the embedder, at its seam with
  Android's clipboard.
- **Fix:** on long-press-menu: the app gives Chromium's clipboard an image file provider
  (`ClipboardImages`), which keeps its copies in the profile's shared folder, and Copy image goes
  through Chromium's clipboard, which records it.
- **Guard:** drive_android.py long_press_menu pastes the copied picture into a page, which must
  get a PNG with bytes.

## A crash notice after runs that never crashed, 2026-11-19

- **Seen:** on a real phone, Android 17 with 0.2.99, "Project B crashed last time"
  showed after a run that hadn't crashed. Its report's last run
  restored its two tabs and painted; a minute later its update check found no network,
  the phone asleep; then nothing more. Its crash.log held only its first line, no panic,
  and Android kept no native crash of it.
- **Cause:** a crash.log left behind was the one sign of a crash: a clean stop deletes it,
  and only a crash was thought to skip that. On a phone Android ends an app in the
  background whenever it wants the memory, and when it's swiped away, with no clean stop,
  so those runs left crash.log too.
- **Seam:** Android's process lifecycle: an end that isn't a crash, which only Android
  can tell from one.
- **Fix:** on dd-exit-reason: at the next start Go asks Android why the process crash.log
  names ended (ApplicationExitInfo, Android 11 and later, `ExitReason`). Only a crash, a
  native crash or not responding bring the notice; other reasons go in the timeline, and
  crash.log with them. Before 11 it stayed as it was, until the entry below.
- **Guard:** drive_android's crash_notice: Android ending the app in the background and a
  swipe-away bring no notice, a native crash of the app's process does; and
  `TestAProcessTheSystemEndedIsNoCrash` in core/crash.

## The crash notice after a Force stop on Android 10, 2026-11-25

- **Seen:** on the Android 10 emulator, "Project B crashed last time" at the start after
  each `am force-stop`. The kept logs held only their first line, "pid N, started …": no
  panic, no signal. Android 17 told the same stops as "user requested", and showed no
  notice, except at the first start after the emulator itself was stopped hard.
- **Cause:** the fix above asks Android why the process ended, and Android 10 keeps no
  reasons: with none, a crash.log left behind was told as a crash. So on Android 10 every
  background memory kill, swipe-away and Force stop brought the notice, and on 11 and
  later a run that ended with the phone's power, as Android keeps no reason then either.
- **Seam:** Android's process lifecycle, as above, on a version that keeps no record of it.
- **Fix:** on android-crash-evidence: where Android keeps no reason, `ExitReasons` reads
  the app's own crash log (`logcat -b crash --pid`), where Android writes a crash as the
  process dies, Java's FATAL EXCEPTION or a native signal, Go's abort among them (a Go
  library aborts on a fatal error), and nothing when it ends one. None there is "no crash
  logged", no crash. A desktop keeps its rule: a native crash there leaves only crash.log's
  first line, so a rule of "only a log with a panic in it" would hide those.
- **Guard:** drive_android's crash_notice runs on every Android now: Android ending the
  app in the background and a Force stop, and a swipe-away from 14, bring no notice, each
  only once the process has gone; a native crash still brings it. And
  `TestAProcessTheSystemEndedIsNoCrash` in core/crash.

## The back key out of Settings, 2026-11-19

- **Seen:** on a phone, in Settings at Flags, a list inside it, the back key closed
  Settings itself instead of going back to where Flags was opened from. A dialog open over
  Settings went the same way.
- **Cause:** our pages go to their lists and open their dialogs inside the page, with no
  entry in the tab's history. The back key goes back in the tab's history, and on a tab with
  none closes it, so from anywhere inside one of our pages it left the page. The desktop's
  Back did the same.
- **Seam:** shell layers: what a page opens inside itself, against the tab's history that
  back walks.
- **Fix:** on dd-page-back: each place one of our pages goes to inside itself, and each
  dialog or menu while open, is an entry in its tab's history, so back closes the dialog,
  then goes to the place before, and leaves the page last. One module for every page and
  layer: `pageHistory` and `pushEscape` (shell/src/ui/escape.js, docs/shells.md, "Back on
  our pages").
- **Guard:** `shell/e2e/settings.cjs`, both layouts: Back from a list to where it was,
  Forward to it again, and Back closing a dialog; `shell/e2e/pages.cjs`: Back and Forward
  through a bookmarks folder; and drive_android's settings_back on a phone.
## A View Source tab named as its page, 2026-11-19

- **Seen:** View Source opened the page's source in a new tab, but the tab's address was
  the page's own, without view-source:, in the address bar and so in History, a duplicate
  and a restore, each of which then had the page and not its source. The tester's new check
  of the app's actions found it.
- **Cause:** Chromium keeps a source page's address as the page's own and marks its entry
  as showing the source. The engine reported each navigation's address as Chromium has it,
  so Go never heard of the view-source: at all.
- **Seam:** engine and adapter: what Chromium keeps apart, an address and how it shows,
  the engine has to put back together for Go.
- **Fix:** on dd-view-source: the engine reports a navigation in view-source mode as
  view-source: and the page's address (`ShownURL`, engine/browser/page_tab.cc), starting,
  finished and failed alike. Go's policy judges a page's source as the page, so a blocked
  host's source stays blocked, and View Source is off on a source page.
- **Guard:** drive_first_app.py viewsource, on the real app; `TestIsAllowedURL` and
  `TestViewSourceOpensInItsTabsWorkspace` in Go.

## A duplicated tab that failed to load, 2026-11-19

- **Seen:** on the Mac, Duplicate Tab on a google.com tab opened the copy on our error
  page, "Can't reach google.com", ERR_BLOCKED_BY_CLIENT, with Failed in the address bar and
  the bare host for a title. Reload or Try again loaded it.
- **Cause:** Go asks the engine for the copy and only then adds it to its tabs. The engine
  started the copy's first load inside that call, and when that navigation asked Go
  whether it may go ahead, Go didn't know the tab yet and said no, as it does for any tab
  it doesn't know. The engine's word for that refusal is the one an ad blocker uses. A new
  tab never raced so: Go makes it, adds it, and then asks it to load.
- **Seam:** engine and adapter: an engine call whose own events come back before the call
  has returned to Go.
- **Fix:** on dd-dup-tab: the engine starts the copy's load once DuplicateTab has
  returned, so Go knows the copy by then (`Engine::DuplicateTab`).
- **Guard:** drive_first_app.py duplicate: three duplicates of a loaded tab each load
  their page, with no error.

## A download named as a file already in Downloads, 2026-11-19

- **Seen:** on Android 16, a 60 MB big.bin downloaded to its end, and the app closed at
  once: Android's log said the copy into the phone's Downloads broke a rule of its own,
  "UNIQUE constraint failed: files._data". The phone's Downloads already had a big.bin,
  from an earlier test's run. Found while testing download notifications.
- **Cause:** a finished download is copied into the phone's shared Downloads under its own
  name, first as a pending file Android names itself, and made public as the copy ends. Only
  then does Android check the name, and it already had that file, which this app can't see,
  as another app's files are hidden from it. Android 14 refused it the same way for a file
  deleted behind its back, by a file manager that skips its index, as the sparks session
  found: the index still held the name. The refusal came back as an exception on the
  copying thread that nothing caught, which ends the app.
- **Seam:** the phone's shared storage: a name the app can't check before Android does.
- **Fix:** on dd-dl-samename: a name Android refuses is tried again as big (1).bin, big
  (2).bin and so on, as the phone names its own copies, up to 99; past that the copy goes
  and the file stays in the app's list (`Downloads.copyToShared`).
- **Guard:** drive_android's downloads part downloads the same name twice: the second
  reaches the phone's Downloads as name (1) and the app keeps running.

## Switches named by other words heard with no name, 2026-11-19

- **Seen:** on Android 17 with TalkBack on, after the fix for switches heard as off, the
  welcome's switches for the built-in sparks and for automatic updates reached Android with
  no name. A bare page showed which markup: a switch named by aria-label was named, but one
  named by aria-labelledby, or by a label wrapped around it, or both, had no name at all.
  Chrome on the same emulator named all four.
- **Cause:** our Chromium, 155, puts a name it takes from other elements into the field
  Android 16 added for a supplemental description, not into the control's text, and
  TalkBack doesn't speak that field on a control. An aria-label still goes to the control's
  description, which TalkBack speaks. The Chrome on the emulator, 133, predates that change,
  so it named all four. The daily driver found it from TalkBack's own log, which said "On,
  Switch" for Bravo.
- **Seam:** Android's accessibility tree: where an engine newer than the Android Chrome we
  compare with puts a name.
- **Fix:** on switch-labels: every switch is named by aria-label, from the same words its
  visible label shows: the settings rows, the welcome's, Sites' keep-cookies switch, and
  the site panel's and site sheet's. The line under a switch still reaches Android, by
  aria-describedby. On dd-a11y-names: the engine puts such names in the control's text
  again, as Chrome does, so selects and fields named by a label are named too.
- **Guard:** `shell/e2e/shells/mwshell.cjs` counts a switch or checkbox without aria-label as
  nameless. For the engine, the tester's drive_android talkback_states turns TalkBack on and
  reads a page's switch named by a wrapping label, one by aria-labelledby and a field named
  by `<label for>`, each with its name; all three failed on 0.2.103 and pass since 0.2.105.

## TalkBack heard every switch as off, 2026-11-19

- **Seen:** on Android 16 with TalkBack on, every switch and checkbox in Project B reached
  Android named but not checkable and not checked, a page's native checkbox too, so
  TalkBack would say each one is off and can't be turned. Chrome on the same emulator read
  them checked. The tester found it; the phone star's check had seen the same of the
  bookmark sheet's folders.
- **Cause:** Chromium on Android gives pages the screen reader's mode, the one with checked
  states in it, only while it knows TalkBack is running. It asks which services run once, at
  its first question, and again only if the embedder registered its observers of the
  system's settings at start, as Chrome does. We never registered them, so the app kept what
  it saw first, and a screen reader turned on later, or still starting then, never counted.
- **Seam:** Android's accessibility tree: something Chrome sets up at start that an
  embedder has to set up too.
- **Fix:** on dd-a11y-checked: the app registers Chromium's accessibility observers as it
  starts, before anything asks (`BrowserApplication`).
- **Guard:** the tester's drive_android part, which turns TalkBack on and reads a checked
  switch and checkbox as checked.

## The phone's star and folders with no names, 2026-11-19

- **Seen:** the new phone check for the star, drive_android.py bookmark_star, couldn't find
  the Mobile shell's Bookmark in its menu on either emulator, though it was on screen. Past
  it, the bookmark sheet's folders showed as radio buttons one pixel across, with no name
  and never checked.
- **Cause:** the star was a button marked pressed or not, aria-pressed, as Standard's is.
  Chrome on Android gives such a button to Android as a toggle button, and in the tree the
  driver reads that toggle button carried no name at all: not Bookmark, not Edit bookmark.
  The extensions sheet's Pin was built the same way. Each folder was a real radio input,
  hidden at one pixel inside its row's label: the tree got the hidden input, a target one
  pixel across, without the label's words. TalkBack itself wasn't tried; it asks Chrome for
  a fuller tree, which may have named them.
- **Seam:** Android's accessibility tree.
- **Fix:** on dd-native-star: the Mobile shell's star and Pin drop aria-pressed. Their
  names already say which they are, Bookmark or Edit bookmark, Pin or Unpin, and Pin draws
  its pressed look from a class. Each folder is its whole row, a button with the radio
  role, named by its title and checked while it is the folder.
- **Guard:** drive_android.py bookmark_star finds the star and the folders by their names
  in Android's tree, and every control of the sheet is 48dp or more (the checked folder too,
  in the native shell; the web shell's checked state reaches the tree only with a screen
  reader on, see "TalkBack heard every switch as off"); `shell/e2e/shells/mwshell.cjs` checks the star on is named Edit
  bookmark, with no aria-pressed.

## The back key in full screen, 2026-11-18

- **Seen:** on 0.2.95's candidate, on Android, the back key on a page in full screen closed
  its tab. Release's Android tests caught it before it shipped.
- **Cause:** the engine sends the back key to Go as "go back" when the tab has a page behind
  it, and as "close this tab" when it hasn't, and only "go back" left full screen first. A
  new tab used to load a blank page, so a page opened from it always had one behind it. Once
  a new tab started empty, the first page in it had none.
- **Seam:** a page's own navigations: a rule that counted on every tab's history starting
  with a blank page.
- **Fix:** 954d9cb1 on newtab-back-key: the back key's close leaves full screen first too.
  c0cc9fdd: the renderer-crash test waits for the page to show before it kills its renderer,
  as an empty tab's renderer now starts only as the page loads.
- **Guard:** core/app's full screen test sends the back key's close in full screen, and
  drive_android.py page_full_screen presses the back key on a page in a new tab.

## The update line on a phone, 2026-11-18

- **Seen:** on a phone, while an update downloaded, Settings' version line put Cancel on a
  line of its own, with a short stray underline under it.
- **Cause:** the version, the update's words, Retry and Cancel were one box that wrapped
  anywhere, so Cancel fell to the next line alone. The underline was the download's progress
  line: it was pinned to the bottom left of that whole box, so once the box took two lines it
  sat under Cancel instead of under the words.
- **Seam:** narrow widths.
- **Fix:** on dd-update-line-narrow: the line breaks only between the version and the
  update, the update's words never wrap, and the progress line is measured against those
  words alone.
- **Guard:** the settings page's test narrows the line to a phone's width while an update
  downloads, and checks Retry and Cancel sit on the words' line with the progress line under
  the words (`shell/e2e/settings.cjs`, both layouts).

## Sparks import, and file uploads on Android, 2026-11-18

- **Seen:** Settings' Sparks Import did nothing on a phone. On the Mac it took one file only,
  no zip, and a spark imported again was added as a second copy.
- **Cause:** on Android no web page could open a file picker at all, our own pages and every
  site's upload button alike: only the Mac's window asked Go and opened one, and without
  that Chromium says no. Import itself had been built for one file into the editor, with
  nothing that knew a spark it already had.
- **Seam:** engine and adapter: a browser duty Chromium leaves to the embedder, done on one
  platform only.
- **Fix:** e87f84bb: Android opens the phone's own picker, through Go as the Mac does. 20a96452
  and 21739d34: Import… takes any number of .user.js files and zips, asks Replace, Rename or
  Ignore for a spark already there, by @name and @namespace, and says what it did; Export…
  makes a zip.
- **Guard:** the settings e2e imports the owner's own sparks from a zip a Mac made, settles
  each clash, and reads an export back (21739d34); the Android driver's file_inputs part opens
  the picker from a page and from Settings, and imports a zip (f508ae91).

## The file picker on Android 10, 2026-11-19

- **Seen:** on Android 10, a page's file input and Settings' Import… opened no picker, and
  the page never heard it was closed. On Android 17 both worked.
- **Cause:** where the phone has a camera app, Chromium asks for the camera before it opens the
  picker. Android answered, but the activity passed its answers on only for its own
  notifications question, never to Chromium's window, which waited for good. From Android 11
  an app sees only the other apps its manifest names, and ours names no camera, so Chromium
  finds none there and asks nothing.
- **Seam:** engine and adapter: an answer Android gives the activity, which the embedder has
  to hand on to Chromium.
- **Fix:** 27ebb318: the activity hands every permission answer to the window, as it hands
  every activity result.
- **Guard:** the Android driver's file_inputs part, on Android 10 and on 17 (f508ae91).

## Sparks unstyled on strict sites, 2026-11-18

- **Seen:** on a site that allows only its own styles, as GitHub does, the downloader spark's
  button drew without its styles.
- **Cause:** the page's security policy blocked the <style> the spark added, as it would
  the page's own.
- **Seam:** engine and adapter: the page's rules applied to what we add to the page.
- **Fix:** bf72288d: sparks run in the page's own world, as the owner chose, and where one
  runs, the page's policy has its style rules eased before the page commits; every other
  rule stays.
- **Guard:** drive_first_app's sparks part: a spark's <style> applies on such a page, and the
  owner's Page Cleanup and Limit Screen Time draw there, styled (ea330554).

## Sparks' HTML on sites that want Trusted Types, 2026-11-19

- **Seen:** on a page whose policy wants Trusted Types, as YouTube's does, a spark's
  `innerHTML` threw a TypeError; the owner's downloader sets it four times.
- **Cause:** the spark runs in the page's own world, so the page's rule for its HTML holds
  for the spark too.
- **Seam:** engine and adapter: the page's rules applied to what we add to the page.
- **Fix:** 52562760: where a spark runs, the response's policies lose
  `require-trusted-types-for` and `trusted-types` before the page commits, as their style
  rules give way.
- **Guard:** drive_first_app's sparks part: a spark's innerHTML works on such a page
  (12f8bc42).

## The emulators' memory, 2026-11-18

- **Seen:** this Mac said it was out of application memory, and Safari and Terminal stopped.
- **Cause:** the four Android test emulators had grown to 266 GB together over two to three
  days of test runs. Nothing restarted them.
- **Seam:** tooling and test machines.
- **Fix:** restart the emulators after each release's Android tests and once a day, in
  roles/tester.md (c903d79c, 9d1d2e4e). A restarted emulator whose saved state breaks its GPU
  boots cold (ee8f4a5e).
- **Guard:** the test results log any process on the Mac over 4 GB during a test, and a
  watcher logs them between tests (8ed6f4c8).

## StackBlitz crashed, 2026-11-18

- **Seen:** a StackBlitz project showed "This page crashed".
- **Cause:** our blocker for a page's requests to blocked hosts didn't allow itself to be
  moved to another thread. Chromium moves it for every synchronous load, a synchronous
  XMLHttpRequest or a worker's importScripts, and when it refused, Chromium killed the page.
  Any page that loads that way crashed, not only StackBlitz.
- **Seam:** engine and adapter: a Chromium rule we didn't know, checked only at run time.
- **Fix:** 8083139d, one line: the blocker says it may move.
- **Guard:** the real app's browsing checks load a cross-origin isolated page that does both
  kinds of synchronous load (`drive_first_app.py browsing`).

## The menu under the crash page, 2026-11-18

- **Seen:** on a crashed tab, the ☰ menu opened under the "This page crashed" notice, with
  the tabs drawn over it.
- **Cause:** the notice lay over the page in a layer above the top bar's, so anything the top
  bar opened sat under it.
- **Seam:** shell layers.
- **Fix:** b3d0db95 on popups-over-crash, in 0.2.89: the page's area is a layer of its own,
  under the shell's bars and everything they open, in every shell.
- **Guard:** the Standard and Fox shell tests open the menu over a crashed tab.

## The mixed package, 2026-11-18

- **Seen:** the 0.2.86 installer held an older app core with the new interface. Release
  caught it before it shipped.
- **Cause:** the packaging script took the app from the build folder that every checkout
  shares. Another session built into it between the release's build and its packaging.
- **Seam:** tooling: one folder shared by everyone.
- **Fix:** 6d84f38d: packaging takes the checkout's own copy of its last build, and refuses
  one built from another commit.
- **Guard:** the packaging script itself refuses a mismatch, and the test results record the
  commit of the build each test tested.

## The stuck updater, 2026-11-17

- **Seen:** 0.2.76 said "Downloading 0.2.85" all night, with nothing to press.
- **Cause:** the update's download had stopped receiving, across the Mac's sleep, and nothing
  gave up on it; a manual check also waited for ever on the update folder's lock.
- **Seam:** the network across sleep.
- **Fix:** dfbc90c2: the download gives up after 30 seconds with nothing. 0a82e4ea: Retry
  and Cancel while it runs, Try again once it fails, and a check waits at most 15 seconds for
  the lock.
- **Guard:** the updater's Go tests (core/update).

## Downloads stuck after sleep, 2026-11-16

- **Seen:** a download stopped moving after the Mac woke, and stayed that way.
- **Cause:** the connection died in the sleep, and Chromium waits for data with no time
  limit.
- **Seam:** the network across sleep.
- **Fix:** 52ee4412: the engine interrupts a download that receives nothing for 30 seconds,
  Chromium resumes it on a new connection, and one that still fails shows Retry and Copy link.
- **Guard:** Go's downloads tests (core/app/downloads_test.go) and the mock engine's failed
  downloads.

## The quit crash after a download, 2026-11-16

- **Seen:** Project B crashed as it quit, after anything had been downloaded.
- **Cause:** Chromium's download manager outlives the profile. Our part that decides where a
  download goes belonged to the profile, so at shutdown the manager still pointed at it after
  it was gone.
- **Seam:** engine and adapter: the order Chromium tears things down.
- **Fix:** 4a3252d9: the profile takes its part back from the manager before it goes.
- **Guard:** `tools/test.sh quit`, in each release run: download a file, quit, and look for a
  crash.

## Stay on this site let pages through, and blanked them, 2026-11-16

- **Seen:** with a site set to stay on itself, some clicks still took the page to another
  site. When one was blocked, the page went empty, with the tab's title and icon gone, and
  only Back brought it back. Popups opened, then went blank. The Blocked chip looked wrong in
  dark mode.
- **Cause:** the engine guessed which navigations the page started and which the person did,
  and guessed wrong in some cases. And a blocked navigation was stopped after Chromium had
  begun to replace the page, so what was left was a blank page instead of the old one.
- **Seam:** a page's own navigations against Chromium's start, commit and abort.
- **Fix:** 1410035e and 577f4436: Go decides every navigation as it starts, Allow or Block,
  and the engine stops guessing. f67fc155: a page's new tabs and popups go by the page that
  opens them, and a blocked popup closes. 618da686: a tab whose navigation ends with nothing
  shown gets its page's title and icon back.
- **Guard:** the links checks in the real app, on the Mac and Android: the ten ways a page
  leaves, each refused under Block with the page kept and each going under Allow
  (7c637cc7, 695db34f).

## The Android blank shell, 2026-11-17

- **Seen:** on Android, the app now and then started to a blank screen, with no toolbar.
- **Cause:** Android kills a sandboxed process that doesn't attach in time, and the browser
  hears nothing of it, so the shell's page waited for ever for a renderer that was gone.
- **Seam:** engine and adapter: a process dying silently on the OS's side.
- **Fix:** b6bf890f: if the shell's renderer hasn't attached within 15 seconds, the engine
  makes the shell page again.
- **Guard:** `tools/android-attach-check.sh`, which starts the app again and again and checks
  the shell draws each time.

## The keychain asks after every Mac update

**What he sees.** After an update, macOS asks "Project B wants to access key 'Project B device key'";
Always Allow answers it until the next update.

**The cause.** The app is signed with our own certificate, which has no Team ID. Since macOS 10.12 a
keychain item's access list carries a partition list, and for an app with no team that is
`cdhash:<the build that made it>`. Every build has a new cdhash, so it is outside the list until a
person allows it; Always Allow adds that build's cdhash. The designated requirement is already the
same for every build (`identifier "dev.projectb.browser" and certificate root = H"…"`), so signing
differently can't help.

**The decision.** Keep the sheet and say so (Sudipta, 2026-11-23): a line in every Stable release's
notes and a hint at first start. A Developer ID's Team ID would give a stable `teamid:` partition.

**The check.** `tools/vm/run.sh <0.3.9 DMG> upgrade` (PB_VM=pb-secret, PB_UPGRADE_TO=<new DMG>) prints
the item's partition list before and after the update.

## A long stream failed on a phone's connection, 2026-11-28

- **Seen:** a 200 MB HLS stream of 42 pieces, saved on the phone over 5G, failed with
  "Couldn't download ... (3).mp4: the connection stopped". Its Retry started over from
  nothing. On a Mac's network the same stream saved.
- **Cause:** the site's pieces come through a Cloudflare proxy that is slow and now and
  then fails: a cold piece takes 15 seconds, and one answered 525 after 41. The job asked a
  failed piece again at once, 3 times in all, with 4 still fetched at a time, and then
  ended, throwing its folder away, so one bad piece in 42 lost the lot.
- **Seam:** a stream's job against a server and a connection that fail for a while.
- **Fix:** the stream-retries branch: a part that fails at the connection or at a status
  that may pass (408, 425, 429, 5xx gateway errors, Cloudflare's 52x) waits 1, 2, 4, 8, 16,
  then 30 seconds between tries, 8 in all, with one fetched at a time after a failure and
  more as they come in; one that still fails holds the job paused with its folder, and
  Retry goes on from there. A 403, 404 or 410 still fails at once.
- **Guard:** core/streams' tests of the waits, the statuses, Pause and Cancel during a wait,
  the limit, and a stopped job's Resume fetching only what isn't in; core/downloads' test
  that a failed row's Retry fetches only the missing piece, and that Retry after Cancel
  starts over.

## A stream's folder stayed after it ended, 2026-12-02

- **Seen:** core/streams' and core/downloads' tests that a failed or cancelled stream
  leaves nothing behind failed now and then under `-race` and a full run's load: the job's
  folder was still in the profile, with a piece or two in it, until the next start's sweep.
- **Seam:** a job ending while its pieces are being fetched. Cancelling a fetch stops it,
  but its writer may still be putting the piece into the job's folder as the job's goroutine
  removes it, and the removal, finding the folder not empty, gave up.
- **Fix:** the job's goroutine asks again while the removal fails, 50 ms apart, up to a
  second. No fetch's writer makes folders: the mock opens its file in the folder it was
  given, and the engine's SimpleURLLoader writes only where that path already is. So one
  removal that succeeds ends it, and a write after it fails. Waiting for the cancelled fetch
  instead would need a word from the engine that it has stopped writing, which it doesn't
  give: CancelFetch drops the loader, and Chromium closes and deletes its file later on its
  own thread. A folder still there after a second is said in the timeline, and the start's
  sweep remains. The tests that check the folder poll up to 10 seconds instead of one fixed
  wait.
- **Guard:** the same tests, which pass 40 times in a row under `-race` with three more test
  runs beside them, and failed 7 times in 20 such runs before.

## Enter in the native Rename field saved nothing, 2026-12-02

- **Seen:** drive_android's holds missed "mkshell: its Rename names the group" twice on
  Android 16 (gate-ol, gate-pw), about 2 in 6 gates' runs there: the Rename sheet stayed up
  with the typed name in its field, and Cancel drawn pressed. bookmark_star's native Enter
  in the bookmark's name missed the same way on Android 16 in 0.3.13 (2 in 4).
- **Cause:** the native shell's fields that act on Enter (Rename, the bookmark's name, a
  group's name, the address, Find in page, a page's prompt and sign-in) acted only from
  their editor action, which a TextView calls on Enter's press. When the press didn't reach
  the field (most likely the soft keyboard took it, to commit the text it was still
  composing), the release did, and nothing was done. With the soft keyboard up, a
  single-line field's default on Enter's release also moved the focus to the next view
  down, Cancel, a clickable TextView and so focusable; with a key device attached (the
  forced trigger below) the focus stayed.
- **Seam:** a hardware or injected Enter against the soft keyboard, which sees keys first.
- **Fix:** the rename-enter branch: `onEnter` in `Ui.kt`, which every such field uses, takes
  both edges of a key's Enter and acts on the release, and acts on the keyboard's action
  (Done, Go, Search), which has no key event. The Rename field also acts once only.
- **Guard:** holds' Rename step and bookmark_star, which press Enter (keyevent 66) and must
  not tap Save or Done, so a field that doesn't act on Enter still fails there. The forced
  trigger, a release alone, needs root and Android's `uinput` tool for a key device with
  Enter (the emulators have none): a scratch probe in the 2026-12-02 runs, not in the
  driver; on main's code the sheet stayed up, a whole Enter closed it.

## The first address-field search after a bookmark change held the main thread, 2026-12-02

- **Seen:** core/perf's TestABigProfileIsAsQuick failed once in gate-gp's Go step (next87),
  with the whole suite's packages running side by side: "address field: s", with the years
  profile, held the main thread 2.157 ms, 36 µs over its 2.121 ms limit. Run alone it
  passed, though "s" held 1.3 to 1.6 ms on a busy Mac, against about 0.55 ms for "si",
  the next letter.
- **Cause:** the first search after start, or after any bookmark change, does two things
  with every bookmark that later searches find done. It asked for them newest first, which
  sorted all of them on the main thread: 1.4 to 2.3 ms for 5,000, measured apart. And it
  lowercased them on a goroutine while history searched, then had the main thread wait for
  that goroutine before matching. "s" is the first search the test times, so its hold was
  mostly those two, close enough to the limit that a busy machine went over. Moving the
  sort alone onto the goroutine didn't help: the main thread waited for it instead.
- **Seam:** a cost paid once per change, which the medians of five starts keep, beside the
  matching each letter pays.
- **Fix:** the first-search-hold branch. `bookmarks.List` gives the bookmarks in no order,
  with nothing kept, and suggest's `prepare` sorts them newest first on its goroutine. Query
  no longer waits for that goroutine on the main thread: `whenPrepared` posts the answer
  back when it is done. A shell shows only its latest ask's answer, so one that comes late
  is dropped.
- **Guard:** the same test, whose limit stays. On a busy Mac, "s" held 1.3 to 1.7 ms before
  and after the sort alone moved, and 0.63 to 0.88 ms with the answer posted back, beside
  0.52 to 0.56 ms for "si".

## A setting sent just before a reload was lost on the mock, 2026-12-03

- **Seen:** on the mock engine, a setting the shell sent just as it reloaded sometimes
  never reached Go. The real app keeps it: the engine takes each send before
  chrome.send returns, on desktop and on a phone.
- **Cause:** the mock's chrome.send, in core/cmd/dev/webui.js, made each send a request
  only once the one before it had been answered. A reload ends the page's scripts, so a
  send still waiting in that line was never made. A send made alone went out at once and
  got through, so a check of one setting passed on the old mock; one behind thirty others
  failed three times in three.
- **Seam:** tooling, the mock playing the engine's side over HTTP, where a send is a request
  the page's end can cut short, and the engine's never is.
- **Fix:** the mock-sends-kept branch. webui.js still makes one request at a time, and on
  the page's pagehide makes the one on its way and the ones still waiting again, all at
  once, kept alive past the page. Each names the page's load and its place in line, and the
  dev server's sendOrder runs each after the ones before it, and once. Two other fixes
  were tried first. A synchronous request stopped the page while it waited, so the shell
  contract, which holds the shell's ready, never loaded. Every send made at once changed
  when the shell heard back, and the contract's checks of a dialog read the shell before it
  had drawn Go's answer. And the first version of this one logged the request on its way as
  failed when the page went, as the page cut it short, which mwshell's "it logged no errors"
  caught after its reload of the shell: it is made again at pagehide, so its failure there
  is not an error.
- **Guard:** first-app.cjs's "a setting sent just as the shell reloads is kept", which sends
  thirty settings and one more, then reloads in the same tick, and the full mock.

## The native shell's first page download waited behind a hidden question, 2026-12-03

- **Seen:** drive_android's page_downloads_ask failed "mkshell: a page's first download with
  no tap goes" in 3 runs of 3, right after the web Mobile shell's run of the same part, and
  passed in a full drive.
- **Cause:** the part takes its files away with rm between shells, but the app's downloads
  list keeps them, and a phone's shared copy counts as still there. So the native shell's
  first download, of the same address, asked "already downloaded" first. Three seconds later
  the page's second download brought the site's "several files" question, which takes the
  tab's one question, and hid the first. The driver had those three seconds to tap
  Download again and mostly missed them; the file came only after Allow, as a numbered copy.
- **Seam:** tooling, a part's state left by the run before it.
- **Fix:** the ask-own-names branch. /two-files puts its query in the files' names, and each
  shell's run asks for names of its own, so nothing in the list asks first.
- **Guard:** the same part, whose failure detail now lists its pb-ask files.

## A download deleted in the Files app was asked about as still there, 2026-12-03

- **Seen:** on a phone, a file downloaded, then deleted in the Files app, and downloaded again
  from the same address brought "<name> is already downloaded", with Open, about a file that
  was gone. docs/daily-driver.md says a deleted file downloads with no question. Found reading
  the code while chasing a driver failure, not by a person.
- **Cause:** whether the earlier download's file is still there, Go looked up in the file
  system, and a phone's copy in the shared Downloads is a content:// address Go can't look
  at, so every one counted as there.
- **Seam:** the phone's shared storage: the copy is the media store's row, which other apps
  delete.
- **Fix:** the download-deleted-asks-not branch. oskit/open's Exists asks Android for the
  copy's row, a ContentResolver query, and a stat elsewhere; the downloads list asks it
  through system's FileExists. The desktop's check is as before.
- **Guard:** downloads' TestAPhonesDeletedSharedCopyDownloadsAgainWithNoQuestion, which
  fails on the old check, and drive_android's download_again, which deletes its copies
  through the media store and downloads again in both Mobile shells.

## A status read through grep -q under pipefail said the opposite, 2026-12-15

- **Seen:** a VM check refused to start in 8 runs of 8, saying the Mac's screen was locked
  while `deskrig status` said it wasn't (2026-12-15). release.sh's own locked-screen check
  had the same form, the other way round: a locked screen read as unlocked, never seen
  because it had only run unlocked.
- **Cause:** under `set -o pipefail`, `deskrig status | grep -q <line>` fails whenever grep
  finds its line: grep exits at the match, deskrig is still writing the lines after it and
  gets SIGPIPE, and the pipeline's status is deskrig's.
- **Seam:** any command whose output is read by `grep -q` in a script with pipefail.
- **Fix:** capture first, then grep: `s=$(deskrig status); grep -q '^screen locked: true' <<<"$s"`.
  release.sh (release-lock-read) and pwa's gate-vm.sh do so.
- **Guard:** release's fake-deskrig test, which prints the locked line and more after it.
  New scripts capture first; a check that has only ever run one way is tried the other way
  too.

## A tap on one of several notifications reached no site on Android, 2026-12-16

- **Seen:** with two or more of the app's notifications in the shade, a tap opened only the app,
  not the site's page or the file, and cleared them all. Stable 0.3.15 on Android 14, Dev
  0.3.16 on Android 17, with the app open or shut. One notification alone always worked.
- **Cause:** Android bundles an app's notifications that have no group of their own, from two,
  and the bundle's tap is the app's start (the event log's `notification_clicked` names
  `ranker_group`, or `Aggregate_…Section` from Android 16). In that bundle opened with its arrow,
  Android 14 gives a tap on a notification to nothing.
- **Not enough:** a group for each, with no summary. Android 14 leaves those alone; Android 16 and
  later bundle them too, 3 s after the second is shown (GroupHelper's `isGroupChildWithoutSummary`).
- **Seam:** any notification posted with `NotificationManager.notify`. From 16 on, six groups or
  more of one or two each are bundled whatever they have (`AUTOGROUP_SPARSE_GROUPS_AT_COUNT`).
- **Fix:** a site's notifications are one group and the finished downloads another, each with a
  summary of ours (oskit's `NoteGroup`), whose tap is the newest one's, or the Downloads page.
  Android 10 leaves the summary, an empty row, when the last one is tapped: the app takes it away.
- **Missed:** every test showed one notification. `clear_data` in drive_android worked round
  "the group's summary" taking a tap on 2026-11-26, and nobody asked what it did to a person.
- **Guard:** drive_android's `groups_in_the_shade`, with the app shut, 5 s after the second.

## A notification bug was worked around in a test and never raised, 2026-12-16

- **Seen:** with two of the app's notifications in the shade, Android 14 bundled them, and a
  tap on the bundle opened only the app and cleared them all (pwa's pushes part, 2026-12-16).
  drive_android had met it on 2026-11-26: downloads' tap "opened the group's summary" while an
  update notification showed too. The test turned the app's updates off in clear_data and
  carried on, so every part since showed one notification at a time.
- **Cause:** the app posts its notifications with no group, so Android makes its own bundle
  once two show, and the bundle's tap isn't ours. The test's fix removed the second
  notification instead of asking why the tap went wrong.
- **Seam:** any test change that removes a condition a person also meets (a second
  notification, an update bar, a banner) to make a part pass.
- **Fix:** the entry above; drive_android's `groups_in_the_shade` shows two at once.
- **Guard:** a test change that steers around app behaviour a person would meet is raised to
  the orchestrator as a bug the same day, with the evidence, before or with the workaround.

## A site's service worker lost when the app ends on screen, 2026-12-17

- **Seen:** on Android 10, with the app shut, a tap on a site's notification started the app and
  opened no page: in Work, in two of the 0.3.16 Stable's runs of `page_notifications`, and
  probably in Main the day before, whose app log is lost. The log of the second said "The
  notification event has finished: Disk cache error", then "a click wasn't delivered: 2".
- **Cause:** content couldn't read the worker's script. Work's index of stored scripts
  (`Service Worker/ScriptCache/index-dir/the-real-index`) listed none, and its directory time was
  the script's own, so each later start trusted it and looked no further. By Chromium's code a new
  store's first index can be saved without a script being stored in the same few milliseconds. It
  is saved again 20 s after a change, or as the app leaves the screen
  (`SimpleIndex::OnApplicationStateChange`). The test force-stopped the app, on screen, 2.5 s after
  the script was stored. Read from the saved files and the code, not yet made to happen on purpose.
- **A person meets it** when the app dies on screen, by a crash or an update, within about 20 s of a
  site first storing its worker, and only in that race. One tap opens no page; content then
  deletes the worker's registration, and a push subscription with it, so the site has to set both
  up again on a later visit. Swiped away, the app has left the screen first, so the index is saved.
- **Seam:** Chromium's simple cache, which is every workspace's script store; not Android 10's alone
  by the code, though seen only there.
- **Fix:** none, decided 2026-12-17. Chrome has the same gap by the code: the cache and the script
  store are Chromium's, unpatched here, and nothing found in Chrome saves the index sooner; not
  made to happen in either. Saving it as a worker is first stored would be a Chromium patch to carry
  through every upgrade. If it is ever seen outside a test, propose the fix upstream:
  `SimpleIndexFile::SyncWriteToDisk` reads the directory's time as it writes, after the list of
  entries was taken, so a file made between the two is left out and the index still looks fresh.
  The time read before the list is taken would have the next start see a newer directory and
  rebuild the index from the files.
- **Missed:** the test's own force stop stood in for a person closing the app, which never ends it
  on screen. The first failure kept no app log, and a pass of the part alone was read as a rare fault.
- **Guard:** drive_android's `leave_app` presses Home before the stop and checks that the index
  lists every stored script. The log lines in notifications.cc name a click that wasn't delivered.

## The active tab out of sight in a long list, 2026-12-23

- **Seen:** 0.3.17 on the Mac, with some 25 tabs open: a new tab was below the end of the tab
  list, in Standard and in Curve, and neither list scrolled to it.
- **Cause:** nothing in Standard's lists, Curve's or Terminal's brought the active tab into
  view. Fox and Minimal each had code of their own for it, which also ran as other tabs came
  and went, so a tab closing elsewhere pulled the list from under someone scrolling it. And
  Standard's strip on top couldn't scroll at all: past 56px a tab, more of them pushed New Tab
  out of the window.
- **Seam:** a rule one shell follows and nothing asks of the next: a new shell, or a new list
  in one, starts without it.
- **Fix:** `ui/tabInView.js`, one watcher on the element that scrolls, for all five desktop
  shells; Standard's strip scrolls.
- **Missed:** the docs asked it of Fox alone, and every test had a handful of tabs, which fit.
- **Guard:** rule 37 of what every shell does, checked by shell-contract.cjs in every desktop
  shell with 24 tabs in a small window, on the side and on top; `pbshell-tabs.cjs` for folded
  groups, the sidebar shown again, and the strip's New Tab and drag space.

## Curve's menus under its New Tab, 2026-12-24

- **Seen:** in a test of a branch, on Curve: a right-click on a pinned tab opened its menu across
  New Tab, and the item there couldn't be clicked. It was on main and in the Mac's Dev
  0.3.18-dev.202612232016 too.
- **Cause:** New Tab stays at the top of the list as the tabs scroll behind it, with a z-index to
  lie over them. The list was no layer of its own, so that z-index counted in the whole shell,
  where Curve's menus, their cover, the command bar and the dialogs have none: New Tab was drawn
  over them and took their presses.
- **Seam:** shell layers, as with the menu under the crash page.
- **Fix:** the list is a layer of its own (`isolation: isolate`).
- **Missed:** the change's tests asked that New Tab lies over the tabs and takes a press, never
  that anything lies over New Tab; the design guide's rule on layers was not checked against it.
- **Guard:** arshell-tabs.cjs opens a pinned tab's menu, a tab's and the Space's across New Tab
  and clicks the item there; a press on New Tab beside a menu only closes it.

## An extension's question left out sites it reaches, 2026-12-24

- **Seen:** by reading, while putting permissions into words: an extension that runs scripts in
  every page and names no site under `host_permissions` was added with "It asks for no
  permissions".
- **Cause:** the engine sent the manifest's `permissions` and `host_permissions` as written.
  The sites of `content_scripts` are neither, though a script there reads and changes the page.
- **Seam:** what the manifest says and what Chromium grants for it.
- **Fix:** `AppendSites` lists Chromium's own `effective_hosts()` for the question and for
  Settings. It is a list apart (`Extension.Sites`): `Hosts` decides whether an extension may
  read tabs' addresses, and the sites of scripts don't give that.
- **Missed:** the test extension and the store's ones we use name every site both ways.
- **Guard:** drive_extensions.py adds one with scripts alone, and Settings has to name its site.

## An extension's question was drawn twice over Settings, 2026-12-24

- **Seen:** a picture of Settings, Install package…: the same question twice, the shell's over
  Settings' own and off to its side, since 2026-11-11. The first test to press Settings' own
  answer, with an update that asks for more, had no effect.
- **Cause:** Go sends the question to the shell and to Settings, and each drew it. The shell's
  covers the whole window, so Settings' couldn't be pressed. Its one use was to take Escape,
  as the shell's never took the keyboard: over a store's page, keys went on to the page.
- **Seam:** a question drawn by the shell, and the page under it that has the keyboard.
- **Fix:** the shell alone draws it, takes the keyboard while it is up and gives it back
  (`takeKeyboard`, sdk/keyboard.js), in each desktop shell. Closing the page that asked
  answers no.
- **Its first try broke more:** `takeKeyboard` imported `focusPage` from shell.js. Settings'
  build shares the toolbar's module, so shell.js came into it, and Settings told the window
  a layout of its own with no shell and no page: in the mock window no press reached the toolbar. (The
  real window takes a page's messages on that page's channel alone.)
  channel.js says why nothing there may do that. Each shell now gives its own `focusPage`.
- **Missed:** extensions.cjs opens Settings on a page of its own, where the two never overlap,
  and had a check that both were there.
- **Guard:** extensions.cjs checks that Settings draws none and that the shell has the keyboard
  while it asks, and that no page's build but a shell's reports a layout; drive_extensions.py, that the question has the engine's own focus.

## The app ended when an extension couldn't be added, 2026-12-24

- **Seen:** the first real-app run of a package made wrong on purpose: the app ended with
  "Check failed: instance_. Init() was never called" from load_error_reporter.cc. So did Load
  unpacked on a folder with no extension in it.
- **Cause:** Chromium's installers report every install and load that fails to
  `LoadErrorReporter`, which Chrome makes in `ChromeExtensionSystem`. Our own extension system
  stands in for that one, and never made it. Cancel at the question takes another way. Behind
  it was a second, in a build with DCHECKs: `Extensions::OnPackageInstalled` asked every error for
  its detail, which one from the unpacker, a damaged package's, doesn't have.
- **Seam:** what Chrome's own classes set up for //extensions, which nothing asks of ours until
  the code that needs it runs.
- **Fix:** `Extensions` makes the reporter before anything can be installed, and asks an error for
  its detail only when it has one.
- **Missed:** every real-app check added an extension that was good, and the mock engine's failed
  install is Go's own, so Settings' line for it had only been seen there. It mattered less while
  extensions were off by default.
- **Guard:** drive_extensions.py's `extension` part adds a package cut short and a folder with no
  extension, and Settings has to say so each time.

## The app ended when an extension asked for the cookie stores, 2026-12-24

- **Seen:** by reading, looking for more of what the entry above found:
  `chrome.cookies.getAllCookieStores`, open to any extension with the `cookies` permission, calls
  `GetCookiesApiDelegate()` with no check, and ours was Chromium's default, null.
- **Cause and seam:** as above: what Chrome's own classes answer for //extensions and ours doesn't.
- **Fix:** `api_client.cc` answers with the one store, the profile's own.
- **Looked at with it:** every other delegate of `ExtensionsAPIClient` that is null here and every
  object `ChromeExtensionSystem` makes. `system.display` checks for its own and answers "not
  available", and an app outside the browser is refused before one is needed. The file system's and app windows' are reached by Chrome's old packaged apps alone,
  and Chrome's private APIs by its own pages and extensions.
- **Guard:** drive_extensions.py's `extension` part has the test extension ask for the stores.

## A press sent before the page had painted, 2026-12-24

- **Seen:** the Mac app's own tests run inside a test VM: links_checks counted every press one
  short, and two extension parts never got the question before adding. Each had lost its first
  press on a page just opened; the button showed the pointer over it and nothing came of it.
- **Cause:** the test's. page_click pressed as soon as the page's elements were there. The three
  lost presses went out 249, 304 and 746 ms before the page's first paint. Those that came
  through before a paint were 12 to 131 ms ahead of it. A VM paints later than a Mac.
- **Seam:** a page that has loaded and a page that is on screen are two moments. A person only
  ever presses the second.
- **Fix:** page_click waits for the page's first paint, and stops the part by name after 10 s
  without one.
- **Missed:** on a real Mac the paint follows the load closely enough that no press was lost.
- **Guard:** the wait itself, in the one function every part presses pages through.
- **After it, the same day:** leave_checks stopped with "the page never painted". Its page was
  empty, and an empty page paints nothing, so the wait could never end. The page has words now.
  app_link_checks stopped the same way: its page held only a frame, whose paint is the frame's
  own. It has words too. The rest of `app` and basics ran past the wait on next-b6.
  Missed as only the parts that had lost a press ran again with the wait, not every part that
  presses a page. Guard: a change to page_click runs the whole of `app` before it is handed over.
- **And in Settings, 2026-12-25:** a press on an extension's switch in a test VM changed nothing,
  once in three runs, and the search field kept the keyboard, so it never reached the page. Its
  presses go another way than page_click and had none of this. It may have come before the first
  paint, or while the closing menu was still over the switch: the log can't tell. Now they wait
  for both, and say which one it was.

## A quit that crashed on a message to an extension that never started, 2026-12-24

- **Seen:** Mac Dev 0.3.18-dev.202612240805 with Bitwarden installed ended in a crash as it quit,
  after the tabs were saved. A cookie set just before was gone at the next start, 2 times of 2: a
  sign-in made right before the quit.
- **Cause:** Bitwarden's background uses `chrome.webNavigation`, which we don't have, so its
  service worker never starts and messages to it wait. They go last, with the profile's services,
  and each then reaches for one of them. //extensions asks first whether the profile is still
  valid (`IsValidContext`); ours said yes to the end, and Chromium stops the app at a service
  asked of a profile being destroyed. The profile itself, which writes the last cookies as it
  closes, comes after.
- **Seam:** as above: what Chrome's own classes answer for //extensions and ours doesn't.
- **Fix:** `Extensions` has its browser client answer no from the moment the services go.
- **Missed:** the extensions we test with all start, and Bitwarden was only ever installed. No
  part looked at the exit code of an app it closed.
- **Guard:** drive_extensions.py's `extension_quit` part: an extension whose background never starts, a
  port opened to it, a cookie, and a quit that has to end cleanly and keep it.

## Extensions that keep their settings in chrome.storage.sync lost them, 2026-12-24

- **Seen:** trying the most used extensions. SponsorBlock's options page opened with a warning that sync
  is off, and each `chrome.storage.sync` call, Dark Reader's too, answered that sync is not available.
- **Cause:** `//extensions` makes the store for `storage.local` alone. The one for `sync` is its embedder's
  to add, by `AddAdditionalValueStoreCaches`, which does nothing unless overridden, and ours didn't.
- **Seam:** `ExtensionsAPIClient`: a call left at its default is an API that is declared and answers an error.
- **Fix:** a store of ours for `sync`, in the profile, with Chrome's limits.
- **Missed:** our own test extension uses `storage.local`, and the docs said `chrome.storage` runs. The
  try of the most used ones judged SponsorBlock by the part it skips, and not by its options.
- **Guard:** drive_extensions.py, sites: `sync` keeps a value over a restart, and refuses an item over 8 KB.

## An extension's message box ended the app, 2026-12-25

- **Seen:** trying the most used extensions on the build for a Stable. Tampermonkey's popup ended the
  app some seconds after it opened, every time, and in the builds before it too.
- **Cause:** an extension's popup, background page and offscreen page send alert, confirm, prompt and
  the question before a page is left to Chromium's `AppModalDialogManager`, which draws none itself:
  it runs a factory its embedder sets, unchecked. We never set one.
- **Seam:** `ExtensionHost` answers `GetJavaScriptDialogManager` itself, so what we do for a tab
  (engine/browser/dialogs.h) never reaches a page of an extension that isn't in a tab.
- **Fix:** a factory whose dialogs answer themselves, a task later, with nothing shown: alert returns,
  confirm and prompt hear Cancel, and a page that asks before it is left is left
  (engine/extensions/browser/page_dialogs.cc).
- **Missed:** the sweep of every chrome.* function runs in a tab, where the question is ours, and asks
  nothing that isn't a chrome.* function. Tampermonkey didn't ask every time: a try of it earlier
  that day, on a build that ends with it too, went by.
- **Guard:** drive_extensions.py, page_dialogs: each question from a popup and from an offscreen
  page, a hundred in a row, and one open as its popup is closed.
- **Known limit:** the person isn't shown the question, so what an extension asks this way can't be
  agreed to from its popup. From its options page, a tab, it shows.

## An extension could end the app, two ways, 2026-12-24

- **Seen:** trying the most used extensions. Adding Google Translate ended the app as it was
  installed; Tampermonkey's popup ended it as its button was pressed; and Grammarly ended it as a
  text box got the keyboard, so with a page in front that takes the keyboard by itself the app
  ended at every start. Every window went.
- **Cause:** two things Chromium's extension code takes for granted that we never made. Its
  installer asks `ExtensionSystem::content_verifier()` for the store's key, with no check for null,
  when a package brings the store's signed list of its files, and ours answered null: the rare
  package does, and Google's own are among them. And `chrome.i18n.getAcceptLanguages` reads the pref
  `intl.accept_languages`, which nobody had registered, and an unregistered pref ends the app.
- **Seam:** the services and prefs //extensions expects its embedder to have. Nothing says so when
  one is missing until some extension asks.
- **Fix:** a content verifier with the store's key, never started, so it checks nothing more; and
  the pref, registered with the locale we answer everywhere else.
- **Missed:** the extensions we tested with, and our own, do neither. Null was written there on
  purpose, as "no content verification", without looking at who else asks.
- **Guard:** drive_extensions.py: a package whose list the store didn't sign is refused with a
  message, which passes through the same call; and an extension calls `getAcceptLanguages`. A package
  with a good list can only be the store's own: Google Translate, by hand.

## An extension for one site was told of every tab, 2026-12-24

- **Seen:** found by reading, before extensions were on by default in a Stable. An extension that
  asks for one site was given the address, title and icon of every tab, by `chrome.tabs`' answers
  and events. The question before adding it names that one site.
- **Cause:** `seesTabs` asked whether an extension names any host at all, not whether the tab is on
  one of them.
- **Seam:** Chrome's API answered by us: the function is ours, and so is each check Chrome makes
  around it.
- **Fix:** `seesPage` asks of each tab's address, by Chromium's rule.
- **Missed:** it was known and written down, among the checks to discuss, while the flag was off.
  Turning the flag on didn't go through that list, and the test extension asks for `tabs` and every
  site, so no test could tell.
- **Guard:** core/app's TestAnExtensionSeesOnlyItsSitesTabs, with an extension of one site, of none
  and with `tabs`; and drive_extensions.py's `sites` part in the real app.

## An extension that asked about disks ended the app, 2026-12-24

- **Seen:** by calling every `chrome.*` function there is, after two crashes of the same kind. An
  extension with the `system.storage` permission ended the app by `getInfo`, by `ejectDevice`, or
  by listening for a disk.
- **Cause:** `chrome.system.storage` asks Chromium's `StorageMonitor`, which Chrome makes as it
  starts and we never did. Nothing there checks for null.
- **Seam:** the services and prefs //extensions expects its embedder to have, as for the content
  verifier and the languages.
- **Fix:** `Extensions` makes one, and takes it down after the services that use it. It watches the
  disks from the first extension that asks.
- **Missed:** the two before were fixed one at a time, as real extensions met them, and nobody
  looked for the rest.
- **Guard:** drive_extensions.py's `every_function` part: an extension with every permission calls
  every function and listens to every event (484 of them), in its page and its worker. It fails on
  the app before this. A few functions refuse the arguments it guesses, so it can't speak for
  what comes after those.

## A quit that crashed while it asked about an extension, 2026-12-24

- **Seen:** a quit with "Add extension?" open over a store's page ended in a crash, exit -11, after
  the tabs were saved. Found by a test that stopped at its question and closed the app; nobody has
  reported it. As with the crash above, a cookie set in the last seconds can be lost.
- **Cause:** the store page's function that asked waits for the answer, and marks its install in the
  install tracker until it goes. `Extensions` freed the tracker as it ended, and the questions, with
  the functions waiting on them, only after, as the last of its members. Each then reached for the
  tracker. Chrome's tracker tells those using it that it is going; ours was only deleted.
- **Seam:** as above: the order Chrome's own services end in, which ours has to keep by itself.
- **Fix:** `Extensions` drops the questions first.
- **Missed:** every test answers the question it asks for.
- **Guard:** drive_extensions.py's `extension_quit` part quits with the question open, and has to
  end cleanly.

## A workspace's dot was an empty ring in two places, 2026-12-24

- **Seen:** at the foot of Curve's sidebar, the dots of the Spaces an import had brought with no
  colour of their own were hollow. Their headings had their colour. Looking for more of it found
  the dots under Open Link in Workspace, in the right-click menu of a page.
- **Cause:** a workspace's colour is a hex, or one of our hues as its number, which
  `paint` in `ui/hues.js` turns into CSS. These two had the number itself, which is no CSS
  colour. So it was with every workspace on one of our colours, as a new one starts.
- **Seam:** shell layers: one kept value, drawn in many places, each of which has to ask `paint`.
- **Fix:** both ask it. The other places that draw one were read, in every shell, Settings, the
  welcome and Android's own views, and they do.
- **Missed:** when the hues came, these two were passed over, and the tests' workspaces were
  planted with hex colours, which look right either way.
- **Guard:** arshell.cjs makes a Space on one of our colours and reads every dot, and pbshell.cjs
  has its workspace on one and reads the menu's, both in light and dark.

## The native layout never asked, 2026-12-24

- **Seen:** by ux. On a phone in the native Mobile layout, a site that asked for the camera, the
  microphone or notifications got no question on the screen, and its page waited for good. So did
  one Android itself had refused the app's camera, microphone or notifications to.
- **Cause:** Go sends every shell the question and waits for its answer. The native shell drew
  four kinds, downloads' and the local network's, and passed over the rest without a word.
- **Seam:** a shell written for a list of kinds that grows in Go. What it doesn't know it has to
  answer, as the page can't.
- **Fix:** the native-questions branch. The native shell draws every kind in the sheet it had, in
  the web Mobile shell's words, and Android's refusal too. One it has no words for is dismissed
  at once, so the page hears no and nothing is kept for the site.
- **Why it was missed:** it was known and written down, in the shell's own comment and in
  docs/daily-driver.md ("draws no other question of a site's yet"), and never put on a list as
  work. The phone's checks of the camera and notifications run on the web Mobile shell only.
- **Guard:** core/shells' TestEveryShellDrawsEveryQuestionGoAsks holds Go's kinds, the web
  shells' words and the native shell's to one list. drive_android's native_site_questions asks
  for each on native: Block, back, allow, and Android's yes and no.

## Curve's sidebar cut off its own buttons, 2026-12-24

- **Seen:** measuring every shell's top row for ux. On Linux the window's Close button hung 2px
  over the edge of a sidebar of the usual width, and in a narrower one it was cut off. On a Mac
  with the sidebar at its narrowest, Reload was hidden under the page.
- **Cause:** the least width, 184px, and the usual one, 240px, were chosen before the row's
  buttons were counted. Past the Mac's window buttons the row needs 215px. Off the Mac our own
  three buttons are in it too, and it needs 242px.
- **Seam:** a size chosen by eye and never held against what it has to hold.
- **Fix:** the curve-top-row branch. The least is 216px on a Mac and 244px elsewhere. One saved
  narrower is drawn at the least, and what was saved stays.
- **Why it was missed:** Curve on Linux was looked at in pictures and never measured, and the
  test of the narrowest sidebar looked only at its address.
- **Guard:** arshell.cjs checks that every button in the row lies wholly inside the sidebar, on
  the Mac at its narrowest, and on Linux as it opens and with a narrower width saved.

## Curve's top row sat above the Mac's window buttons, 2026-12-24

- **Seen:** by ux, in a picture for the homepage, then measured in a real window: the window's
  red, yellow and green buttons were centred 26px down, and Curve's icons beside them 20px. The
  bar over the page, with the sidebar hidden, was off as well.
- **Cause:** the engine asks macOS for an empty toolbar, which puts the buttons 26px down, the
  middle of the first shell's 44px row inside its 4px frame. Curve draws no frame, and its rows
  were 28px and 36px high, sized for their own icons.
- **Seam:** a place the engine sets and each shell has to match.
- **Found with it:** Fox's tabs at 24px, moved down in the same branch.
- **Fix:** the curve-top-row branch. On a Mac both rows are centred 26px down, in full screen
  too, so nothing moves when the buttons go. Linux draws its own buttons in the row, and keeps
  its height.
- **Why it was missed:** the mock has the buttons in the right place, so every picture showed
  it, but no check compared the two. The real app's captures leave the buttons out.
- **Guard:** arshell.cjs measures the icons of both rows against 26px, in full screen and with
  the sidebar at its narrowest too, and names the engine's line. fxshell.cjs does it for Fox.

## An extension that asked for the clipboard didn't get it, 2026-12-24

- **Seen:** by the tester, before any person. `every_function_checks` ended a build with DCHECKs:
  "Could not find feature for clipboardRead". An official build goes on, and drops the permission
  without a word, though the question before adding the extension had named it.
- **Cause:** a permission is in two lists, its name and its rule. Chromium keeps the names of
  `clipboardRead` and `clipboardWrite` in `//extensions` and their rules in Chrome, which we don't
  build. Chrome also answers whether a script may paste, or copy with no press, and we didn't.
- **Seam:** engine and adapter: what `//extensions` leaves to Chrome without saying so.
- **Fix:** both have rules, and the page's process and the browser answer by Chrome's own.
- **Why it was missed:** the test of the words went over the rules, so a name with none wasn't
  seen. The sweep of every function had run only on builds with no DCHECKs.
- **Guard:** TestEveryPermissionAnExtensionCanNameHasARule goes over the names, and names the two
  that are for Chrome's own extensions. drive_extensions' clipboard part copies and pastes, with
  the permissions and without.

## An extension's own tab was missing from its list of what is open, 2026-12-24

- **Seen:** by `every_function_checks`, in a build with DCHECKs, which `chrome.runtime.getContexts`
  ended with "Unexpected view type found: 0". An official build goes on, and leaves out the
  extension's own page open in a tab.
- **Cause:** `//extensions` asks what each WebContents is, a tab or a popup, and its embedder says.
  Chrome says so of every tab; we said it of popups alone.
- **Seam:** engine and adapter: what `//extensions` leaves to Chrome without saying so.
- **Fix:** a tab is marked as one as its observer is made (`engine/extensions/browser/web_contents_observer.cc`).
- **Why it was missed:** the sweep had run only on builds with no DCHECKs, and on the first one with
  them it ended earlier, at `clipboardRead`.
- **Guard:** the sweep, run on a build with DCHECKs, which is every build but an official one.

## An extension's icon by its address was refused, 2026-12-24

- **Seen:** trying real extensions. Dark Reader, React Developer Tools and Vimium each logged "The
  icon could not be read", and their buttons kept the first icon.
- **Cause:** `action.setIcon` took the path as one from the extension's folder. In Chrome it is a
  link in the script that asks, so it may be a whole address, or start from the script's folder.
- **Seam:** engine and adapter: a value Chrome treats as a link, read as a file's name.
- **Fix:** it is resolved against the script's address, and has to be the extension's own file.
- **Why it was missed:** our test extension's script is in the top folder, where both are the same,
  and the refusal went to the extension alone.
- **Guard:** drive_extensions' own_module part sets an icon in each way.

## A harmful extension's question didn't open with the next page, 2026-12-24

- **Seen:** drive_extensions' mark part: off and with the button's dot, but no question on the next
  page.
- **Cause:** the good moments were taken from `OnListChanged`, which tells of tabs opening, closing
  and coming to the front, not of a tab going to another page.
- **Seam:** Go's own events: one named for the list, used for the page.
- **Fix:** `OnNavigationFinished` too, for the tab in front, when its navigation is one
  that started: a move within the page starts none. Its loading state doesn't tell, as Blink
  shows such a move as a short load.
- **Why it was missed:** the Go test and the browser's opened a new tab or came back to the window.
- **Guard:** `TestAHarmfulExtensionIsAskedAboutAtAGoodMoment`, and the mark part.

## A sheet opened in silence, 2026-12-24

- **Seen:** by a test written to hear it. On a phone with TalkBack on, a site's question opened
  and TalkBack said nothing, in both Mobile layouts. It stayed on the page behind. In the native
  layout the question was the next swipe or two away; in the web one it was eight, past every
  button of the bars. The other sheets and dialogs open the same way.
- **Cause:** our sheets are views in the window, or elements in the shell's page, not windows of
  Android's own, whose opening TalkBack hears of. Nothing moved it to them, and nothing kept it
  out of what they cover. Chromium does send Android an event for a web dialog that appears, and
  TalkBack made no sound of it.
- **Seam:** shell layers: what a platform's own dialog does for a screen reader, one we draw has to
  do itself.
- **Fix:** while a sheet or a dialog is up, the topmost is all that can be reached. As it opens
  TalkBack goes to its title, and as the last closes, back to where it was: `Over` in Ui.kt for the
  native layout, ui/over.js for the web one, where it goes with the keyboard. The page under a web
  sheet is another view, which BrowserWindow hides from a screen reader while the shell covers it.
- **Missed:** the checks with a screen reader read a page's own controls. Those of the shells asked
  whether each thing has a name, never whether a person would come to hear it.
- **Guard:** drive_android's talkback_questions reads what TalkBack speaks as a question opens, in
  both layouts, with no swipe. mwshell.cjs checks that a sheet has the keyboard, that nothing
  behind it can be reached, that Tab stays in it, and that what had the keyboard has it again.

## A sheet's own menu hidden from TalkBack, 2026-12-25

- **Seen:** on Android 14, in a test of closing a group. In web Mobile the group sheet's ⋮ opened its
  menu on the screen, and neither TalkBack nor the test could find it.
- **Cause:** the sheet is marked modal, and has the keyboard since "A sheet opened in silence".
  Chromium shows a screen reader nothing outside a modal element that holds the keyboard, and the
  menu is drawn beside the sheet, not in it.
- **Seam:** shell layers: what is over a sheet has to be a layer too.
- **Fix:** the menu is one, as the sheet is (ui/over.js): it has the keyboard on its first row while it
  is up, and the sheet has it back after. The native layout's was reachable, but opened in
  silence; it is a layer of `Over` too.
- **Missed:** the sheets were listened to as they opened and closed. Nobody opened what they hold.
- **Guard:** mwshell.cjs and mwshell-holds.cjs look at every screen they take a picture of: no control
  on top may be inert, or outside the modal element that has the keyboard (`unheard`, lib.cjs).
  drive_android's talkback_questions opens the menu and hears its first row.

## VoiceOver didn't say what a page's alert or confirm said, 2026-12-25

- **Seen:** by the split view session, trying VoiceOver on the build that first worked with it.
  A page's alert was heard as "OK, button, example.com says, alert dialog". What it said, and
  what a confirm asked, had to be looked for by moving VoiceOver's cursor back.
- **Cause:** a screen reader reads the control the keyboard goes to and the name of the dialog
  round it. The name was who asks; the words were a line above that nothing pointed to.
- **Seam:** shell layers.
- **Fix:** the dialog-message-read branch. The words describe the OK button, or a sign-in's
  first field, in every layout for a computer. A prompt's field had them for its name already.
- **Why it was missed:** the contract looked for the words on the card and for the buttons'
  names, which a person who sees has, and nobody had heard a dialog.
- **Guard:** the shell contract's rule 15, and the VM's voiceover checks, which read the caption
  VoiceOver draws, in Standard and Curve.

## VoiceOver found nothing in the Mac app, 2026-12-25

- **Seen:** by testing, in every version tried. With VoiceOver on, the window had its three
  round buttons and nothing else: no tabs, address field, page or question. With Chromium's
  --force-renderer-accessibility all of it was there and was read out.
- **Cause:** Chromium builds its accessibility tree only once something asks for it. On a Mac
  content sees VoiceOver start and tells the app object, and turning the tree on is left to
  that object. Chrome's does it in its own class, in chrome/, which we don't have, and ours
  did nothing with what it was told.
- **Seam:** engine and adapter: a duty content leaves to its embedder, with no word when it
  isn't done.
- **Fix:** the mac-voiceover branch. PBApplication does what Chrome's does: all a screen reader
  needs while VoiceOver runs or another one says it is there, and the lighter set once any other
  tool reads the app's role. With none of them nothing is kept.
- **Why it was missed:** the app had never been used with VoiceOver on, and the checks of names
  and roles read the shell's page in a browser, where they are right.
- **Guard:** the VM's voiceover checks (docs/vm-testing.md), in Standard and Curve.

## A site's question under a page's dialog put both out of reach, 2026-12-25

- **Seen:** on the mock engine, in web Mobile, before it shipped. With a page's confirm up, a site's
  camera question came up under it, and a tap on the dialog's own OK did nothing. Only the back key
  answered it.
- **Cause:** what is up is kept in a list, and all but the last is put out of reach. The last was the
  one opened last, here the question, drawn under the dialog. The dialog had put it out of reach too.
- **Seam:** what is on top was kept in the order things opened, not in the order they are drawn.
- **Fix:** one drawn over the rest says so (`top.js`), and the one on top alone stays in reach. The
  native layout's `Over` had the same list, so TalkBack, though not a finger, and a prompt's
  keyboard went to what opened last. It is ordered so too, and what waited is read in its turn.
- **Why it was missed:** the test opened the dialog over the question, never the question under the
  dialog.
- **Guard:** mwshell.cjs opens them in both orders, and taps the dialog's own button. drive_android's
  message_over_question does on a phone, in both layouts.

## A site's question closed as a finger lifted from the bar, 2026-12-25

- **Seen:** on Android 17, in native Mobile, once in six tries: a tap 25 ms after a page's message was
  answered opened the address, and the camera question that came up meanwhile was dismissed.
- **Cause:** a page can't ask while its message holds it, so its question comes up just after the message
  closes. A press begun on the bar before that goes on to the bar as the finger lifts, whatever lies over it by
  then, and opening the address, the menu or the tabs closes a question. A question not yet laid out
  takes no touch either.
- **Seam:** Android gives the whole of a press to the view it began on.
- **Fix:** a press under way as a question comes up ends there, and one begun before the question is laid out
  is dropped (`MobileNativeShell.dispatchTouchEvent`). A press on the page stays the page's, so a link or a
  picture held as the question comes up opens no menu, which closed it too. Web Mobile keeps a question
  whatever opens over it.
- **Why it was missed:** the half second guards a question's own answers, not what lies under it; and
  drive_android's question_wait_again took the question to be up under the message, where it wasn't yet.
- **Guard:** drive_android's question_under_a_press and question_under_a_hold, and question_wait_again with the question up before the
  message and after it.

## "Too soon" was said by a view TalkBack isn't told of, 2026-12-25

- **Seen:** in review, before it shipped. An early double tap on a question's answer does nothing, and
  TalkBack says "Too soon". The native layout says it through the question's root view, which "A sheet
  opened in silence" had just marked not important to a screen reader.
- **Cause:** Android sends a service nothing from such a view unless it asks for them all.
- **Seam:** shell layers: the view that is looked through was also the one that speaks.
- **Fix:** the question's title says it (`Wait`'s voice).
- **Why it was missed:** two changes that each passed. No test listened for the words.
- **Guard:** `Wait` can't be made without saying which view speaks. No test hears it: TalkBack takes
  longer than the half second to reach an answer, so a test's double tap comes too late.

## Closing a window or quitting lost unsaved work, 2026-12-24

- **Seen:** in the Mac app, in a test. With text typed in a page that says it has unsaved work, the
  window's red button, Cmd+Q and the menu's Quit each closed it without a word, and the text was
  gone when the page came back. Closing that one tab asked, as it should.
- **Cause:** only a tab's own close ran the page's check. A window, a group, a workspace and a quit
  closed their tabs straight in the engine, and the Mac's red button and the Dock's Quit never
  reached Go before it was done.
- **Seam:** many ways to close a page, and one of them asking.
- **Fix:** the leave-site branch ([leave-site.md](leave-site.md)). Every one of them goes through one
  place in Go, which asks the pages silently first and the person once, when something would be lost.
  A Mac's logout, restart and shutdown are held for the answer. While macOS's own question about
  reopening windows after a crash is up, AppKit refuses a logout by itself, and nothing of ours asks.
- **Why it was missed:** the tab's "Leave site?" was built and tested as a tab's close, and nobody
  asked what else closes a tab. No test closed a window or quit with unsaved work.
- **Guard:** core/app's leaving_test.go takes each way to close; the contract's rule 40 holds every
  shell to the question; `drive_first_app.py leave` presses the real red button, Cmd+Q and the
  Dock's Quit.

## A Mac's logout looked like the Dock's Quit, 2026-12-24

- **Seen:** in a macOS VM, with a build that was to ask at a logout. The app took the logout for a
  quit from the Dock, and never answered macOS.
- **Cause:** a Mac app has one delegate, and only the delegate hears why the app is asked to quit.
  The receiver of links from other apps (oskit/open) made itself the delegate shortly after the
  start, and the one of ours that answers a quit was never asked.
- **Seam:** a place that holds one, taken by two parts that don't know of each other.
- **Fix:** the receiver keeps the delegate that was there before it, and passes on to it whatever it
  doesn't answer itself.
- **Why it was missed:** the way to hear of a logout was tried in a small app of its own, which had
  no receiver of links. It passed there.
- **Guard:** a quit that reaches the app without its delegate having been asked is an error in the
  log, and `drive_first_app.py leave` fails on it after the Dock's Quit.

## A link from another app took the keyboard from a question, 2026-12-24

- **Seen:** in a macOS VM. With "Quit Project B?" up, a link opened from another app. Its tab opened
  behind the question and its page took the keyboard, so a Return meant for Stay went to the page.
- **Cause:** Go gives a new active tab's page the keyboard, and so does the shell's `focusTab`.
  Neither knew of the question.
- **Seam:** the keyboard follows the active tab, and a question is no tab.
- **Fix:** while the question is up in a window, both leave the keyboard with the shell.
- **Why it was missed:** the tests pressed keys on the question as it opened, and none changed the
  tabs under it.
- **Guard:** core/app's TestALinkFromOutsideLeavesTheKeyboardToTheQuestion. It fails without the fix.

## The back key and Escape closed what was behind a question, 2026-12-25

- **Seen:** on the emulator, in web Mobile. "Close 2 tabs?" came up over the group's sheet, and the
  back key closed the sheet behind it; the question stayed, and took a second press. Read in the
  code and then tried: a page's "Leave site?" over a sheet did the same, and a big folder's Open all
  left the key to the page. In every layout, a page's own question opened under the one about unsaved
  work took Escape and the keyboard from it.
- **Cause:** a sheet is a layer of `escape.js`'s, and the back key closes the last layer before it
  looks at anything else. These dialogs were no layers. And the last layer was the one opened last,
  which a page can open under a question already up.
- **Seam:** what is on top was kept in the order things opened, not in the order they are drawn.
- **Fix:** each is a layer, and one drawn over the rest says so when it opens, so the one on top
  closes first. The question about unsaved work keeps the keyboard until it is answered
  (`keepsKeyboard`).
- **Why it was missed:** the comment said the dialog went before any sheet, and the tests pressed the
  back key on a dialog with nothing under it. The native layout had the order right.
- **Guard:** mwshell.cjs counts the presses, a question over a page's own over a sheet: one each, the
  top one first. The contract's rule 40 opens a page's question under the one about unsaved work, in
  every shell. `drive_android.py leave_group` presses the key on a phone.

## A quit with a page's message open crashed, 2026-12-25

- **Seen:** in a test Mac. Cmd+Q while a page's alert or confirm waited for its answer: the app
  crashed as it ended, two of two, and the next start said it had. The windows and tabs were
  written by then, but a sign-in made 1 or 10 seconds before was gone, its cookie and the page's
  own storage: Chromium writes those every half minute, and as it ends.
- **Cause:** the engine stops Go first and then takes its tabs down. A tab takes its message down
  with it and tells Go, which sent the news to the window's shell through an engine already
  half gone.
- **Seam:** the end of a run: Go has stopped, and the engine still tells it things.
- **Fix:** nothing the engine tells reaches Go once it has stopped. It is one check, where every
  event and hook comes in, so it holds for whatever else a tab says as it goes.
- **Missed:** no test quit with a page's message open. With a site's question open the app ends
  cleanly, so quitting at a question looked covered.
- **Guard:** drive_first_app's quit part quits with a page's alert, confirm, prompt,
  "Leave site?", sign-in, passkey request and camera question open. Each has to end with exit 0.
  And a sign-in made a second before such a quit has to be there at the next start.

## A download lost as its network went, on Android 10, 2026-12-25

- **Seen:** in a gate's run on Android 10, and again in 1 of 25 rounds of a test made for it:
  Wi-Fi and mobile data went at nearly the same moment, and the running download said Download
  failed within seconds and stayed so. The page open beside it often went on believing it was
  online. It then showed with Wi-Fi going alone too, mobile data off, in 2 of 12 losses.
- **Cause:** Chromium's listener, told on Android 10 that a network is lost, asks Android what
  network there is, and Android can still name the one that has just gone. The download's
  listener then heard "Wi-Fi", or nothing at all, and the resumer tried again at once with no
  network: in two to five seconds its tries were used up, and the download had failed. From Android 11
  Chromium takes the loss at its word.
- **Why it was missed:** the check for a download whose Wi-Fi goes leaves mobile data on, where
  the answer is right, and does it once; the page's own check does it once too. A fault that
  comes at one loss in ten passes most runs.
- **Seam:** engine and Android: a state asked for in the middle of its change.
- **Fix:** Networks.java is told of the phone's networks and asks nothing as they change; the
  downloads hear them from it. Pages keep Chromium's listener, asked again a second after a
  loss, below Android 11.
- **Guard:** drive_android.py download_outlives_many_losses: seven losses in one download, each
  heard once by the page beside it. One download went through 30 losses on Android 10, in 4 of
  which Chromium's own listener, logged beside ours, was never told.

## A download's fifth lost network was its end, 2026-12-25

- **Seen:** on Android 14, while testing the fix above: a download that had waited and gone on
  after each of four losses of its Wi-Fi said Download failed at the fifth. So it was on every
  Android, since downloads first waited for their network.
- **Cause:** Chromium's resumer counts its tries over the download's whole life, one that
  worked as any other, and at the fifth it stops. Only a person's Resume starts the count anew.
- **Why it was missed:** the docs said "it tries five times by itself", which we took for five
  at a time, and every check took the network away once.
- **Seam:** engine and Chromium: a limit whose reach we had not read.
- **Fix:** a network that comes back resumes the waiting downloads with their count anew
  (`Downloads::NetworkChanged`). Not one that has fetched something twice, whose server can't
  go on from the middle, and not one that has failed.
- **Guard:** drive_android.py download_outlives_many_losses, which failed at its fifth loss
  before; and download_gives_up_on_a_server, so that a broken server still ends it.

## Open on a downloaded PDF downloaded it again, 2026-12-25

- **Seen:** by reading, then tried on the Mac and on Android 17: Open on a PDF in the downloads
  list left an empty tab and a second copy of the file, on the phone under a number for a name.
  The other twelve kinds that open in a tab here, tried one by one on both, each showed.
- **Cause:** the list of files the engine shows itself (`shownHere`, core/downloads) had PDFs,
  since 2026-11-22. Chrome shows them with a viewer of its own, which isn't in content, so our
  engine takes one for a download wherever it is loaded from.
- **Why it was missed:** the Go tests check that Open asks for a tab, against the mock engine,
  which loads anything; the driver opened only a text file. No one opened a PDF in the real app.
- **Seam:** Go and engine: a list of what the engine can do, kept apart from the engine.
- **Fix:** PDFs are off the list, so Open hands one to the system's app, as any document.
- **Guard:** since PDFs open in a tab here (docs/documents.md), drive_android.py documents: Open leaves one
  copy in the phone's Downloads.

## A folder uploaded on Android lost its names and its order, 2026-12-25

- **Seen:** on Android 14, in both Mobile layouts and in 0.3.18 too, a page that takes a whole folder
  got every file's contents, but as its place `primary%3ADownload%2Fphotos%2Fa.jpg` for
  `photos/a.jpg`. A site that keeps the folder's order has it wrong.
- **Cause:** a phone's picker hands content addresses, which have no name and no folders in them.
  Chromium's lister reads both and gives them beside each address; `FileChooser` kept the address
  alone, and the page was given its last part.
- **Seam:** engine and adapter: a path is a name on a computer, and only an address on a phone.
- **Fix:** each file goes to the page with the name and the folders the lister read.
- **Why it was missed:** the phone's test picked one file, where the picker gives the name, and the
  folder upload was only ever tried on a Mac.
- **Guard:** `drive_android.py folder_upload` uploads a folder with one inside it, a space and an
  accent in the names, and reads each file's place as the page does.

## The Linux driver closed windows past their question, 2026-12-25

- **Seen:** in next-b8's Linux run. A window closed with unsaved work in its page asked nothing, and
  after one of two windows closed the whole app was gone.
- **Cause:** the driver's `close` on Linux took the window down itself, where the Mac's presses the
  close button. The button asks Go first. The app went as the test then spoke to the window that had
  closed, which the driver crashed on.
- **Seam:** a driver that does what a press does by a way of its own.
- **Fix:** the driver sends the window the window manager's own close request. A window that has
  gone is an error it answers with.
- **Missed:** the change to closing was run on a Mac only, and the Linux driver was never read for it.
- **Guard:** drive_first_app's leaving part closes a window by the window manager's close and, on
  Linux, by the Close button the shell draws.

## A file dragged from the desktop landed in a Finder window, 2026-12-25

- **Seen:** in a macOS VM, `check.py`'s drags in Standard. A file dragged from the desktop reached
  the page and left it again without landing; the next two drags of it the page didn't hear at all.
  The same app had passed them in another VM an hour before.
- **Cause:** the test. This VM opens a Finder window at each start. The test ends TextEdit, macOS
  puts the next app in front, and when that is Finder its window lies over the page's boxes and
  takes the file. The app had no part in it.
- **Missed:** the check named what the page heard and not what was on the screen, and its own
  picture, which had the file in that window, was looked at last.
- **Seam:** a VM's other apps, their windows and their order, are not what a check left them at.
- **Guard:** before the first file drag the check closes Finder's windows and puts the app back in
  front, and fails by name if it can't. It finds the file's icon anew before each drag, with a shot,
  and fails by name if it shows twice.

## Closing a tab behind another said nothing, 2026-12-25

- **Seen:** on a phone, 0.3.18, in both Mobile layouts. The active tab of a group, closed by its × in
  the group's sheet with unsaved work in its page, stayed, and no question showed until one went
  back to it: the phone's shells show the next tab of the group first. Read in the code the same
  day for any tab closed from behind another, in every shell.
- **Cause:** the page asks "Leave site?", and a shell draws the question of the active tab alone.
  The question waited, unseen, until someone went to that tab.
- **Seam:** Go and the shells: a question belongs to a tab, and nothing brought its tab forward.
- **Fix:** Go makes the tab whose page asks whether to leave the active one, as Chrome does. Once
  it goes, the tab the person was in is active again. Several that ask at once ask in turn.
- **Missed:** the check of a tab's close, in drive_first_app's leave, closes the active tab.
- **Guard:** core/app's TestAPageAskingToLeaveIsShown and
  TestTabsAskingToLeaveAskOneAfterAnother, core/tabs' TestATabThatAsksComesToTheFront
  and the shell contract's rule 15, on every shell. On a phone, drive_android's leave_behind.

## TalkBack left a sheet for the page behind it, 2026-12-25

- **Seen:** on Android 16 and 17, on a busy Mac, by talkback_questions. In native Mobile the menu
  opened and was heard, and then TalkBack was on the page behind, in 2 openings of 5. A swipe past
  the end of the menu, of a site's question or of a page's message went to the page every time.
- **Cause:** a page under a sheet was hidden from a screen reader for a moment only. `Over` hides it as
  the sheet opens. The sheet then tells its layout, and BrowserWindow.setLayout sets the same
  property on the page again: it asked whether the shell covers the page, and with a native shell the
  answer was always no. So the page could be reached under every sheet, question and message there.
  TalkBack went there by itself when, half a second after a pane has opened, it took itself to be on
  nothing: it goes to the first thing in the window that can be reached, and that was the page.
- **Seam:** two places set one property of a view, and the later one didn't know of the first.
- **Fix:** the question is answered from the layout for a native shell too, which already says that a
  sheet, a message, the new tab page or a notice has the page's place.
- **Missed:** "A sheet opened in silence" (above) hid the page rightly, and a later step undid it. Its
  checks listened to what is said as a sheet opens; none asked whether the page stays out of reach.
- **Guard:** drive_android's page_out_of_reach, in both layouts: the page isn't in Android's tree some
  seconds after each has opened, and is again once it is gone. The tree is read compressed: the
  whole one, uiautomator's own way, lists hidden views too, and failed in web, which has no fault.

## The task manager read nothing, and the app then crashed as it quit, 2026-12-25

- **Seen:** in the first run of sleeping tabs in the real app, before any release: Task Manager
  only said "The memory couldn't be read. Trying again.", and quitting stopped on Chromium's dangling pointer check.
- **Cause:** two, both in the engine's reading of memory. It wrote its figures as 274877906944.0,
  which Go doesn't read as a whole number, so each reading was dropped. And it asked for the
  extensions' process map of our own pages' profile too: asking makes one, it is never taken down
  there, and it kept a pointer to the profile past its end.
- **Seam:** engine and adapter: what crosses to Go, and Chromium's services by profile.
- **Fix:** whole numbers are written whole, and the map is asked for only in the profile extensions
  run in, as `content_hooks.cc` does since 2026-12-05.
- **Missed:** the mock engine hands Go its own figures, never the engine's text, and the engine's
  part had only been compiled. The second is the same fault as the extensions' loader factory's.
- **Guard:** `tools/check_sleeping_tabs.py`, in `tools/test.sh app`, reads the figures from the
  page and fails on a quit that isn't clean. core/abi's tests hold the form the engine writes.

## Words typed in the address field went to the page, 2026-12-25

- **Seen:** on the Mac, in two of three runs of drive_first_app's stream_checks, on a busy Mac. The
  address field was pressed and had the keyboard, its text selected, and what was typed next never
  came to it. Each time a download had just finished.
- **Cause:** Standard's Downloads list opens by itself for five seconds as a download begins. It takes
  the keyboard from the page, for Escape, and gave it back however it closed. A press in the address
  field closes the list, so the page got the keyboard a moment after the field did. The same when
  someone went to the field by Cmd+L and the list closed by itself in the middle of a word. And a
  list that opened while someone typed there took the keyboard from them.
- **Seam:** who has the keyboard: the list remembered whom it took it from, not who has it now.
- **Fix:** the list gives the keyboard back only when nothing in the shell has it, and leaves it with
  someone who is typing as it opens (ui/Downloads.vue).
- **Missed:** pbshell.cjs pressed the address field while the list was up, and checked only that the
  list closed. stream_checks presses the field again when it finds the keyboard gone, so it can only
  have failed when the page took it later than the driver looked.
- **Guard:** pbshell.cjs: a press on the field, a field gone to by key, and a download that begins
  while someone types. Each time what is typed stays there, and the page isn't given the keyboard.

## What a press on an extension's button is over, 2026-12-25

- **Seen:** a review of the large set of extension fixes, before it reached main.
- **Rule:** a press lets an extension see one tab: the one shown in the window its button is in,
  while both the tab's address and the page it shows are on the site it was pressed on. Go's
  `Tab.URL` is where a tab is going, set as a load starts; the page shown is the engine's to say.
- **Seam:** Go and the engine: each knows half of where a tab is.
- **Fix:** the engine asks Go with the address it has (`SeesPressedTab`), and a click carries its
  window and tab.
- **Why it was missed:** the tests had one window, and looked only once a page had loaded.
- **Guard:** `TestAPressIsOverItsOwnWindowsTab`, and drive_extensions' press part, which has two
  windows side by side.

## The browser asks, too, whether a page may read the clipboard, 2026-12-25

- **Seen:** the same review.
- **Rule:** content asks its embedder at each read (`IsClipboardPasteAllowed`), and its own answer is
  yes. Ours is Chrome's: just after the person did something in the tab, a paste included, or an
  extension with `clipboardRead`. No site can be let read it on its own, so none is asked about.
- **Seam:** engine: a content default that an embedder is meant to replace.
- **Why it was missed:** the renderer's half was written for extensions, and pasting worked.
- **Guard:** `tools/check_clipboard.py` pastes in the address bar and in a page, by the keys and by
  its menu, after a long wait too; drive_extensions' clipboard part has the extensions.

## A test's press that came too early was lost, 2026-12-25

- **Seen:** one whole run of drive_extensions in about seven: "Load unpacked…" pressed in Settings,
  and nothing added in 30 seconds. And a page's menu that didn't open right after another had closed.
- **Cause:** the first press went 14 ms before Settings' first paint, and Chromium drops a press
  before a page's first paint. The second went to where the closed menu had been: the shell draws a
  change before the window has its new regions.
- **Seam:** the driver and the app. No person presses what isn't drawn yet.
- **Fix:** `open_extension_settings` waits for the paint, and `page_click` until the window says that
  the point is the page's, as `click_at` did for the shell.
- **Why it was missed:** only `page_click` waited for a paint, and only `click_at` for the regions.
- **Guard:** the drivers' own helpers, which every part presses with.

## A window with no page for a frame after another tab, 2026-12-25

- **Seen:** drive_first_app's browsing part stopped with "ERR no tab" right after a tab closed, 7 runs
  of 7 on a busy Mac, on every build with split view. The version before it passed 2 of 2.
- **Cause:** each pane is an element of its own, keyed by its tab, so another tab is one element going
  and another coming, where it was the same element given another tab. The SDK sent the layout at once
  for the second and at the next frame for the first. A closed tab's page is out of the window at
  once, so until that frame the window showed no page.
- **Seam:** the shells' views and the SDK's page marker: how a view is keyed decided when the
  layout went.
- **Fix:** a page's element that comes sends the layout once the view has drawn its change, with no
  frame's wait and with the old one gone already (`shell/src/sdk/regions.js`).
- **Why it was missed:** the browser tests wait until the page shows, which a frame's delay
  passes. Split view's real-app runs were its own parts, and left out browsing, which closes tabs and
  asks the page at once.
- **Guard:** the shell contract's rule 2, which holds the shell's frames back while another tab is
  made active and while the active one closes, and drive_first_app's browsing part.

## On Android a page wasn't told the app was left, the first time, 2026-12-26

- **Seen:** by the floating video's test on Android 16: its small window closed, the page still took
  itself for seen. The same with no video: Home, and the page heard nothing. Its next time it did.
- **Cause:** content passes over a page being hidden until `UpdateWebContentsVisibility` has said once
  that it is visible. The engine shows a tab with `WasShown`, which doesn't count, and only the app
  coming back said it the other way. So each new tab missed the first leaving after it opened, and its
  page went on as if it were seen.
- **Seam:** two ways of content's to say a page shows, of which one alone is remembered.
- **Fix:** the window says it as it puts a page on the screen (`BrowserWindow.showPage`).
- **Missed:** every check of leaving the app looked at what is ours, tabs, downloads, notifications,
  and none asked a page.
- **Guard:** drive_android's page_told_the_app_is_left: the first and the second leaving, in the first
  tab and in a new one, each told once, and a tab behind another told nothing.

## A press in the shell just after a tab closed lost the keyboard, 2026-12-25

- **Seen:** on the Mac, twice in one run of drive_extensions on a busy Mac, right after the settings
  tab had closed: Enter in the address field did nothing, and the Extensions button showed no menu.
- **Cause:** Go gives the keyboard to the tab left as a tab closes. The engine holds that back until the
  window shows the tab, and then gives it to the page. A press in the address field in between didn't
  drop the tab that waited, so the page took the keyboard from the field. The moment is some
  milliseconds long, and longer on a busy Mac.
- **Seam:** who has the keyboard: the engine dropped the waiting tab for a press in a page and for the
  shell's own request, and never heard of a press in the shell.
- **Fix:** a press of the mouse in the shell drops the waiting tab (`Engine::ShellPressed`). A key
  doesn't: a second Cmd+W comes to the shell in that moment too.
- **Missed:** the checks of that moment only pressed keys, and the drivers that close a tab and then
  press got there too late to meet it, all but once.
- **Guard:** drive_first_app's press_after_close_checks holds the shell's layout for half a second and
  presses the address field in that time. Before the fix the typing was lost in five runs of five.
  A press after the tab was shown kept it each time.

## An extension's requests to this device were held for a question, 2026-12-25

- **Seen:** a password manager set to a server on the same computer: its page's request got neither
  an answer nor an error, and the server heard nothing.
- **Cause:** Chromium sorts pages into public, local and this device, and asks before one reaches a
  more private address. It doesn't know an extension's addresses and asks the embedder. Chrome says
  this device; we said nothing, so an extension counted as a public site. Its page waited for an
  answer to a permission question, and its worker, which can't be asked, was refused.
- **Seam:** two questions of content's with quiet defaults: `DetermineAddressSpaceFromURL`, and
  `ShouldServiceWorkerInheritPolicyContainerFromCreator`, without which the first answer never
  reaches a worker: its rules come from its script's response, and content doesn't ask us there.
- **Fix:** the extensions' client answers both as Chrome's does (`content_hooks.cc`). A worker's
  rules are kept with its registration, and content puts an extension's right as it reads them at a
  start (`service_worker_database.cc`), so one added before the fix has them from the next start.
  Tried with Bitwarden added on the Dev before it, 2026-12-26.
- **Why it was missed:** drive_extensions' every_function part met it, took it for the rule and
  started the app with its server marked as a public one.
- **Guard:** drive_extensions' local_server part: an extension allowed on the address reaches it from
  its page and its worker, one that isn't reads nothing, a public site's worker doesn't reach it,
  and its page is asked as before.
  And every_function, without the mark.

## The Android app grew by 32 MB through one small library, 2026-12-26

- **Seen:** the APK of 0.3.20-dev.202612260655 was 171.1 MB, the one before 139.1 MB:
  `resources.arsc` had gone from 0.8 to 25.8 MB, and the Java code had grown by 6 MB.
- **Cause:** floating video drew on the view in Chromium's `components/thin_webview`. Its Java
  target depends on `components/browser_ui/modaldialog`, that on `browser_ui/widget`, and that on
  Chrome's own texts, which the APK then carried in every language.
- **Seam:** a Java target brings the resources of everything below it, and nothing strips them.
- **Fix:** a surface of our own (`VideoSurface` in `video_window_android.cc`), over content's
  `Compositor`, as the app's window has. No Chromium patch.
- **Why it was missed:** the dependency was read for what it draws, not for what it brings, and
  the APK's size was looked at by nobody: every test passes with a larger file.
- **Guard:** release.sh stops when a file grew by 5 MB or more (docs/releasing.md).

## On Android a link didn't open its page while a video floated, 2026-12-26

- **Seen:** in Dev 0.3.20-dev.202612260807. A video in Android's small window, a link tapped in
  another app: the app came up on the video's page, and the link's was in a tab behind it.
- **Cause:** the app back in front, we closed the small window with content's
  `CloseAndFocusInitiator`, which also shows the video's tab, after Go had shown the link's.
- **Seam:** two things choose the tab, Go and content.
- **Fix:** coming back only hands the video to its page (`kReturned` in `video_window_android.cc`),
  or to the small view when another tab shows by then. Only the view's own button goes to the tab.
- **Why it was missed:** the design said "our icon or a link" puts the video back in its page, as
  if both were one, and the tests came back by the icon alone.
- **Guard:** drive_android's video_as_the_app_is_left: a link in another app while the video floats.

## The blocker's own scripts broke a page between them, 2026-12-28

- **Seen:** on Android, a page stayed on its loading picture for good. The panel said 0 blocked
  on this page. Stable 0.3.20 had it too; on Android 16 it stuck 6 times of 6, and
  opened 5 of 5 with Block ads off.
- **Cause:** a page gets one script for each group of lists, here Ads and Trackers, in one scope.
  Each brought uBO's helper `proxyApplyFn`, which keeps its state on itself and finds it by its
  own name. The second took the name, so the first's stand-in for `Function.prototype.toString`
  found the second's state, where the function it stands for is itself. Reading any function's
  text then ended in "Maximum call stack size exceeded". The rules run in a random order, and in
  2 orders of 12 the page got by.
- **Seam:** uBO's scripts are written for one script a page; our groups make it two or more.
- **Fix:** the list build has the helper hold its own state (`tools/lists/own-state.mjs`). It
  reaches the apps with the lists, with no update of the app. The app's library then puts each
  group's script in a function of its own (`in_own_scope`, `core/blocking/lib/src/lib.rs`), so
  no helper of one group can take another's name.
- **Why it was missed:** the blocker's tests give a page the scripts of one group. Of some 25,000
  sites the lists have script rules for, 11 get the helper from both groups.
- **Guard:** `tools/lists/own_state_test.mjs`, two scripts with such a helper in one page; and
  each build of the lists runs uBO's own twice in one page, and keeps the published resources
  if it fails. In the library, `each_groups_script_has_a_scope_of_its_own`.

## A split with Settings in it was forgotten at a restart, 2026-12-28

- **Seen:** by reading the code, as our pages became ordinary tabs, then in a test. Two sites and
  Settings side by side came back after a restart as single tabs. No site's tab was lost.
- **Cause:** our pages aren't kept in the session, and a split with a tab that isn't kept was
  left out whole (`sessionNode` in `core/app/session.go`).
- **Seam:** the session keeps some tabs, a split holds any.
- **Fix:** the split is kept without our page, and its other panes share the room.
- **Why it was missed:** the design of splits took one with our page in it as rare, and no test
  restarted with one.
- **Guard:** `TestOurPagesInGroupsAndSplitsLoseNoWebTabOverARestart`.

## On a phone, Save a Copy of a document saved nothing, 2026-12-29

- **Seen:** by hand on an Android 10 emulator. Save a Copy in the menu did nothing and said nothing;
  the log had `mkdir /data/local/tmp/…: permission denied`.
- **Cause:** the copy was first written in the system's temporary folder, to be copied from there
  into Downloads. On Android Go's name for that folder is one no app may write in.
- **Seam:** a path every desktop has, taken for one a phone has too.
- **Fix:** no temporary file: `Downloads.KeepAs` writes what the viewer gave straight into the folder.
  A copy that still can't be saved now says "Couldn't save a copy", and why. The native Mobile
  layout, whose menu is its own, had no Save a copy at all and Print greyed out: both are there now.
- **Why it was missed:** the test and the Mac's driver save where the folder is there, and the phone's
  driver never pressed Save a Copy.
- **Guard:** `TestAFilledInPDFAsksBeforeItGoes`, with no temporary folder, and `drive_android documents`, which saves a
  copy in both Mobile shells and compares its size.

## On a phone, a document's tab showed content:// and lost a typed address, 2026-12-29

- **Seen:** by the driver's first run on Android 16. The bar of a PDF's tab read
  `content://media/external/downloads/…`, and an address typed there ended in "Can't reach".
- **Cause:** a phone's download is a shared copy whose address is `content://`, and the bar shows a
  tab's address. A document's tab goes nowhere by design, and an address typed in it was still sent
  to it.
- **Seam:** `Tab.URL` was a web address to every shell; a document's is only where its file is.
- **Fix:** the bar and the tab cards show the file's name, or say File, for `tab.document`. `loadURL`
  opens an address asked for in a document's tab in a web tab beside it.
- **Why it was missed:** the feature was built and driven on the Mac first, where the address is the
  file's own path, and its checks tried every way for the page to leave the tab and none for the person.
- **Guard:** `TestAnAddressTypedInAPDFsTabOpensBeside`, and the `documents` parts of `drive_android`
  and `drive_first_app`.

## A PDF printed a blank sheet after every page, 2026-12-29

- **Seen:** in macOS's print panel on a test Mac: a file of four A4 pages said "All 8 Pages". Letter pages were right.
- **Cause:** the viewer prints pictures of its pages, each on paper of its own size and as wide as it. A4's size
  isn't whole in dots, so the picture came out a hair taller than the sheet and ran on to a second.
- **Seam:** the viewer counts in points, Chromium's paper in whole dots.
- **Fix:** each picture is a point shorter than its sheet.
- **Why it was missed:** the viewer's check looked at what was laid out for paper and never printed it.
- **Guard:** the viewer's check prints four files, A4 and Letter, and counts the sheets.

## An extension's popup opened empty, 2026-12-29

- **Seen:** on Android 10, twice, in a build of what waited to land, never published: the popup's
  sheet with nothing in it, in both Mobile layouts.
- **Cause:** scripts had just begun to be kept compiled on disk. The renderer lets an extension's
  pages offer theirs (`engine/extensions/renderer/content_renderer_client.cc`), and the browser
  hadn't been told to take them, which it treats as a page breaking the rules and ends it.
- **Seam:** a scheme is registered for this twice, in the renderer and in
  `ContentClient::AddAdditionalSchemes`. Nothing says so when one is missing.
- **Fix:** `code_cache_schemes` has the extensions' scheme, as Chrome's has.
- **Why it was missed:** the change was tried on websites alone, and drive_extensions wasn't run
  with it. Two of its parts fail on such a build, every_function and web_store, neither by name:
  a page that stops after one call, and a popup that opens and answers nothing. Its own popup
  checks pass: the test extension's script had 503 characters, and Chromium offers none under
  1,024.
- **Guard:** that script is longer now, and the first part checks that it is kept with the popup
  still there. On a phone, `extensions_on_the_phone` opens a store extension's popup.

## One site could tell what another had loaded, 2026-12-28

- **Seen:** by reading the code, then in a test with three sites, 5 times of 5. A file one site had
  loaded came from the cache for the next, at once and over the same open connection, so a site
  could learn by timing which others had been visited. A name and password given to a site's server
  also went along when another site loaded its file. Up to 0.3.22; on Linux, where the code was the
  same, up to 0.3.17.
- **Cause:** content leaves to the app whether the cache, the connections and those sign-ins are
  kept by site. Chrome turns that on in its own start-up, and we never had.
- **Seam:** content leaves these to the app, and says nothing when the app doesn't choose.
- **Fix:** `NetworkAsInChrome` (`engine/common/main_delegate.cc`), and
  `split_auth_cache_by_network_anonymization_key` for each network context (c3d4fb7ff). The scripts
  kept compiled are by site from their first day (951cab0d6).
- **Why it was missed:** nothing looked wrong. Pages loaded, and a little faster.
- **Guard:** `tools/drive_first_app.py sitecaches`, and on a phone
  `tools/check_site_caches_android.py`.

## A site's https only was forgotten at a restart, 2026-12-29

- **Seen:** in a test. A site that asks to be reached over https only was asked over http again
  after a restart, 5 times of 5. Up to 0.3.22; on Linux, where the code was the same, up to 0.3.17.
- **Cause:** Chromium keeps the list only in a file the app names, and we named none.
- **Seam:** `ConfigureNetworkContextParams` names each of the network's files by hand, and one left
  out is kept in memory alone, without a word.
- **Fix:** the file has its name, Chrome's own (3d6d5680e).
- **Why it was missed:** the app tries https first by itself, so a page typed or pressed went there
  anyway, and only what a page loads showed it.
- **Guard:** `tools/drive_first_app.py httpslist`, clearing too.

## A download on the Mac had no mark, 2026-12-28

- **Seen:** by reading the code, then on a clean Mac: macOS's check of a program from the internet
  goes by a mark the browser puts on the file, and ours put none. Up to 0.3.22.
- **Cause:** content asks the app for the service that marks a file, and we gave it none. Given
  Chromium's own, the file still had no mark: it adds its details to one macOS makes only for an
  app whose Info.plist asks for it, and that takes in every file the app writes.
- **Seam:** `GetQuarantineConnectionCallback` returns nothing by default, and a download goes on.
- **Fix:** Chromium's service, with the mark set first and on downloads alone, videos the app puts
  together among them (`engine/browser/downloads_mac.mm`, 869899b9f). The service's reply is
  wrapped, as an app that quits just then drops it: on a build made to wait there it crashed 5
  times of 5 without that, and none with it.
- **Why it was missed:** a download opens with no mark too, only without macOS's check, and no
  test looked at the file.
- **Guard:** `tools/drive_first_app.py mark`. The quit has no check of its own: it needs a build
  that waits.
