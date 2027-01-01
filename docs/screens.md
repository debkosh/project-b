# Screens

Every screen, sheet, popup, notice and page the app has ever had designed, and how to bring each
up. Written by `tools/screens_doc.py` from `shell/e2e/screens.json`, which ux keeps. Which shells
show each one isn't kept here: `node shell/e2e/screens.cjs` brings every entry up in every shell,
light and dark, and writes `build/screens/index.html` and each shell's own list,
`build/screens/<shell>.json`.

**361 screens, 69 not yet brought up by the runner.**

## Pages

- **New tab page** `page.newtab` ([doc](daily-driver.md#a-new-tab)): A tab has no page yet, such as the first tab of a new window or one opened with New tab.
  on a phone.
- **New tab: over a scene** `newtab.background` ([doc](wallpapers.md#what-a-person-gets)): A background is chosen: the scene fills the new tab page, and what the page holds sits lower, on a soft card.
  the shell sends `{"t": "setPref", "name": "background", "value": "{\"scene\":\"ranges\",\"looks\":{}}"}`; the shell sends `{"t": "newTab"}`.
- **Background** `newtab.background.panel` ([doc](wallpapers.md#the-panel)): The new tab page's Background is pressed: the scenes, a colour for each part, ready-made colours, and whether the sun and moon follow the time.
  the shell sends `{"t": "setPref", "name": "background", "value": "{\"scene\":\"ranges\",\"looks\":{}}"}`; the shell sends `{"t": "newTab"}`; click the button **Background**.
- **New tab: Frequently visited** `newtab.frequent` ([doc](daily-driver.md#a-new-tab)): A new tab opens after some sites have been visited, so they show as tiles at the top.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/one"}`; wait for the page to load; the shell sends `{"t": "newTab"}`.
- **New tab: Tiles** `newtab.density.tiles` ([doc](design-system.md#on-a-phone)): Density set to Tiles: the new tab page's sites and bookmarks as large tiles, four to a row.
  on a phone; the shell sends `{"t": "setPref", "name": "density", "value": "tiles"}`; the shell sends `{"t": "navigate", "text": "https://example.com/one"}`; wait for the page to load; the shell sends `{"t": "newTab"}`.
- **New tab: List** `newtab.density.list` ([doc](design-system.md#on-a-phone)): Density set to List: every section of the new tab page as one-line rows.
  on a phone; the shell sends `{"t": "setPref", "name": "density", "value": "list"}`; the shell sends `{"t": "navigate", "text": "https://example.com/one"}`; wait for the page to load; the shell sends `{"t": "newTab"}`.
- **New tab: Recently closed** `newtab.closed` ([doc](daily-driver.md#tabs-come-back-and-closed-ones-reopen)): A new tab shows up to three tabs closed lately, each a row that reopens it.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/closed"}`; wait for the page to load; click the button **Tabs**; click the button **/^Close /**; click the button **/^Recently closed/**.
- **New tab: Bookmarks** `newtab.bookmarks` ([doc](bookmark-folders.md#on-the-mobile-web-shell)): A new tab shows the bookmarks as tiles while Bookmarks › On the new tab page is on, as it is from the start.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu bookmarks.toggle`; wait 500 ms; press Escape; fire `menu tab.new`.
- **New tab command box** `page.newtab.standard` ([doc](daily-driver.md#a-new-tab)): Someone opens a new tab in Standard and gets its search box for tabs, history, actions or the web.
  on a desktop; fire `menu tab.new`.
- **Curve split view** `view.split.curve` ([doc](arshell.md#the-model)): In Curve, someone puts two tabs side by side in split view.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; the shell sends `{"t": "newTab", "text": "https://example.org/"}`; wait for the page to load; fire `menu arshell.splitAdd`.
- **Terminal split panes** `view.panes.terminal` ([doc](shells.md#the-terminal-shell)): In Terminal, someone splits the window into panes, side by side or stacked.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu tmshell.splitRight`.
- **Settings: Profile** `settings.profile` ([doc](settings.md#sections)): Someone opens Settings, which starts on Profile.
  on a desktop; fire `menu app.settings`.
- **Settings: Sync (off)** `settings.sync.off` ([doc](sync.md#the-screens)): Someone opens Sync in Settings before setting it up.
  fire `menu app.settings`; click the button **/^Sync/**.
- **Settings: Sync (on)** `settings.sync.on` ([doc](sync.md#the-screens)): Someone opens Sync while it's connected: the server row, Sync details, passphrase, backup code, Turn off.
  Not brought up yet: needs -sync-server
- **Sync details** `settings.sync.details` ([doc](sync-details.md#the-page)): Someone opens Sync details from the Sync card.
  Not brought up yet: needs -sync-server (the row shows only while sync is on)
- **Settings: Passwords (section)** `settings.logins` ([doc](passwords.md#settings-privacy-passwords)): Someone opens Passwords in Settings: the Passwords and Passkeys rows.
  fire `menu app.settings`; click the button **/^Passwords/**.
- **Passwords, none saved** `settings.passwords.empty` ([doc](passwords.md#settings-privacy-passwords)): Someone opens the Passwords list before saving any.
  the shell sends `{"t": "passwordsManage"}`.
- **Passwords list** `settings.passwords` ([doc](passwords.md#settings-privacy-passwords)): Someone opens the Passwords list with saved logins.
  fire `logins …`; the shell sends `{"t": "passwordsManage"}`.
- **Passkeys, none saved** `settings.passkeys.empty` ([doc](passkeys.md#seeing-and-deleting-them)): Someone opens the Passkeys list before saving any.
  fire `menu app.settings`; click the button **/^Passwords/**; click the button **Passkeys**.
- **Passkeys list** `settings.passkeys` ([doc](passkeys.md#seeing-and-deleting-them)): Someone opens the Passkeys list with saved passkeys.
  fire `passkey create own user=asha`; wait 300 ms; the shell sends `{"t": "answerPasskey", "id": 1, "action": "own", "text": ""}`; wait 300 ms; fire `menu app.settings`; click the button **/^Passwords/**; click the button **Passkeys**.
- **Settings: Appearance** `settings.appearance` ([doc](settings.md#sections)): Someone opens Appearance: theme, accent colour, tab layout or address bar, shell, menu bar.
  fire `menu app.settings`; click the button **/^Appearance/**.
- **Appearance: Density** `settings.appearance.density` ([doc](design-system.md#on-a-phone)): On a phone, Appearance's Density: Compact, Tiles or List, how much the new tab page and the lists fit.
  on a phone; fire `menu app.settings`; click the button **/^Appearance/**.
- **Settings: Start and search** `settings.start` ([doc](daily-driver.md#search-engines-and-one-suggestion-source)): Someone opens Start and search: what opens at start, and the search engine.
  fire `menu app.settings`; click the button **/^Start and search/**.
- **Settings: Workspaces** `settings.workspaces` ([doc](workspaces.md)): Someone opens Workspaces in Settings, or holds a workspace chip on a phone.
  the shell sends `{"t": "openWorkspaceSettings"}`.
- **Settings: Bookmarks** `settings.bookmarks` ([doc](bookmark-folders.md#where-bookmarks-show)): Someone opens Bookmarks in Settings: where bookmarks show.
  fire `menu app.settings`; click the button **/^Bookmarks/**.
- **An installed app's window** `webapp.window` ([doc](web-apps.md#what-the-person-sees)): Someone opens an installed app: its page under a bar with Back, Reload, its name and a menu.
  Not brought up yet: a second window, which the runner doesn't open: web-apps.cjs has its pictures
- **Settings: Apps, none installed** `settings.apps.empty` ([doc](web-apps.md#what-the-person-sees)): Someone opens Apps in Settings before installing a site.
  on a desktop; fire `menu app.settings`; click the button **/^Apps/**.
- **Settings: Downloads** `settings.downloads` ([doc](settings.md#downloads)): Someone opens Downloads in Settings: the folder, Ask where to save, naming.
  fire `menu app.settings`; click the button **/^Downloads/**.
- **Settings: Privacy and sites** `settings.privacy` ([doc](settings.md#privacy)): Someone opens Privacy and sites: Protection, Clear browsing data, Sites, Secure DNS.
  fire `menu app.settings`; click the button **/^Privacy and sites/**.
- **Block lists** `settings.blockLists` ([doc](blocking.md#the-persons-choices)): Someone opens Block lists from Protection.
  fire `menu app.settings`; click the button **/^Privacy and sites/**; click the button **Block lists**.
- **Sites, none yet** `settings.sites.empty` ([doc](settings.md#privacy)): Someone opens Sites before any site keeps data or asks for anything.
  the shell sends `{"t": "openSiteSettings"}`.
- **Sites** `settings.sites` ([doc](settings.md#privacy)): Someone opens Sites with sites that keep data.
  fire `siteData shop.test 1 120000`; the shell sends `{"t": "openSiteSettings"}`.
- **A site's settings** `settings.site` ([doc](site-features.md#the-site-panel)): Someone opens Site settings from the site panel, or a site in Sites.
  the shell sends `{"t": "navigate", "text": "https://meet.test/room"}`; wait for the page to load; fire `siteData meet.test 2 3000000`; the shell sends `{"t": "setSiteSetting", "origin": "https://meet.test", "kind": "camera", "value": "allow"}`; the shell sends `{"t": "openSiteSettings"}`.
- **Settings: Sparks** `settings.sparks` ([doc](site-features.md#sparks)): Someone opens Extensions in Settings, whose sparks are under the extensions. It is called Sparks on a phone, and while Flags › Extensions is off.
  fire `menu app.settings`; click the button **/^(Sparks|Extensions)/**.
- **Settings: Extensions** `settings.extensions` ([doc](extensions.md#the-ui)): Someone opens Extensions in Settings, by the menu's Extensions or Manage extensions in the puzzle menu.
  on a desktop; fire `menu app.extensions`.
- **Settings: Keyboard** `settings.keyboard` ([doc](menus-shortcuts.md#the-settings-page)): Someone opens Keyboard on a desktop: Keys template and every shortcut.
  on a desktop; fire `menu app.settings`; click the button **/^Keyboard/**.
- **Settings: About Project B** `settings.about` ([doc](settings.md#about)): Someone opens About: version, updates, channel, release notes, Run setup again.
  fire `menu app.settings`; click the button **/^About Project B/**.
- **About, checking for updates** `settings.about.checking` ([doc](updates.md#settings)): Someone picks Check for Updates… from the menu.
  on a desktop; fire `menu app.checkUpdate`.
- **Settings: Flags** `settings.flags` ([doc](flags.md)): Someone opens Flags, below the line in Settings' list.
  fire `menu app.settings`; click the button **/^Flags/**.
- **Settings: Web features** `settings.webFeatures` ([doc](web-features.md#in-settings)): Someone opens Web features, below the line in Settings' list.
  fire `menu app.settings`; click the button **/^Web features/**.
- **Settings: Open source licences** `settings.licences` ([doc](licences.md#the-page)): Someone opens Open source licences, at the end of About Project B.
  fire `menu app.settings`; click the button **/^About Project B/**; click the button **Open source licences**.
- **Settings search results** `settings.search` ([doc](settings.md#search)): Someone types in Search settings.
  fire `menu app.settings`; click the searchbox **Search settings**; type `theme`.
- **Settings on a phone: list of sections** `settings.phone.list` ([doc](settings.md#on-a-phone)): Someone opens Settings on a phone.
  on a phone; fire `menu app.settings`.
- **History** `history` ([doc](daily-driver.md#history-and-bookmarks)): Someone picks Show All History.
  the shell sends `{"t": "navigate", "text": "https://a.test/"}`; wait for the page to load; fire `menu history.show`.
- **History, empty** `history.empty` ([doc](daily-driver.md#history-and-bookmarks)): Someone opens History before visiting anything.
  fire `menu history.show`.
- **Bookmarks, empty** `bookmarks.empty` ([doc](bookmark-folders.md#what-the-person-sees)): Someone opens Bookmark Manager before bookmarking anything.
  fire `menu bookmarks.show`.
- **Bookmark Manager** `bookmarks` ([doc](bookmark-folders.md#what-the-person-sees)): Someone opens Bookmark Manager with a bookmark in it.
  the shell sends `{"t": "navigate", "text": "https://example.com/docs"}`; wait for the page to load; fire `menu bookmarks.toggle`; wait 300 ms; fire `menu bookmarks.show`.
- **Bookmark search results** `bookmarks.search` ([doc](bookmark-folders.md#what-the-person-sees)): Someone types in Search bookmarks.
  fire `menu bookmarks.show`; click the searchbox **Search bookmarks**; type `zzz`.
- **Downloads, empty** `downloads.empty` ([doc](daily-driver.md#downloads)): Someone opens the Downloads page before downloading anything.
  fire `menu downloads.show`.
- **Downloads** `downloads` ([doc](daily-driver.md#downloads)): Someone opens the Downloads page after downloading a file.
  fire `download https://example.com/files/report.pdf`; wait 1500 ms; fire `menu downloads.show`.
- **Task Manager** `tasks` ([doc](sleeping-tabs.md#the-look)): Someone opens Task Manager from the menu, to see how much memory the app uses.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu tasks.show`.
- **Search downloads (phone)** `downloads.phone.search` ([doc](daily-driver.md#downloads)): On a phone, someone presses Search on the Downloads page.
  on a phone; fire `menu downloads.show`; click the button **Search**.
- **Welcome** `welcome.hello` ([doc](onboarding.md#the-pages)): The first start of a new profile, or Run setup again, opens the welcome.
  the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`.
- **Welcome: Which browser do you come from?** `welcome.bring` ([doc](onboarding.md#the-pages)): Someone presses Get started on a desktop.
  on a desktop; the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`; click the button **Get started**.
- **Welcome: Pick your style** `welcome.style` ([doc](onboarding.md#the-pages)): The style step: colour, layout, shell.
  on a desktop; the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`; click the button **Get started**; click the button **Continue**.
- **Welcome: How you work** `welcome.work` ([doc](onboarding.md#the-pages)): The workspaces and keys step on a desktop.
  on a desktop; the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`; click the button **Get started**; click the button **Continue**; click the button **Continue**.
- **Welcome: Protection** `welcome.protection` ([doc](onboarding.md#the-pages)): The Block ads, Warn before dangerous sites and Automatic updates step.
  on a desktop; the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`; click the button **Get started**; click the button **Continue**; click the button **Continue**; click the button **Continue**.
- **Welcome: You're set** `welcome.done` ([doc](onboarding.md#the-pages)): The last step: make default browser, then Start browsing.
  on a desktop; the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`; click the button **Get started**; click the button **Continue**; click the button **Continue**; click the button **Continue**; click the button **Continue**.
- **Welcome: Pick your style (phone)** `welcome.phone.style` ([doc](onboarding.md#the-pages)): On a phone, someone presses Get started.
  start with `-platform=android`; on a phone; the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`; click the button **Get started**.
- **Welcome: Extras for any page (phone)** `welcome.phone.extras` ([doc](onboarding.md#the-pages)): The phone's step that turns the built-in sparks on or off.
  start with `-platform=android`; on a phone; the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`; click the button **Get started**; click the button **Continue**.
- **Welcome: Protection (phone)** `welcome.phone.protection` ([doc](onboarding.md#the-pages)): The phone's Protection step.
  start with `-platform=android`; on a phone; the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`; click the button **Get started**; click the button **Continue**; click the button **Continue**.
- **Welcome: You're set (phone)** `welcome.phone.done` ([doc](onboarding.md#the-pages)): The phone's last step.
  start with `-platform=android`; on a phone; the shell sends `{"t": "newTab", "text": "chrome://welcome/"}`; click the button **Get started**; click the button **Continue**; click the button **Continue**; click the button **Continue**.
- **Profiles picker** `picker` ([doc](profiles.md#profiles)): Someone picks Profiles…, or a start with --picker, which opens a window of its own that lists the profiles.
  Not brought up yet: needs the dev server started with -root=<profiles.json folder> -picker; the page is at /picker/, not in a tab
- **Splash** `splash` ([doc](shells.md#the-splash)): For a moment as a window opens, before it knows its tabs and layout: the app's name, centred on the window's own colour, which then fades into the shell.
  Not brought up yet: each shell's .splash has no role and is aria-busy only until the first snapshot arrives, a few milliseconds; the welcome's own splash (WelcomeApp.vue) is aria-hidden and plays only on a first start that fills the whole window
- **Appearance: Show only the site's name** `settings.appearance.siteOnly` ([doc](ux-guide.md#the-address-at-rest)): Appearance's switch that has the address bar show only the site's name at rest; off, the whole address.
  fire `menu app.settings`; click the button **/^Appearance/**.
- **Scan QR code (Android)** `native.scanner.any` ([doc](passkeys.md#the-scanner)): On a phone, Scan QR code in the menu, or Sign in on a computer in Settings' Passkeys: the camera's picture with a frame, Close and the torch over it, and a panel at the foot that says what the code read holds, with one big button that does it.
  Not brought up yet: Android's own screen (ScanActivity.java); on the mock, fire scanner plays it, /mock/regions' scanPanel is the panel, and fire scanPress presses it

## Bars

- **An installed site's slim bar** `webapp.android.away` ([doc](web-apps.md#on-android-in-the-one-window)): On Android, an installed site's page goes to another site, as when signing in: that site's host, and a close that goes back.
  Not brought up yet: on Android only: web-apps.cjs has its pictures
- **Pop-ups blocked indicator** `site.popups-blocked` ([doc](site-features.md#pop-ups)): Project B blocked a pop-up the page opened without a tap, and the address field counts it.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `popup https://example.com/popup`.
- **Download bar: failed** `downloads.bar.failed` ([doc](shells.md#the-mobile-shell)): On a phone, a download fails ("Couldn't download …", Retry).
  on a phone; fire `download https://example.com/files/broken.zip`; fire `downloadsFail`.
- **Update downloading** `update.downloading` ([doc](updates.md#states-and-how-each-ends)): A new release is downloading: Fox shows a bar with its progress and Cancel; the other shells show nothing until it is ready.
  Not brought up yet: needs a release server; fxshell only (UpdateBar.vue role=status)
- **Update failed** `update.failed` ([doc](updates.md#states-and-how-each-ends)): An update didn't download: Fox shows a bar saying why, with Try again when trying again can help; the other shells show it in Settings › About.
  Not brought up yet: needs a failing release server; fxshell only
- **Crashed last time** `crash.notice` ([doc](daily-driver.md)): The app starts after the last run crashed.
  with `crash.log` in the profile; wait 500 ms.
- **Find in page** `find.bar` ([doc](daily-driver.md#find-in-page)): The person presses the find key.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu find.open`.
- **Toolbar** `bar.toolbar` ([doc](shells.md#the-mobile-shell)): Always at the foot of a phone window: the address pill, the tab count and the ⋯ menu button.
  on a phone.
- **Toolbar on top** `bar.toolbar.top` ([doc](shells.md#the-mobile-shell)): While Appearance › Address bar is at the top, the bar sits under the phone's status bar, and the group strip stays at the foot.
  on a phone; the shell sends `{"t": "setAddressBarPosition", "text": "top"}`; wait 500 ms.
- **Toolbar on one of our pages** `bar.toolbar.ours` ([doc](shells.md#the-mobile-shell)): One of our own pages is showing, such as History or Downloads, so the pill shows that page's title with a close button.
  on a phone; fire `menu history.show`.
- **Group strip** `bar.groupStrip` ([doc](groups.md#tab-groups)): The active tab is in a group: a strip over the toolbar, an up arrow that opens the group's sheet, the group's tabs as tiles from the left with the open one ringed in the group's colour and a small × on its corner, any of them closed by a swipe up, and + at the far right.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/article"}`; wait for the page to load; fire `contextMenu https://example.com/linked/one`; click the menuitem **In group**.
- **Download bar: notifications offer** `bar.download.offer` ([doc](daily-driver.md#downloads)): The first download, while notifications are off, shows its name and a line asking to show progress in notifications, with Allow.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `download https://example.com/files/offered.zip`; fire `downloadsStall`.
- **Download bar: running** `bar.download.running` ([doc](daily-driver.md#downloads)): A download is running: its name, plus round Pause and Cancel buttons (a failed one shows the warning mark and Retry instead).
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `download https://example.com/files/offered.zip`; fire `downloadsStall`; click the button **Allow**; fire `download https://example.com/files/big.zip`; fire `downloadsStall`.
- **Download bar: done** `bar.download.done` ([doc](daily-driver.md#downloads)): A download has just finished: "name downloaded" with Open; the crash report's "saved to Downloads" looks the same.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `download https://example.com/files/offered.zip`; fire `downloadsStall`; click the button **Allow**; fire `download https://example.com/files/big.zip`.
- **Saved passwords bar** `bar.password` ([doc](password-autofill.md#the-ui)): A press on a sign-in field of a site with saved logins shows them as chips over the foot of the page, with Manage.
  on a phone; fire `logins …`; the shell sends `{"t": "navigate", "text": "https://shop.example/login"}`; wait for the page to load; fire `form …`; fire `form …`.
- **Bookmarks bar** `bar.bookmarks` ([doc](bookmark-folders.md#where-bookmarks-show)): While Bookmarks › Bar is on, the chosen folder's bookmarks show as a bar: across the top of the page on a desktop, as chips by the toolbar on a phone.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu bookmarks.toggle`; wait 500 ms; press Escape; the shell sends `{"t": "setPref", "name": "bookmarksBar", "value": "true"}`.
- **Bookmarks in the sidebar** `bar.bookmarks.sidebar` ([doc](bookmark-folders.md#where-bookmarks-show)): Bookmarks in the sidebar is turned on and there is a bookmark, so they show under the tabs (Standard, tabs on the side).
  on a desktop; the shell sends `{"t": "setPref", "name": "bookmarksSidebar", "value": "true"}`; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu bookmarks.toggle`; wait 500 ms; press Escape.
- **Terminal prompt line** `bar.prompt.terminal` ([doc](shells.md#the-terminal-shell)): In Terminal, the prompt line at the bottom holds the address, after a > mark.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load.
- **Terminal window strip** `bar.windows.terminal` ([doc](shells.md#the-terminal-shell)): In Terminal, the strip along the top lists the open windows (tabs) as chips.
  on a desktop.
- **Standard sidebar with pinned tabs** `bar.sidebar.standard` ([doc](windows.md#pinned-tabs)): In Standard with the tabs on the side (Settings › Appearance › Tab layout: Vertical), someone pins a tab: it goes to the top of the sidebar with a rule under the pins, then New Tab and the other tabs.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu tab.pin`; the shell sends `{"t": "newTab", "text": "https://example.org/"}`; wait for the page to load.
- **Standard tabs on top** `bar.tabstrip.standard` ([doc](shells.md#the-reference-shell)): In Standard, someone picks Tabs on Top from the View menu, or the button beside the menu (Settings › Appearance › Tab layout: Horizontal): the tabs run in a strip above the toolbar, pins first.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu tab.pin`; the shell sends `{"t": "newTab", "text": "https://example.org/"}`; wait for the page to load; the shell sends `{"t": "setTabLayout", "text": "horizontal"}`.
- **Curve sidebar** `bar.sidebar.curve` ([doc](arshell.md#the-model)): In Curve, the sidebar down the left: the address, the Space's Favorites as icons, its name and menu, its pinned tabs over a rule, New Tab and the tabs, and at the foot a dot for each Space, New Space and Settings.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "newTab", "text": "https://example.org/"}`; wait for the page to load; fire `menu tab.pin`.
- **Fox tab strip** `bar.tabstrip.fox` ([doc](shells.md#the-fox-shell)): In Fox, the tabs run along the top of the window, with New Tab after them and List all tabs at the end.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; the shell sends `{"t": "newTab", "text": "https://example.org/"}`; wait for the page to load.
- **Minimal tab bar** `bar.tabbar.minimal` ([doc](shells.md#choosing-a-shell)): In Minimal with Settings › Appearance › Tab layout set to Horizontal, the tabs sit in a slim bar over the one-line toolbar instead of the list down the side.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; the shell sends `{"t": "newTab", "text": "https://example.org/"}`; wait for the page to load; the shell sends `{"t": "setTabLayout", "text": "horizontal"}`; wait 500 ms.
- **Tab waiting for an answer** `bar.tab.waiting` ([doc](daily-driver.md#javascript-dialogs)): In Standard, a page asks something (an alert, a confirm, a prompt) and someone switches to another tab before answering: the asking tab's row shows a ringed dot until they go back.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `alert Saved.`; wait for the alertdialog **mock.test says**; the shell sends `{"t": "newTab", "text": "https://example.org/"}`; wait for the page to load.
- **Address field: Not secure** `address.notSecure` ([doc](design-system.md)): Someone opens a plain http page: the site control at the start of the address field becomes a warning sign followed by the words Not secure.
  on a desktop; the shell sends `{"t": "navigate", "text": "http://example.com/"}`; wait for the page to load; fire `focusTab`.
- **Address field: Dangerous** `address.dangerous` ([doc](blocking.md#3-safe-browsing)): Someone opens a site that the dangerous-sites lists name, using Open anyway in the warning's Details: the site control at the start of the address field says Dangerous.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://phishing.blocking.test/login"}`; wait for the alert **/phishing\.blocking\.test may be trying to steal your information/**; click the button **Details**; click the button **Open anyway**; wait for the page to load; fire `focusTab`.
- **Address field: the whole address** `address.whole` ([doc](ux-guide.md#the-address-at-rest)): At rest the bar shows the page's whole address: its host in full ink, the path after it muted and cut at its end, https:// left out.
  click the combobox **Address** or the textbox **Address** or the button **/^Address bar, /**; type `https://www.example.com/docs/guides/getting-started/installing-on-every-platform?step=3&lang=en#requirements`; press Enter; wait for the page to load; wait 500 ms.
- **Address field: a host wider than the bar** `address.whole.wideHost` ([doc](ux-guide.md#the-address-at-rest)): A host too long for the bar is cut from its start, so its end, which names who owns it, shows; the path is hidden.
  click the combobox **Address** or the textbox **Address** or the button **/^Address bar, /**; type `https://a-rather-long-subdomain-for-the-address-bar.plain-pages.example-test.net/a/b/c`; press Enter; wait for the page to load; wait 500 ms.
- **Address field: an http address** `address.whole.http` ([doc](ux-guide.md#the-address-at-rest)): An address that isn't https shows its scheme, http://, muted before the host.
  click the combobox **Address** or the textbox **Address** or the button **/^Address bar, /**; type `http://plain.test/news/today?page=2`; press Enter; wait for the page to load; wait 500 ms.
- **Address field: being edited** `address.whole.editing` ([doc](ux-guide.md#the-address-at-rest)): The person taps or clicks the address: the field holds the whole address as plain text, selected, ready to type over.
  click the combobox **Address** or the textbox **Address** or the button **/^Address bar, /**; type `https://www.example.com/docs/guides/getting-started/installing-on-every-platform?step=3&lang=en#requirements`; press Enter; wait for the page to load; wait 500 ms; click the combobox **Address** or the textbox **Address** or the button **/^Address bar, /**; wait 500 ms.
- **Address field: the site's name only** `address.siteOnly` ([doc](ux-guide.md#the-address-at-rest)): With Appearance › Show only the site's name on, the bar shows the site's name alone at rest.
  the shell sends `{"t": "setPref", "name": "addressSiteOnly", "value": "true"}`; click the combobox **Address** or the textbox **Address** or the button **/^Address bar, /**; type `https://www.example.com/docs/guides/getting-started/installing-on-every-platform?step=3&lang=en#requirements`; press Enter; wait for the page to load; wait 500 ms.
- **Address field: a name in its own letters** `address.siteName` ([doc](ux-guide.md#site-names)): The person opens a site whose name is in its own letters: the address shows them, münchen.example, not an xn-- form.
  the shell sends `{"t": "navigate", "text": "https://xn--mnchen-3ya.example/"}`; wait for the page to load; fire `focusTab`.
- **Address field: a lookalike name** `address.siteName.lookalike` ([doc](ux-guide.md#site-names)): The person opens a site whose name could pass for another's, example.com with a Cyrillic а: the address keeps its xn-- form, so it never reads as the real one.
  the shell sends `{"t": "navigate", "text": "https://xn--exmple-4nf.com/"}`; wait for the page to load; fire `focusTab`.
- **Address field: password key** `address.passwordKey` ([doc](password-autofill.md#the-ui)): After signing in with a new password, someone closes the Save password? panel without answering: a key stays in the address field, and pressing it brings the offer back.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://shop.example/login"}`; wait for the page to load; fire `form …`; fire `form …`; the shell sends `{"t": "navigate", "text": "https://shop.example/account"}`; wait for the dialog **Save password?**; press Escape.
- **Address field: the key with the site's count** `address.sitePasswords` ([doc](password-autofill.md#the-key-its-panel-and-editing)): The site the tab is on has saved passwords: a key at the address field's end, with a badge saying how many, 9+ past nine.
  on a desktop; fire `logins …`; the shell sends `{"t": "navigate", "text": "https://shop.example.com/account/sign-in"}`; wait for the page to load.
- **Saved passwords bar: Generate chip** `bar.password.generate` ([doc](password-autofill.md#recommendations)): On a phone, someone taps into the new-password box while signing up: the bar above the keyboard has a Generate chip, beside Manage.
  on a phone; the shell sends `{"t": "navigate", "text": "https://shop.example/join"}`; wait for the page to load; fire `form …`; fire `form …`; wait for the button **Generate password**.
- **Saved passwords bar: generated passwords** `bar.password.generate.kinds` ([doc](password-autofill.md#recommendations)): On a phone, someone taps Generate: the bar above the keyboard shows three passwords to pick from, with Shorter, Longer and New passwords over them.
  on a phone; the shell sends `{"t": "navigate", "text": "https://shop.example/join"}`; wait for the page to load; fire `form …`; fire `form …`; click the button **Generate password**.

## Menus

- **Link menu** `menu.page.link` ([doc](daily-driver.md#right-click)): Someone right-clicks a link on a web page.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `contextMenu {"x":60,"y":60,"link":"https://example.com/next"}`.
- **Image menu** `menu.page.image` ([doc](daily-driver.md#right-click)): Someone right-clicks an image on a web page.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `contextMenu {"x":60,"y":60,"src":"https://example.com/cat.png","media":"image"}`.
- **Text field menu** `menu.page.field` ([doc](daily-driver.md#right-click)): Someone right-clicks in a text field on a web page.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `contextMenu {"x":60,"y":60,"editable":true}`.
- **Selection menu** `menu.page.selection` ([doc](daily-driver.md#right-click)): Someone right-clicks text they selected on a web page.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `contextMenu {"x":60,"y":60,"selection":"some words"}`.
- **Page menu** `menu.page` ([doc](daily-driver.md#right-click)): Someone right-clicks an empty part of a web page.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `contextMenu {"x":60,"y":60}`.
- **App menu** `menu.app` ([doc](menus-shortcuts.md#the-shells-menu)): Someone clicks the ☰ Menu button in the toolbar (Standard, Fox).
  on a desktop; click the button **Menu**.
- **Menu bar (off the Mac)** `menu.bar` ([doc](research/linux.md#2-the-window)): On Linux or Windows, someone presses F10 or Alt to bring up the window's own menu bar.
  start with `-platform=linux`; on a desktop; fire `key f10`.
- **Tab menu** `menu.tab` ([doc](groups.md#what-the-shells-hear-and-say)): Someone right-clicks a tab in the tab list (Standard, Curve).
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; hold the tab **/./**.
- **Tab group editor** `menu.group` ([doc](groups.md#what-the-shells-hear-and-say)): Someone right-clicks a tab group's header to name it, colour it, fold it, ungroup it or close it (Standard).
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; hold the tab **/./**; click the menuitem **/^Add Tab to Group/**; click the menuitem **New Group**; wait for the button **1 tab**; hold the button **1 tab**.
- **Workspace switcher** `menu.workspaces` ([doc](workspaces.md)): With two or more workspaces, someone clicks the workspace button at the foot of the sidebar or in the tab strip (Standard).
  on a desktop; the shell sends `{"t": "createWorkspace", "text": "Work", "color": "#d03434"}`; wait for the button **/^Workspace: /**; click the button **/^Workspace: /**.
- **Extensions menu** `menu.extensions` ([doc](extensions.md#the-ui)): Someone clicks the puzzle-piece Extensions button, which the toolbar has once an extension is installed.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; the test extension is installed; click the button **Extensions**.
- **Curve Space menu** `menu.space.curve` ([doc](arshell.md#the-model)): In Curve, someone clicks the … beside the Space's name at the top of the sidebar.
  on a desktop; click the button **Space menu**.
- **Curve folder menu** `menu.folder.curve` ([doc](groups.md#what-the-shells-hear-and-say)): In Curve, someone right-clicks a tab folder in the sidebar.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; hold the tab **/./**; click the menuitem **/^Add to New Folder/**; wait for the button **Folder**; hold the button **Folder**.
- **Curve favourite menu** `menu.favorite.curve` ([doc](arshell.md#the-model)): In Curve, someone right-clicks one of the favourites at the top of the sidebar.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu arshell.favorite`; wait for the button **/^Favorite /**; hold the button **/^Favorite /**.
- **Fox all-tabs list** `menu.alltabs.fox` ([doc](shells.md#the-fox-shell)): In Fox, someone clicks List all tabs at the end of the tab strip.
  on a desktop; click the button **List all tabs**.
- **Curve pin menu** `menu.pin.curve` ([doc](arshell.md#the-model)): In Curve, someone right-clicks a pinned tab whose tab was closed (shown muted at the top of the list): Open, Copy Address, Unpin.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu tab.pin`; the shell sends `{"t": "newTab", "text": "https://example.org/"}`; wait for the tab **/example\.org/**; wait for the page to load; click the tab **/example\.com/**; click the button **/^Close .*example\.com/**; wait for the button **/^Unpin .*example\.com/**; hold the button **/^Unpin .*example\.com/**.
- **Video downloader: a video's menu** `spark.video.rowMenu` ([doc](site-features.md#the-built-in-sparks)): Someone presses ⋯ on a video in Videos on this page: Download for each quality, Copy link, Open in new tab.
  Not brought up yet: core/sparks/builtin/video-downloader.user.js runs in a web page; the mock engine's pages run no sparks (video-downloader.cjs drives it in a real browser)
- **Back history menu** `menu.back.history` ([doc](shells.md#what-every-shell-does)): A right-click or a long press on Back or Forward in Standard or Fox: the pages that way in this tab, nearest first, then Show full history.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://one.example.com/"}`; wait for the page to load; the shell sends `{"t": "navigate", "text": "https://two.example.com/"}`; wait for the page to load; hold the button **Back**.
- **Group options** `menu.group.options` ([doc](groups.md#tab-groups)): The ⋮ in a group's sheet: Rename, Colour with the seven swatches in one row, Ungroup and Close group… (Close group, with no question, for a group of one).
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/article"}`; wait for the page to load; fire `contextMenu https://example.com/linked/one`; click the menuitem **In group**; wait for the group **/^Group /**; click the button **/^Group /**; click the button **Group options**.

## Sheets

- **Add a site to the Home screen** `webapp.android.add` ([doc](web-apps.md#on-android-in-the-one-window)): On Android, on a page that offers itself as an app, someone picks Add to Home screen… in the ⋯ menu.
  Not brought up yet: on Android only: web-apps.cjs has its pictures
- **Android refused camera/mic** `permission.os.android` ([doc](media-permissions.md)): The site is allowed, but Android hasn't let Project B use the camera or microphone.
  start with `-platform=android`; the shell sends `{"t": "navigate", "text": "https://os.test/call"}`; wait for the page to load; fire `permission camera`; click the button **Always allow**; fire `mediaOS refuse camera`; fire `permission camera`.
- **Android refused notifications** `permission.os.android-notifications` ([doc](media-permissions.md)): The site is allowed, but Android hasn't let Project B show notifications.
  start with `-platform=android`; the shell sends `{"t": "navigate", "text": "https://os.test/chat"}`; wait for the page to load; fire `permission notifications`; click the button **Allow**; fire `mediaOS refuse notifications`; fire `permission notifications`.
- **Location question on a phone** `permission.android-location` ([doc](location.md)): A site asks to use the person's location, on Android.
  start with `-platform=android`; the shell sends `{"t": "navigate", "text": "https://maps.example/"}`; wait for the page to load; fire `permission geolocation`.
- **Android refused location** `permission.os.android-location` ([doc](location.md)): The site is allowed, but Android hasn't let Project B use the location.
  start with `-platform=android`; the shell sends `{"t": "navigate", "text": "https://maps.example/"}`; wait for the page to load; fire `permission geolocation`; click the button **Always allow**; fire `mediaOS refuse geolocation`; fire `permission geolocation`.
- **Location off on this phone** `permission.os.android-location-off` ([doc](location.md)): The site is allowed, but Location is off for the whole phone.
  start with `-platform=android`; the shell sends `{"t": "navigate", "text": "https://maps.example/"}`; wait for the page to load; fire `permission geolocation`; click the button **Always allow**; fire `mediaOS off geolocation`; fire `permission geolocation`.
- **Page full screen** `page.fullscreen` ([doc](daily-driver.md#video-full-screen)): A page, such as a video, asks to fill the screen; the shell draws nothing.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `pageFullscreen`.
- **Menu** `menu.mobile` ([doc](shells.md#the-mobile-shell)): A tap on ⋯ in the Mobile bar.
  on a phone; click the button **Menu**.
- **Menu: Workspaces** `menu.mobile.workspaces` ([doc](workspaces.md)): Workspaces in the ⋯ menu, which shows when there are two or more workspaces, lists them so new tabs can open in another.
  on a phone; the shell sends `{"t": "createWorkspace", "text": "Work", "color": "#5b7fd6"}`; click the button **Menu**; click the menuitem **Workspaces**.
- **Menu: More** `menu.more` ([doc](menus-shortcuts.md#the-shells-menu)): More at the bottom of the ⋯ menu shows the menu bar's menus (and their submenus) inside the sheet, with a row to go back.
  on a phone; click the button **Menu**; click the menuitem **More**.
- **Site settings** `sheet.site` ([doc](site-features.md#the-site-panel)): A tap on the lock (or on Not secure) at the start of the address pill.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Site settings**.
- **Site settings: HTTP/3** `sheet.site.http3` ([doc](http3.md)): On a phone, an https site's sheet, under a rule after the permissions: Use HTTP/3, on unless turned off for the site, then saying it loads without.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Site settings**.
- **Tab switcher** `switcher` ([doc](shells.md#the-mobile-shell)): A tap on the tab count, or a swipe up along the bar, shows a card per tab in two columns over the page. The bar is the Tabs page's then: only the count, pressed, and the menu, with no address to see or edit.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Tabs**.
- **Switcher search** `switcher.search` ([doc](shells.md#the-mobile-shell)): Typing in the Tabs page's field, in the bar, filters the cards and gives two rows that open it in a new tab: visit the address, or search.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Tabs**; click the textbox **Search tabs or visit a site**; type `recipes.example/soup`.
- **Switcher: Bookmarks view** `switcher.bookmarks` ([doc](bookmark-folders.md#on-the-mobile-web-shell)): While Bookmarks › In the tab switcher is on, Bookmarks at the top of the switcher shows the bookmark folders instead of the cards.
  on a phone; the shell sends `{"t": "bookmark", "url": "https://shop.example.com/", "title": "Shop"}`; wait for the dialog **Bookmarked**; press Escape; the shell sends `{"t": "setPref", "name": "bookmarksSidebar", "value": "true"}`; click the button **Tabs**; click the radio **Bookmarks**.
- **Tab card menu** `sheet.card` ([doc](shells.md#the-mobile-shell)): A long press on a tab's card in the switcher, or on a favicon in the group strip.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Tabs**; hold the tab.
- **Tab card menu: Add to group** `sheet.card.addToGroup` ([doc](groups.md#tab-groups)): Add to group in a card's menu lists the workspace's groups and New group.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Tabs**; hold the tab; click the menuitem **Add to group**.
- **Group sheet** `sheet.group` ([doc](groups.md#tab-groups)): A tap on the up arrow in the group strip, or on a group's card in the switcher: one line with the group's colour, its name (tap to rename), + for a new tab and ⋮, then its tabs as rows, each with a ×.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/article"}`; wait for the page to load; fire `contextMenu https://example.com/linked/one`; click the menuitem **In group**; wait for the group **/^Group /**; click the button **/^Group /**.
- **Tab actions** `hold.count` ([doc](shells.md#the-mobile-shell)): A hold on the tab count: New tab, New tab in group (only while in a group), and Close this tab.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; hold the button **Tabs**.
- **Address actions** `hold.address` ([doc](shells.md#the-mobile-shell)): A hold on the address in the Mobile bar, while a page shows: Paste and go, saying what it opens, while something is copied, then Copy link and Share.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/docs"}`; wait for the page to load; fire `clipboard https://recipes.example/soup`; hold the textbox **Address**.
- **Bar actions** `hold.bar` ([doc](shells.md#the-mobile-shell)): A hold on the Mobile bar on the Tabs page, or on one of our pages: Paste and go in a new tab, while something is copied, then New tab.
  on a phone; fire `clipboard https://recipes.example/soup`; click the button **Tabs**; hold the textbox **Search tabs or visit a site**.
- **Held suggestion** `hold.suggestion` ([doc](shells.md#the-mobile-shell)): A hold on a suggestion that is a page: the link sheet, plus Remove from history for a page from history.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/one"}`; wait for the page to load; click the textbox **Address**; type `example.com/one`; wait for the list **Suggestions**; hold the button **/^(?!.*Search)(?!Edit ).*example\.com\/one/**.
- **Held frequent site** `hold.site` ([doc](shells.md#the-mobile-shell)): A hold on a Frequently visited tile on the new tab page: the link sheet, then Remove.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/one"}`; wait for the page to load; the shell sends `{"t": "newTab"}`; wait for the heading **Frequently visited**; hold the button **/example/**.
- **Held closed tab** `hold.closed` ([doc](shells.md#the-mobile-shell)): A hold on a Recently closed row on the new tab page: the link sheet, then Remove from list.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/closed"}`; wait for the page to load; click the button **Tabs**; click the button **/^Close /**; click the button **/^Recently closed/**; wait for the group **Recently closed**; hold the group **Recently closed**.
- **Held bookmark** `hold.bookmark` ([doc](shells.md#the-mobile-shell)): A hold on a bookmark tile on the new tab page: the link sheet, then Edit bookmark and Delete.
  on a phone; the shell sends `{"t": "bookmark", "url": "https://shop.example.com/", "title": "Shop"}`; wait for the dialog **Bookmarked**; press Escape; wait for the list **Bookmarks**; hold the button **Shop**.
- **Folder actions** `hold.folder` ([doc](shells.md#the-mobile-shell)): Someone holds a folder on a phone: Open all, Open all in a group, Rename, Move to… when there is another folder, and Delete.
  Not brought up yet: needs a bookmark folder, and only the Bookmarks page can make one (newFolder); after that: hold {role:button,name:<folder>} on the new tab page
- **Move a folder** `hold.folder.move` ([doc](shells.md#the-mobile-shell)): Someone holds a folder, presses Move to… and picks the folder it goes into.
  Not brought up yet: (phone) needs two bookmark folders, and only the Bookmarks page can make one (newFolder); after that: hold {role:button,name:<folder>} on the new tab page, then Move to…
- **Group actions** `hold.group` ([doc](shells.md#the-mobile-shell)): A hold on a group's card in the switcher: Rename, Colour, Ungroup and Close group.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/article"}`; wait for the page to load; fire `contextMenu https://example.com/linked/one`; click the menuitem **In group**; wait for the group **/^Group /**; the shell sends `{"t": "newTab"}`; wait for the region **New tab**; click the button **Tabs**; hold the button **/^Group /**.
- **Colour** `hold.colour` ([doc](shells.md#the-mobile-shell)): Colour in a held group's or workspace's sheet lists the colours, with the current one ticked.
  on a phone; the shell sends `{"t": "createWorkspace", "text": "Work", "color": "#5b7fd6"}`; click the button **Tabs**; hold the radio **Work**; click the menuitem **Colour**.
- **Rename in a held sheet** `hold.rename` ([doc](shells.md#the-mobile-shell)): Rename in a held group's, workspace's or folder's sheet turns the sheet into a name field with Cancel and Save.
  on a phone; the shell sends `{"t": "createWorkspace", "text": "Work", "color": "#5b7fd6"}`; click the button **Tabs**; hold the radio **Work**; click the menuitem **Rename**.
- **Workspace actions** `hold.workspace` ([doc](workspaces.md)): A hold on a workspace chip in the switcher: Rename, Colour and Workspace settings.
  on a phone; the shell sends `{"t": "createWorkspace", "text": "Work", "color": "#5b7fd6"}`; click the button **Tabs**; hold the radio **Work**.
- **Link sheet** `sheet.link` ([doc](daily-driver.md#right-click)): A long press on a link in the page: New tab, In group, Copy link, Download and Share as tiles, then Copy link text.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/article"}`; wait for the page to load; fire `contextMenu https://example.com/linked/one`.
- **Link sheet: Open in workspace** `sheet.link.workspaces` ([doc](daily-driver.md#right-click)): With two or more workspaces, Open in workspace in the link sheet lists them in the sheet's place.
  on a phone; the shell sends `{"t": "createWorkspace", "text": "Work", "color": "#5b7fd6"}`; the shell sends `{"t": "navigate", "text": "https://example.com/article"}`; wait for the page to load; fire `contextMenu https://example.com/linked/one`; click the menuitem **Open in workspace**.
- **Image sheet** `sheet.image` ([doc](daily-driver.md#right-click)): A long press on an image in the page: its picture in the head, then New tab, Copy image, Download and Share, then Copy image address.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/article"}`; wait for the page to load; fire `contextMenu …`.
- **Linked image sheet** `sheet.linkedImage` ([doc](daily-driver.md#right-click)): A long press on an image that is a link: the link's tiles and then the image's, each row under its own heading.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/article"}`; wait for the page to load; fire `contextMenu …`.
- **Bookmarks bar folder** `sheet.marksFolder` ([doc](bookmark-folders.md#on-the-mobile-web-shell)): A tap on a folder chip in the bookmarks bar opens a sheet listing what it holds, with its path.
  Not brought up yet: needs a bookmark folder (only the Bookmarks page can make one); then setPref bookmarksBar true and click the folder's chip
- **Extensions** `sheet.extensions` ([doc](extensions.md#the-ui)): The Extensions tile in the ⋯ menu (only in builds with extensions) lists each extension with its pin, then Manage extensions.
  Not brought up yet: needs the extensions build tag (core/app/extensions.go) and an installed extension; the mock run has neither
- **Custom colour** `settings.workspaces.customColour` ([doc](workspaces.md)): On a phone, someone presses + among a workspace's colours.
  on a phone; the shell sends `{"t": "openWorkspaceSettings"}`; click the button **New workspace…**; click the button **Custom colour**.
- **Clear history (phone)** `history.phone.clear` ([doc](daily-driver.md#history-and-bookmarks)): On a phone, someone presses ⋯ on History.
  on a phone; fire `menu history.show`; click the button **More**.
- **A visit's actions (phone)** `history.phone.item` ([doc](daily-driver.md#history-and-bookmarks)): On a phone, someone holds a row in History.
  on a phone; the shell sends `{"t": "navigate", "text": "https://a.test/"}`; wait for the page to load; fire `menu history.show`; hold the listitem.
- **Downloads actions (phone)** `downloads.phone.more` ([doc](daily-driver.md#downloads)): On a phone, someone presses ⋯ on the Downloads page.
  on a phone; fire `download https://example.com/files/report.pdf`; wait 1500 ms; fire `menu downloads.show`; click the button **More**.
- **A download's actions (phone)** `downloads.phone.item` ([doc](daily-driver.md#downloads)): On a phone, someone presses ⋯ on a download.
  on a phone; fire `download https://example.com/files/report.pdf`; wait 1500 ms; fire `menu downloads.show`; click the button **Actions for report.pdf**.
- **Back history** `hold.back` ([doc](shells.md#the-mobile-shell)): A hold on Back in the Mobile menu: the pages back in this tab, nearest first, each its title with its site, then Show full history. A hold on Forward gives Forward history.
  on a phone; the shell sends `{"t": "navigate", "text": "https://one.example.com/"}`; wait for the page to load; the shell sends `{"t": "navigate", "text": "https://two.example.com/"}`; wait for the page to load; click the button **Menu**; hold the button **Back**.
- **Site settings: Passwords row** `sheet.site.passwords` ([doc](password-autofill.md#the-key-its-panel-and-editing)): A tap on Site settings on a site with saved passwords: the site sheet has a Passwords row with how many.
  on a phone; fire `logins …`; the shell sends `{"t": "navigate", "text": "https://shop.example.com/account/sign-in"}`; wait for the page to load; click the button **Site settings**.
- **Passwords for the site (phone)** `sheet.passwords` ([doc](password-autofill.md#the-key-its-panel-and-editing)): The Passwords row of the site sheet opens the site's saved passwords as a sheet, a row each with Show, Copy and Edit, and Manage passwords… at the foot.
  on a phone; fire `logins …`; the shell sends `{"t": "navigate", "text": "https://shop.example.com/account/sign-in"}`; wait for the page to load; click the button **Site settings**; click the button **/^Passwords/**.
- **Site settings: a certificate** `sheet.site.certificate` ([doc](cert-error-page.md#the-certificate)): On a phone, a tap on the site sheet's Certificate row: the certificate's own sheet, with Back to the site sheet.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Site settings**; click the button **Certificate**.
- **Site settings: Certificate not valid** `sheet.site.certificateNotValid` ([doc](cert-error-page.md#the-certificate)): On a phone, the site sheet of a site opened anyway past a certificate warning: the row says Certificate not valid, with why.
  on a phone; fire `certificate https://old.test/`; wait for the alert **/old\.test's certificate has expired/**; click the button **Details**; click the button **Open anyway**; wait for the page to load; click the button **/Site settings/**.
- **Connecting to your computer** `passkey.computer.connecting` ([doc](passkeys.md#the-sheet)): On a phone, someone scanned a computer's passkey QR code and pressed its button.
  start with `-platform=android`; on a phone; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`.
- **Sign in on your computer** `passkey.computer.own` ([doc](passkeys.md#the-sheet)): The computer is reached and asks for a passkey this phone has.
  start with `-platform=android`; on a phone; fire `passkey create only`; wait 300 ms; the shell sends `{"t": "answerPasskey", "id": 1, "action": "own", "text": ""}`; wait 600 ms; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`; wait 300 ms; fire `computer get`.
- **Save a passkey for a computer's site** `passkey.computer.save` ([doc](passkeys.md#the-sheet)): The computer is reached and its site makes a new passkey.
  start with `-platform=android`; on a phone; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`; wait 300 ms; fire `computer create`.
- **Passkey used** `passkey.computer.used` ([doc](passkeys.md#the-sheet)): The phone signed for the computer; the sheet stays until Done.
  start with `-platform=android`; on a phone; fire `passkey create only`; wait 300 ms; the shell sends `{"t": "answerPasskey", "id": 1, "action": "own", "text": ""}`; wait 600 ms; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`; wait 300 ms; fire `computer get`; click the button **/^Asha Rao/**.
- **Passkey saved** `passkey.computer.saved` ([doc](passkeys.md#the-sheet)): The phone saved a passkey for the computer's site; the sheet stays until Done.
  start with `-platform=android`; on a phone; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`; wait 300 ms; fire `computer create`; click the button **Save**.
- **No passkey for this site (a computer's)** `passkey.computer.none` ([doc](passkeys.md#the-sheet)): The computer asks for a site this phone has no passkey for.
  start with `-platform=android`; on a phone; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`; wait 300 ms; fire `computer get site=other.example`.
- **Couldn't reach your computer** `passkey.computer.away` ([doc](passkeys.md#the-sheet)): The computer wasn't found in a minute, or went away.
  start with `-platform=android`; on a phone; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`; wait 300 ms; fire `computer away`.
- **Couldn't connect** `passkey.computer.offline` ([doc](passkeys.md#the-sheet)): The phone can't reach the relay it meets the computer through.
  start with `-platform=android`; on a phone; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`; wait 300 ms; fire `computer offline`.
- **Project B can't use Bluetooth** `passkey.computer.noBluetooth` ([doc](passkeys.md#the-sheet)): Someone refused Nearby devices, which the phone's signal to the computer needs.
  start with `-platform=android`; on a phone; fire `bluetooth refused`; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`.
- **This phone has no Bluetooth** `passkey.computer.bluetoothNone` ([doc](passkeys.md#the-sheet)): Someone scanned a computer's passkey code on a device with no Bluetooth.
  start with `-platform=android`; on a phone; fire `bluetooth none`; fire `scanner …`; the shell sends `{"t": "run", "text": "scan.code"}`; wait 300 ms; fire `scanPress main`.
- **No app here opens this** `scan.noApp` ([doc](passkeys.md#the-scanner)): A scanned code's link is for an app this phone doesn't have.
  Not brought up yet: needs a mock fire that has no app take a link (mocksystem's NoApps); core/app/scan_test.go brings it up

## Popups

- **Camera permission prompt** `permission.camera` ([doc](daily-driver.md#permissions)): A site asks to use the camera.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `permission camera`.
- **Microphone permission prompt** `permission.microphone` ([doc](daily-driver.md#permissions)): A site asks to use the microphone.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `permission microphone`.
- **Camera and microphone prompt** `permission.camera-microphone` ([doc](daily-driver.md#permissions)): A site asks for the camera and the microphone at once.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `permission camera,microphone`.
- **Notifications permission prompt** `permission.notifications` ([doc](daily-driver.md#permissions)): After a press, a site asks to show notifications.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `permission notifications`.
- **Read the clipboard prompt** `permission.clipboard-read` ([doc](daily-driver.md#permissions)): After a press, a site asks to read what the person copied.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `permission clipboard-read`.
- **Download several files prompt** `permission.automatic-downloads` ([doc](video-streams.md#a-page-starting-downloads)): Without a click, a page starts a second download.
  the shell sends `{"t": "navigate", "text": "https://files.test/list"}`; wait for the page to load; fire `permissionQuiet automatic-downloads`; fire `permissionQuiet automatic-downloads`.
- **macOS refused camera/mic** `permission.os.macos` ([doc](media-permissions.md)): The site is allowed, but macOS hasn't let Project B use the camera or microphone.
  the shell sends `{"t": "navigate", "text": "https://os.test/call"}`; wait for the page to load; fire `permission camera`; click the button **Always allow**; fire `mediaOS refuse camera`; fire `permission camera`.
- **Location permission prompt** `permission.location` ([doc](location.md)): A site asks to use the person's location, on a Mac.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://maps.example/"}`; wait for the page to load; fire `permission geolocation`.
- **macOS refused location** `permission.os.macos-location` ([doc](location.md)): The site is allowed, but macOS hasn't let Project B use the location.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://maps.example/"}`; wait for the page to load; fire `permission geolocation`; click the button **Always allow**; fire `mediaOS refuse geolocation`; fire `permission geolocation`.
- **Location off on this Mac** `permission.os.macos-location-off` ([doc](location.md)): The site is allowed, but Location Services are off for the whole Mac.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://maps.example/"}`; wait for the page to load; fire `permission geolocation`; click the button **Always allow**; fire `mediaOS off geolocation`; fire `permission geolocation`.
- **Saved passwords list** `password.fill` ([doc](password-autofill.md#the-ui)): The person presses a sign-in field on a site that has saved logins.
  on a desktop; fire `logins …`; the shell sends `{"t": "navigate", "text": "https://shop.example/login"}`; wait for the page to load; fire `form …`; fire `form …`.
- **Save password?** `password.save` ([doc](password-autofill.md#the-ui)): The person signed in with a new login and the tab went on to another page: Save password?, with the username in a field to correct and the password as dots, with Show.
  the shell sends `{"t": "navigate", "text": "https://shop.example/login"}`; wait for the page to load; fire `form …`; fire `form …`; the shell sends `{"t": "navigate", "text": "https://shop.example/account"}`; wait for the dialog **Save password?**.
- **Update password?** `password.update` ([doc](password-autofill.md#the-ui)): The person signed in to a saved username with a different password, or corrected the name in Save password? to one the site has: Update password?.
  fire `logins …`; the shell sends `{"t": "navigate", "text": "https://shop.example/login"}`; wait for the page to load; fire `form …`; fire `form …`; the shell sends `{"t": "navigate", "text": "https://shop.example/account"}`; wait for the dialog **Update password?**.
- **Passwords for the site** `password.site` ([doc](password-autofill.md#the-key-its-panel-and-editing)): A press on the key with the count opens the site's saved passwords, a row each with Show, Copy and Edit, and Manage passwords… at the foot.
  on a desktop; fire `logins …`; the shell sends `{"t": "navigate", "text": "https://shop.example.com/account/sign-in"}`; wait for the page to load; click the button **2 saved passwords for this site**; wait for the dialog **Passwords for shop.example.com**.
- **Passwords for the site: a password shown** `password.site.shown` ([doc](password-autofill.md#the-key-its-panel-and-editing)): Show on a row of the site's passwords, once the person confirms it's them: the password in its row until Hide, the panel closes or five minutes pass.
  on a desktop; fire `logins …`; the shell sends `{"t": "navigate", "text": "https://shop.example.com/account/sign-in"}`; wait for the page to load; click the button **2 saved passwords for this site**; wait for the dialog **Passwords for shop.example.com**; click the button **Show the password for asha@example.org**.
- **Passwords for the site: a row in Edit** `password.site.edit` ([doc](password-autofill.md#the-key-its-panel-and-editing)): The pencil on a row of the site's passwords, once the person confirms it's them: the row's Username and Password as fields, with Cancel and Save.
  on a desktop; fire `logins …`; the shell sends `{"t": "navigate", "text": "https://shop.example.com/account/sign-in"}`; wait for the page to load; click the button **2 saved passwords for this site**; wait for the dialog **Passwords for shop.example.com**; click the button **Edit asha.work**.
- **Password field list: Generate password** `password.generate` ([doc](password-autofill.md#recommendations)): Someone clicks into the new-password box while signing up for a site: the list under it has Generate password, above Manage passwords…. Nothing is made until they choose it.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://shop.example/join"}`; wait for the page to load; fire `form …`; fire `form …`; wait for the menuitem **Generate password**.
- **Generated passwords** `password.generate.kinds` ([doc](password-autofill.md#recommendations)): Someone chooses Generate password: the list shows three passwords to pick from, one of letters and numbers, one with symbols too, and one easy to type, with Shorter, Longer and New passwords over them.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://shop.example/join"}`; wait for the page to load; fire `form …`; fire `form …`; click the menuitem **Generate password**.
- **Generated passwords: numbers only** `password.generate.digits` ([doc](password-autofill.md#recommendations)): Someone chooses Generate password on a box that only takes numbers, such as a six-digit PIN: just one password of numbers, as long as the box wants.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://shop.example/join"}`; wait for the page to load; fire `form …`; fire `form …`; click the menuitem **Generate password**.
- **Downloads panel** `downloads.panel` ([doc](daily-driver.md#downloads)): A download starts and the person opens Downloads.
  on a desktop; fire `download https://example.com/files/quarterly-report.zip`; click the button **Downloads**.
- **Bookmarked panel** `bookmark.panel` ([doc](daily-driver.md#history-and-bookmarks)): The star, or Bookmark in the menu, bookmarks the page and opens a panel (a sheet on a phone) to change its name or folder.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu bookmarks.toggle`.
- **Extension popup** `extensions.popup` ([doc](extensions.md#the-ui)): The person presses an extension's button; the engine draws its popup.
  Not brought up yet: engine-drawn view; an installed extension needed
- **Address: this page's row** `address.thispage` ([doc](daily-driver.md#what-the-address-field-suggests-and-when)): A tap on the address while a page shows, before anything is typed: the page's own row with Copy, Share and Edit.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/docs"}`; wait for the page to load; click the textbox **Address**.
- **Address: bookmarks row** `address.bookmarks` ([doc](bookmark-folders.md#on-the-mobile-web-shell)): A tap on the address of a page, while Bookmarks › In the address bar is on and there are bookmarks, shows them as one row of tiles beside the page's row.
  on a phone; the shell sends `{"t": "bookmark", "url": "https://shop.example.com/", "title": "Shop"}`; wait for the dialog **Bookmarked**; press Escape; the shell sends `{"t": "navigate", "text": "https://example.com/docs"}`; wait for the page to load; click the textbox **Address**.
- **Address suggestions** `address.suggestions` ([doc](daily-driver.md#what-the-address-field-suggests-and-when)): Typing in the address field lists suggestions next to it: pages, bookmarks, open tabs and a search.
  the shell sends `{"t": "navigate", "text": "https://example.com/docs/release"}`; wait for the page to load; click the textbox **Address** or the combobox **Address**; type `example.com/docs`.
- **Held button's name** `popup.holdName` ([doc](design-system.md#on-a-phone)): Holding an icon button such as the download bar's Pause for half a second shows its name in a small dark label above it.
  Not brought up yet: needs a primary-button press held 500ms without moving; the hold verb is a right click (button 2), which holdName ignores
- **Downloads list, opened by itself** `popup.downloads.peek` ([doc](daily-driver.md#downloads)): A download starts, and the list opens by itself for a few seconds to show it (Standard).
  on a desktop; fire `download https://example.com/files/report.pdf`.
- **Site settings panel** `popup.site` ([doc](site-features.md#the-site-panel)): Someone clicks the site button at the start of the address field on a web page.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Site settings**.
- **Site panel: a certificate** `popup.site.certificate` ([doc](cert-error-page.md#the-certificate)): The Certificate row of an https site's panel: the certificate in the panel's place, whether it is valid, the chain from the root down to the site, and the chosen one's fields with Copy.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Site settings**; click the button **Certificate**.
- **Site panel: Certificate not valid** `popup.site.certificateNotValid` ([doc](cert-error-page.md#the-certificate)): The panel of a site opened anyway past a certificate warning: the row says Certificate not valid, in --danger, with why under it.
  on a desktop; fire `certificate https://old.test/`; wait for the alert **/old\.test's certificate has expired/**; click the button **Details**; click the button **Open anyway**; wait for the page to load; click the button **/Site settings/**.
- **Site settings panel: HTTP/3** `popup.site.http3` ([doc](http3.md)): An https site's panel, at its foot under a rule: Use HTTP/3, on unless turned off for the site, then saying it loads without.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; click the button **Site settings**.
- **Site panel after a blocked pop-up** `popup.site.popups` ([doc](site-features.md#pop-ups)): A page opens a pop-up without a click, it's blocked, and someone clicks the address field's '1 pop-up blocked' count.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `popup https://example.com/popup`; wait for the button **1 pop-up blocked**; click the button **1 pop-up blocked**.
- **Edit bookmark** `popup.bookmark.edit` ([doc](bookmark-folders.md#where-bookmarks-show)): Someone clicks the star on a page that is already bookmarked (Standard).
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu bookmarks.toggle`; wait for the dialog **Bookmarked**; press Escape; wait 300 ms; click the button **Edit bookmark**.
- **Bookmark finder** `popup.newtab.bookmarkfinder` ([doc](bookmark-folders.md#where-bookmarks-show)): In Standard's new tab box, someone types * first to search their bookmarks by folder.
  on a desktop; fire `menu tab.new`; wait for the combobox **Search tabs, history, actions or the web**; type `*`.
- **A password's menu** `settings.passwords.menu` ([doc](passwords.md#settings-privacy-passwords)): Someone presses ⋯ at the end of a saved login.
  fire `logins …`; the shell sends `{"t": "passwordsManage"}`; click the button **More for mail.example.org, asha@example.org**.
- **A workspace's menu** `settings.workspaces.menu` ([doc](workspaces.md)): Someone presses ⋯ on a workspace's row.
  the shell sends `{"t": "openWorkspaceSettings"}`; click the button **Actions for Main**.
- **Clear history choices** `history.clear` ([doc](daily-driver.md#history-and-bookmarks)): On a desktop, someone presses Clear history….
  on a desktop; fire `menu history.show`; click the button **Clear history…**.
- **A bookmark's menu** `bookmarks.menu` ([doc](bookmark-folders.md#what-the-person-sees)): Someone presses ⋯ on a folder or bookmark.
  on a desktop; fire `menu bookmarks.show`; click the button **New folder**; click the textbox **New folder name**; type `Reading`; click the button **Make**; click the button **Actions for Reading**.
- **Video downloader: folded** `spark.video.button` ([doc](site-features.md#the-built-in-sparks)): On a page with a video, while the Video downloader spark is on, a round button with a download mark sits at the page's edge.
  Not brought up yet: core/sparks/builtin/video-downloader.user.js runs in a web page; the mock engine's pages run no sparks (video-downloader.cjs drives it in a real browser)
- **Video downloader: open** `spark.video.panel` ([doc](site-features.md#the-built-in-sparks)): Someone presses the Video downloader's button: Videos on this page lists each video with its site and Download, and has a menu for more.
  Not brought up yet: core/sparks/builtin/video-downloader.user.js runs in a web page; the mock engine's pages run no sparks (video-downloader.cjs drives it in a real browser)
- **Screen time: limit ends soon** `spark.screenTime.soon` ([doc](site-features.md#the-built-in-sparks)): With the Screen time limit spark on, a site's 30 minutes for the day are nearly used up: a pill at the page's edge says so.
  Not brought up yet: core/sparks/builtin/screen-time-limit.user.js runs in a web page; the mock engine's pages run no sparks
- **Page cleanup** `spark.pageCleanup` ([doc](site-features.md#the-built-in-sparks)): With the Page cleanup spark on, someone presses its button at the page's edge: Hide parts of this page, and Show hidden parts with how many are hidden.
  Not brought up yet: core/sparks/builtin/page-cleanup.user.js runs in a web page; the mock engine's pages run no sparks

## Cards

- **Download details** `downloads.details` ([doc](daily-driver.md#downloads)): The person opens a download row's details: source address, Copy link, folder.
  on a desktop; fire `download https://example.com/files/quarterly-report.zip`; click the button **Downloads**; wait 1500 ms; click the button **Details of quarterly-report.zip**.
- **Failed download row** `downloads.failed` ([doc](daily-driver.md#downloads)): A running download fails and its row says why, with Retry.
  on a desktop; fire `download https://example.com/files/broken.zip`; fire `downloadsStall`; fire `downloadsFail`; click the button **Downloads**.
- **Update ready** `update.ready` ([doc](updates.md#the-notice)): A downloaded release is ready to relaunch into: Standard shows a card over the page's bottom-left corner with Later and Relaunch; Mobile a bar over the toolbar with Later and Install; Minimal a Relaunch to update button; Curve a Relaunch to update row in the sidebar; Terminal "ready" and Relaunch at the end of its prompt line; Fox a bar with Relaunch to update; Mobile (native) an Install update row in its menu.
  Not brought up yet: needs launch with -version=0.3.6 -releases=<server> -app=<path> as in shell/e2e/update-notice.cjs
- **New tab: open folder card** `newtab.folder` ([doc](bookmark-folders.md#on-the-mobile-web-shell)): A tap on a folder's tile on the new tab page opens a card under its row with what the folder holds and Open all.
  Not brought up yet: needs a bookmark folder: newFolder is only a message of the Bookmarks page (its iframe), not a shell message, and the runner's ui can't reach that frame
- **Profile name and template** `settings.profile.rows` ([doc](profiles.md#profiles)): Someone opens Settings in a profile they made in the profile picker: its name and template show at the top of Profile.
  Not brought up yet: needs -root and -id (a profiles.json) at start
- **Import: Bring your things over** `settings.import` ([doc](onboarding.md#the-pages)): Someone opens Settings' Profile on a desktop, where the import wizard lists the browsers it found.
  on a desktop; fire `menu app.settings`.
- **Import: a browser's profiles and choices** `settings.import.browser` ([doc](import.md)): Someone picks a browser in the import wizard.
  Not brought up yet: needs -browsers=<browserdata/testdata/home>, which lib.start sets to an empty folder; then click 'From Chrome'
- **Import: importing / imported** `settings.import.progress` ([doc](onboarding.md#the-importer-a-module-of-its-own)): An import from a browser or a file runs and finishes.
  Not brought up yet: needs browsers in -browsers or a file chosen in an <input type=file>
- **Never saved** `settings.passwords.never` ([doc](passwords.md#settings-privacy-passwords)): The Passwords list once someone has answered Never for a site.
  Not brought up yet: needs a site's save offer answered Never (password-save.cjs form steps)
- **Secure DNS with a provider** `settings.privacy.secureDns` ([doc](secure-dns.md#what-a-person-sees)): Someone turns Secure DNS on and the provider row appears.
  fire `menu app.settings`; click the button **/^Privacy and sites/**; click the radio **Automatic**.
- **New spark editor** `settings.sparks.new` ([doc](site-features.md#sparks)): Someone presses New in Sparks.
  fire `menu app.settings`; click the button **/^(Sparks|Extensions)/**; click the button **New**.
- **View spark (built in)** `settings.sparks.view` ([doc](site-features.md#the-built-in-sparks)): Someone picks View source on a built-in spark.
  fire `menu app.settings`; click the button **/^(Sparks|Extensions)/**; click the button **Actions for Video downloader**; click the menuitem **View source**.
- **A shortcut's editor** `settings.keyboard.editor` ([doc](menus-shortcuts.md#the-settings-page)): Someone clicks an action in the shortcuts list.
  on a desktop; fire `menu app.settings`; click the button **/^Keyboard/**; click the button **/^New Tab/**.
- **About, update downloading / ready** `settings.about.update` ([doc](updates.md#states-and-how-each-ends)): An update is downloading or ready to apply at the next start.
  Not brought up yet: needs -version and -releases pointing at a manifest with a newer release (settings.cjs)
- **New folder field** `bookmarks.newFolder` ([doc](bookmark-folders.md#what-the-person-sees)): Someone presses New folder in Bookmark Manager.
  fire `menu bookmarks.show`; click the button **New folder**.
- **Rename in place** `bookmarks.rename` ([doc](bookmark-folders.md#what-the-person-sees)): Someone picks Rename… or Edit… on an entry.
  on a desktop; fire `menu bookmarks.show`; click the button **New folder**; click the textbox **New folder name**; type `Reading`; click the button **Make**; click the button **Actions for Reading**; click the menuitem **Rename…**.
- **New profile** `picker.new` ([doc](profiles.md#profiles)): Someone presses New Profile in the picker.
  Not brought up yet: needs -root and -picker; then click button 'New Profile'
- **Sync card: a problem** `settings.sync.problem` ([doc](sync.md#the-screens)): Sync can't run and its server row says why: The server signed this device out (with Reconnect…), Couldn't reach the server, The server answered with an error, Stopped: nothing arrived for 30 seconds, the keyring gave no key (with Learn more), or The server has no sync bucket at this address; each with Try again.
  Not brought up yet: needs -sync-server and a way to make it fail (unreachable, an error, a stall, a refused token, a reset or missing bucket); keyring needs -platform=linux -keyring-locked
- **Import: Allow Safari's things** `settings.import.allow` ([doc](onboarding.md#the-pages)): On a Mac, someone picks Safari in Import: macOS keeps Safari's files behind Full Disk Access, so the wizard shows where to turn it on and waits for access.
  Not brought up yet: needs a browser that Go lists as locked (Safari without Full Disk Access) in -browsers, which lib.start sets to an empty folder
- **Import: waiting for the keychain** `settings.import.keychain` ([doc](onboarding.md#the-importer-a-module-of-its-own)): While passwords import from a browser on a Mac, macOS asks whether Project B may use that browser's key in the keychain; the Passwords line says it is waiting for that answer.
  Not brought up yet: needs browsers in -browsers and the Mac's own keychain asking (the step's state "asking"); -keychain answers at once
- **Flags: Relaunch to apply** `settings.flags.relaunch` ([doc](flags.md)): Someone changes a flag in Settings › Flags: a line at the top says Relaunch to apply 1 change, with Relaunch, and the flag is tagged Relaunch to apply.
  fire `menu app.settings`; click the button **/^Flags/**; click the switch **Show window regions**.

## Dialogs

- **Install a site as an app** `webapp.install` ([doc](web-apps.md#what-the-person-sees)): On a page that offers itself as an app, someone picks Install Recipes… in the ☰ menu or File.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://recipes.example/"}`; wait for the page to load; fire `manifest …`; fire `menu app.install`; wait for the dialog **Install Recipes?**; wait for the button **Install**.
- **Install a site whose icon doesn't load** `webapp.install.drawn` ([doc](web-apps.md#what-the-person-sees)): The site's icon can't be had, so the question has the name's first letter on the site's colour.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://recipes.example/"}`; wait for the page to load; fire `manifest …`; fire `menu app.install`; wait for the dialog **Install Recipes?**.
- **The desktop couldn't add a site** `webapp.install.refused` ([doc](web-apps.md#what-the-person-sees)): On Linux, the desktop can't add the icon of a site someone installs, as Ubuntu 24.04 can't. Nothing is installed.
  Not brought up yet: on Linux only: web-apps.cjs has its pictures
- **Remove a site from the Home screen?** `webapp.android.remove` ([doc](web-apps.md#on-android-in-the-one-window)): On Android, someone picks Remove… beside a site in Settings, Apps.
  Not brought up yet: on Android only: web-apps.cjs has its pictures
- **Remove an app?** `webapp.remove` ([doc](web-apps.md#what-the-person-sees)): Someone picks Remove Recipes… in an app's own window.
  Not brought up yet: in the app's window: web-apps.cjs has its pictures
- **Page alert** `page.dialog.alert` ([doc](daily-driver.md#javascript-dialogs)): A page calls alert() and waits for OK.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `alert Saved.`.
- **Page confirm** `page.dialog.confirm` ([doc](daily-driver.md#javascript-dialogs)): A page calls confirm() and waits for OK or Cancel.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `confirm Go on?`.
- **Page prompt** `page.dialog.prompt` ([doc](daily-driver.md#javascript-dialogs)): A page calls prompt() and waits for typed text.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `prompt Name?`.
- **Leave site?** `page.dialog.beforeunload` ([doc](daily-driver.md#javascript-dialogs)): A page with unsaved changes asks before it is left.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `beforeunload`.
- **Reload site?** `page.dialog.beforeunload.reload` ([doc](daily-driver.md#javascript-dialogs)): A page with unsaved changes asks before it is reloaded.
  Not brought up yet: mock openDialog never sets Reload (core/mockengine/dialogs.go:38)
- **HTTP sign-in** `page.dialog.signin` ([doc](daily-driver.md#sign-in-to-a-site)): A site asks for a username and password (HTTP auth).
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `signin Staff only`.
- **HTTP sign-in over plain http** `page.dialog.signin.insecure` ([doc](daily-driver.md#sign-in-to-a-site)): A site asks for a password over a connection that isn't secure.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `signin http:Staff only`.
- **Proxy sign-in** `page.dialog.signin.proxy` ([doc](daily-driver.md#sign-in-to-a-site)): A proxy asks for a username and password.
  Not brought up yet: mock never sets Dialog.Reload for signin
- **Create a passkey (security key)** `passkey.key.create` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): A page asks to make a passkey and the person must plug in and touch a key.
  fire `passkey create`.
- **Sign in with a passkey** `passkey.key.get` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): A page asks to sign in with a passkey on a security key.
  fire `passkey get`.
- **Enter security key PIN** `passkey.pin.enter` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key needs its PIN, or the last one was wrong.
  fire `passkey create`; fire `passkeyStep pin {"reason":"enter","error":"","attempts":8,"minLength":4}`.
- **Set a PIN** `passkey.pin.set` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): A key with no PIN must get one before the site can use it.
  fire `passkey create`; fire `passkeyStep pin {"reason":"set","error":"","minLength":4}`.
- **Change PIN** `passkey.pin.change` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key demands a new PIN before it can be used.
  fire `passkey create`; fire `passkeyStep pin {"reason":"change","error":"","minLength":4}`.
- **Touch your security key** `passkey.touch` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key wants a second touch, or a fingerprint retry, to finish.
  fire `passkey create`; fire `passkeyStep touch`.
- **Choose an account** `passkey.account` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key holds several accounts for the site and one must be picked.
  fire `passkey get`; fire `passkeyStep …`.
- **Use your phone (QR)** `passkey.phone` ([doc](passkeys.md#the-qr-code)): The person chose a phone, and the card shows a QR code to scan.
  on a desktop; fire `passkey create`; click the button **Use a phone**.
- **Use your phone, Bluetooth off** `passkey.phone.bluetooth-off` ([doc](passkeys.md#phone-as-key-on-the-mac)): The phone step shows while Bluetooth is off, offering to turn it on.
  fire `passkey create`; fire `passkeyStep …`.
- **Use your phone, Bluetooth refused** `passkey.phone.bluetooth-denied` ([doc](passkeys.md#phone-as-key-on-the-mac)): The phone step shows while the OS refuses the app Bluetooth.
  fire `passkey create`; fire `passkeyStep …`.
- **Check your phone** `passkey.phoneBusy` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The phone has the request and the person follows it there.
  fire `passkey create`; fire `passkeyStep phoneBusy`.
- **Passkey: took too long** `passkey.error.timeout` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The site stopped waiting for the key or phone.
  fire `passkey create`; fire `passkeyStep error {"reason":"timeout"}`.
- **No passkey on this key** `passkey.error.not-registered` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key has no passkey for the site.
  fire `passkey get`; fire `passkeyStep error {"reason":"not-registered"}`.
- **Already saved (key)** `passkey.error.already-registered` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key already has a passkey for the site.
  fire `passkey create`; fire `passkeyStep error {"reason":"already-registered"}`.
- **Too many wrong PINs** `passkey.error.pin-soft-blocked` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key needs re-plugging after several wrong PINs.
  fire `passkey create`; fire `passkeyStep error {"reason":"pin-soft-blocked"}`.
- **Security key locked** `passkey.error.pin-hard-blocked` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key is locked for good after too many wrong PINs.
  fire `passkey create`; fire `passkeyStep error {"reason":"pin-hard-blocked"}`.
- **Security key unplugged** `passkey.error.key-removed` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key was pulled out mid-request.
  fire `passkey create`; fire `passkeyStep error {"reason":"key-removed"}`.
- **Use another key** `passkey.error.unsupported` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key can't do what the site asks.
  fire `passkey create`; fire `passkeyStep error {"reason":"no-uv"}`.
- **Security key full** `passkey.error.full` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The key has no room for another passkey.
  fire `passkey create`; fire `passkeyStep error {"reason":"full"}`.
- **Couldn't reach your phone** `passkey.error.phone-failed` ([doc](passkeys.md#phone-as-key-on-the-mac)): The phone couldn't be reached over Bluetooth.
  fire `passkey create`; fire `passkeyStep error {"reason":"phone-failed"}`.
- **Can't use a security key** `passkey.error.no-key-create` ([doc](passkeys.md#where-no-key-or-phone-can-be-reached)): On Linux, a page wants a passkey on a security key, and the Flatpak can't see one or reach a phone.
  start with `-platform=linux`; fire `securityKey none`; fire `passkey create nophone`.
- **No passkey for this site** `passkey.error.no-key-get` ([doc](passkeys.md#where-no-key-or-phone-can-be-reached)): On Linux, a sign-in for a site with no passkey here, and the Flatpak can't see a security key or reach a phone.
  start with `-platform=linux`; fire `securityKey none`; fire `passkey get nophone own`.
- **Passkey: something went wrong** `passkey.error.other` ([doc](passkeys.md#the-steps-as-the-person-sees-them)): The request failed for a reason the app has no words for.
  fire `passkey create`; fire `passkeyStep error {"reason":"mystery"}`.
- **Save a passkey in Project B** `passkey.own.save` ([doc](passkeys.md#the-card)): A page makes a passkey and Project B offers to keep it itself.
  fire `passkey create own`.
- **Sign in with a saved passkey** `passkey.own.list` ([doc](passkeys.md#the-card)): A page asks to sign in and Project B has passkeys for the site.
  fire `passkey create own`; click the button **Save**; wait 1000 ms; fire `passkey get own`.
- **Passkeys locked** `passkey.own.locked` ([doc](passkeys.md#the-card)): A sign-in finds the profile's passkeys locked by Profile Lock.
  Not brought up yet: needs a locked profile (passkeys.ErrLocked); no mock fire locks it
- **Already saved (Project B)** `passkey.own.error.excluded` ([doc](passkeys.md#the-card)): Project B already has a passkey for this account on the site.
  Not brought up yet: needs fire passkey 'create own exclude=<credentialId>' with an ID read from /mock/regions passkeyAnswers
- **Can't save a passkey here** `passkey.own.error.not-here` ([doc](passkeys.md#the-card)): The profile was copied from another device and its keys don't open here.
  Not brought up yet: needs a profile whose keys don't open here (passkeys.ErrNotHere)
- **Set a password / screen lock first** `passkey.own.error.no-screen-lock` ([doc](passkeys.md#the-card)): The OS has no password or screen lock to check the person with.
  fire `personCheck noScreenLock`; fire `passkey create own`; click the button **Save**.
- **Keyring locked** `passkey.own.error.keyring` ([doc](passkeys.md#the-card)): On Linux, the keyring gave no key when a passkey was saved.
  start with `-platform=linux -keyring-locked`; fire `passkey create own`; click the button **Save**.
- **Passkey (ours): something went wrong** `passkey.own.error.other` ([doc](passkeys.md#the-card)): Saving or using a Project B passkey failed for another reason.
  Not brought up yet: no mock fire makes Passkeys.Make or Sign fail with an unknown error
- **Save panel (Ask where to save)** `downloads.ask-where` ([doc](daily-driver.md#downloads)): Ask where to save is on and a download starts.
  Not brought up yet: system Save panel drawn by the engine/OS, not the shell (core/app/app.go:867)
- **File chooser** `file.chooser` ([doc](daily-driver.md#file-upload)): A page asks for a file to upload; the system panel opens.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `chooseFile /tmp`.
- **Print panel** `print.panel` ([doc](daily-driver.md#printing)): A page calls window.print(); the engine's print panel opens.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `print`.
- **Add extension** `extensions.install` ([doc](extensions.md#the-ui)): An extension install, from the store or a package, waits for the person's yes.
  Not brought up yet: needs the mock store (tools/fetch-extensions.sh), and /mock/extensions/fire choose plus Settings › Install package…
- **Remove extension** `extensions.remove` ([doc](extensions.md#the-ui)): An extension asks to remove itself, or a removal waits for an answer in the shell.
  Not brought up yet: an installed extension needed
- **Close group?** `dialog.closeGroup` ([doc](groups.md#tab-groups)): Closing a group of more than one tab (Close group… in its sheet's ⋮, its card's ×, a swipe, or Close group when held) asks first: Close N tabs?
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/article"}`; wait for the page to load; fire `contextMenu https://example.com/linked/one`; click the menuitem **In group**; wait for the group **/^Group /**; click the button **/^Group /**; click the button **Group options**; click the menuitem **Close group…**.
- **Quit Project B?** `dialog.leaving` ([doc](leave-site.md)): Closing a window, quitting, relaunching, closing a group or the other tabs, or taking a tab or a pin to another workspace, with a page that has unsaved work, or a quit with a download running, asks once for all of them.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `unsaved yes`; the shell sends `{"t": "window", "text": "close"}`.
- **Delete folder?** `dialog.deleteFolder` ([doc](shells.md#the-mobile-shell)): Delete in a held folder's sheet asks first while the folder holds anything: Delete <folder> and all it holds?
  Not brought up yet: needs a bookmark folder with something in it (see hold.folder), then click menuitem Delete
- **OS check: Save your passkey (Android)** `native.osCheck.passkey` ([doc](passkeys.md#the-device-check-coresystem)): Save on a passkey card asks the phone's screen lock or biometric to confirm it is the person: Save your passkey, with the site under it.
  Not brought up yet: Android BiometricPrompt (GoSystem.java); on the mock the check is played by fire personCheck and draws nothing
- **Curve command bar** `bar.command.curve` ([doc](arshell.md#what-it-is)): In Curve, someone presses ⌘T or ⌘L, or clicks the address, and the command bar opens for addresses, tabs and actions.
  on a desktop; fire `menu arshell.commandBar`.
- **New Space** `dialog.space.new.curve` ([doc](arshell.md#the-model)): In Curve, someone makes a new Space and names and colours it.
  on a desktop; fire `menu arshell.newSpace`.
- **Edit Space** `dialog.space.edit.curve` ([doc](arshell.md#the-model)): In Curve, someone picks Edit Space… from the Space menu to rename or recolour it.
  on a desktop; click the button **Space menu**; click the menuitem **/^Edit Space/**.
- **Rename folder** `dialog.folder.curve` ([doc](groups.md#what-the-shells-hear-and-say)): In Curve, someone picks Rename Folder… to name and colour a tab folder.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; hold the tab **/./**; click the menuitem **/^Add to New Folder/**; wait for the button **Folder**; hold the button **Folder**; click the menuitem **/^Rename Folder/**.
- **Reset this profile's settings?** `settings.profile.reset` ([doc](profiles.md#profiles)): Someone presses Reset to template… on a listed profile.
  Not brought up yet: needs -root and -id; then click button 'Reset to template…'
- **Set up sync** `settings.sync.setup` ([doc](sync.md#turning-it-on)): Someone presses Set up… in Settings' Sync.
  fire `menu app.settings`; click the button **/^Sync/**; click the button **/^Set up/**.
- **Sync with <host>?** `settings.sync.link` ([doc](sync.md#the-link)): Someone opens a project-b://sync link, from a page or another app.
  fire `link …`.
- **Choose a sync passphrase** `settings.sync.choose` ([doc](sync.md#turning-it-on)): The first device connects to an empty bucket.
  Not brought up yet: needs -sync-server (sync.cjs)
- **Enter your sync passphrase / backup code** `settings.sync.enter` ([doc](sync.md#turning-it-on)): A device connects to a bucket that's already in use.
  Not brought up yet: needs -sync-server and a bucket already in use
- **Change sync passphrase** `settings.sync.change` ([doc](sync.md#the-screens)): Someone presses Change… while sync is on.
  Not brought up yet: needs -sync-server
- **Turn off sync on this device?** `settings.sync.turnOff` ([doc](sync.md#the-screens)): Someone presses Turn off… while sync is on.
  Not brought up yet: needs -sync-server
- **Make a new backup code?** `settings.sync.backup.confirm` ([doc](sync.md#backup-code)): Someone asks for a new backup code while sync is on.
  Not brought up yet: needs -sync-server
- **Save your backup code** `settings.sync.backup.code` ([doc](sync.md#backup-code)): A bucket was just made, or a new backup code was asked for.
  Not brought up yet: needs -sync-server
- **Check your backup code** `settings.sync.backup.check` ([doc](sync.md#backup-code)): Someone checks the backup code they saved.
  Not brought up yet: needs -sync-server
- **Why is my keyring locked?** `settings.sync.keyringHelp` ([doc](sync.md#the-keys)): On Linux with a locked keyring, someone presses Learn more under a failed sync.
  Not brought up yet: needs -platform=linux -keyring-locked and sync on
- **Delete this password?** `settings.passwords.delete` ([doc](passwords.md#settings-privacy-passwords)): Someone picks Delete… on a saved login.
  fire `logins …`; the shell sends `{"t": "passwordsManage"}`; click the button **More for mail.example.org, asha@example.org**; click the menuitem **Delete…**.
- **Delete this passkey?** `settings.passkeys.delete` ([doc](passkeys.md#seeing-and-deleting-them)): Someone presses Delete… on a saved passkey.
  fire `passkey create own user=asha`; wait 300 ms; the shell sends `{"t": "answerPasskey", "id": 1, "action": "own", "text": ""}`; wait 300 ms; fire `menu app.settings`; click the button **/^Passwords/**; click the button **Passkeys**; click the button **/^Delete passkey for/**.
- **New workspace** `settings.workspaces.new` ([doc](workspaces.md)): Someone presses New workspace….
  the shell sends `{"t": "openWorkspaceSettings"}`; click the button **New workspace…**.
- **Edit workspace** `settings.workspaces.edit` ([doc](workspaces.md)): Someone picks Edit… on a workspace.
  the shell sends `{"t": "openWorkspaceSettings"}`; click the button **Actions for Main**; click the menuitem **Edit…**.
- **Delete <workspace>?** `settings.workspaces.delete` ([doc](workspaces.md)): Someone picks Delete… on a workspace, which needs at least two.
  the shell sends `{"t": "openWorkspaceSettings"}`; click the button **New workspace…**; click the textbox **Name**; type `Work`; click the button **Create**; click the button **Actions for Work**; click the menuitem **Delete…**.
- **Clear browsing data** `settings.privacy.clearData` ([doc](settings.md#privacy)): Someone presses Clear… under Clear browsing data.
  fire `menu app.settings`; click the button **/^Privacy and sites/**; click the button **Clear…**.
- **Clear data for <site>?** `settings.sites.clearSite` ([doc](settings.md#privacy)): Someone picks Clear data… on a site's row.
  fire `siteData shop.test 1 120000`; the shell sends `{"t": "openSiteSettings"}`; click the button **Actions for shop.test**; click the menuitem **Clear data…**.
- **Clear all site data?** `settings.sites.clearAll` ([doc](settings.md#privacy)): Someone presses Clear all site data… under the list of sites.
  fire `siteData shop.test 1 120000`; the shell sends `{"t": "openSiteSettings"}`; click the button **Clear all site data…**.
- **Remove all for <site>?** `settings.site.removeAll` ([doc](settings.md#privacy)): Someone presses Remove all for this site… on a site's page.
  the shell sends `{"t": "navigate", "text": "https://meet.test/room"}`; wait for the page to load; the shell sends `{"t": "setSiteSetting", "origin": "https://meet.test", "kind": "camera", "value": "allow"}`; the shell sends `{"t": "openSiteSettings"}`; click the button **Remove all for this site…**.
- **Export sparks** `settings.sparks.export` ([doc](site-features.md#sparks)): Someone picks Export… from Sparks' ⋯ menu.
  fire `menu app.settings`; click the button **/^(Sparks|Extensions)/**; click the button **More for sparks**; click the menuitem **Export…**.
- **Importing sparks / You already have this spark** `settings.sparks.import` ([doc](site-features.md#sparks)): Someone imports sparks from a .js or .zip file, possibly with clashes.
  Not brought up yet: needs files set on the hidden <input type=file> 'Sparks to import'
- **Remove <extension>?** `settings.extensions.remove` ([doc](extensions.md#the-ui)): Someone picks Remove on an installed extension.
  Not brought up yet: needs an extension installed (extensions.cjs, .tools/extensions store)
- **Discard changed shortcuts?** `settings.keyboard.discard` ([doc](menus-shortcuts.md#the-settings-page)): Someone picks another Keys template after changing a shortcut.
  on a desktop; fire `menu app.settings`; click the button **/^Keyboard/**; click the button **/^New Tab/**; click the button **Add key**; press Meta+Shift+KeyK; wait 300 ms; click the radio **Chrome**.
- **Move “…” to** `bookmarks.move` ([doc](bookmark-folders.md#what-the-person-sees)): Someone picks Move to… on an entry.
  on a desktop; fire `menu bookmarks.show`; click the button **New folder**; click the textbox **New folder name**; type `Reading`; click the button **Make**; click the button **Actions for Reading**; click the menuitem **Move to…**.
- **Delete “<folder>”?** `bookmarks.deleteFolder` ([doc](bookmark-folders.md#what-the-person-sees)): Someone deletes a folder that has something in it.
  on a desktop; fire `menu bookmarks.show`; click the button **New folder**; click the textbox **New folder name**; type `Reading`; click the button **Make**; click the button **/^Reading \d+$/**; click the button **New folder**; click the textbox **New folder name**; type `Later`; click the button **Make**; click the button **Bookmarks**; click the button **Actions for Reading**; click the menuitem **Delete**.
- **Delete <file>?** `downloads.phone.delete` ([doc](daily-driver.md#downloads)): On a phone, someone picks Delete on a finished download.
  on a phone; fire `download https://example.com/files/report.pdf`; wait 1500 ms; fire `menu downloads.show`; click the button **Actions for report.pdf**; click the button **Delete**.
- **Android's package installer** `update.installer.android` ([doc](android.md#updates-on-a-phone)): On a phone, someone taps Install for a ready update: the first time, Android asks to let Project B install apps, then shows its own install dialog.
  Not brought up yet: Android's own screens (BrowserWindow.installPackage, ACTION_VIEW); only drive_android can reach them
- **Screen time: limit reached** `spark.screenTime.cover` ([doc](site-features.md#the-built-in-sparks)): A site's time for the day is used up: the page is covered by Daily limit reached (or Limit reached again, or It's late at night), with More time….
  Not brought up yet: core/sparks/builtin/screen-time-limit.user.js runs in a web page; the mock engine's pages run no sparks
- **Screen time: more time** `spark.screenTime.more` ([doc](site-features.md#the-built-in-sparks)): Someone presses More time…: a sum to solve, then How much more?.
  Not brought up yet: core/sparks/builtin/screen-time-limit.user.js runs in a web page; the mock engine's pages run no sparks
- **Scan the backup code (Android)** `native.scanner.backupCode` ([doc](sync.md#backup-code)): On a phone, someone presses Scan QR code at the end of the backup code's field: the phone's scanner opens over the app with Scan your backup code's QR, asking for the camera the first time.
  Not brought up yet: Android's ZXing scanner screen (GoSystem.scanCode); on the mock, fire scanner plays it and draws nothing

## Notices

- **Can't find host** `notice.failed.not-found` ([doc](daily-driver.md#error-pages-and-certificate-warnings)): The site's name doesn't resolve.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `fail not-found ERR_NAME_NOT_RESOLVED`.
- **No internet connection** `notice.failed.offline` ([doc](daily-driver.md#error-pages-and-certificate-warnings)): A load fails because there is no network.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `fail offline ERR_INTERNET_DISCONNECTED`.
- **Took too long** `notice.failed.timeout` ([doc](daily-driver.md#error-pages-and-certificate-warnings)): The site took too long to answer.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `fail timeout ERR_TIMED_OUT`.
- **Proxy not answering** `notice.failed.proxy` ([doc](daily-driver.md#error-pages-and-certificate-warnings)): The proxy failed.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `fail proxy ERR_PROXY_CONNECTION_FAILED`.
- **Can't connect securely** `notice.failed.tls` ([doc](daily-driver.md#error-pages-and-certificate-warnings)): The TLS handshake failed.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `fail tls ERR_SSL_PROTOCOL_ERROR`.
- **Can't reach host** `notice.failed.other` ([doc](daily-driver.md#error-pages-and-certificate-warnings)): A load fails for any other reason (refused, unreachable, too many redirects, bad response, blocked port, missing file).
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `fail refused ERR_CONNECTION_REFUSED`.
- **Page crashed** `notice.crashed` ([doc](daily-driver.md#error-pages-and-certificate-warnings)): The page's renderer crashed.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `crash`.
- **Site blocked by policy** `notice.blocked` ([doc](daily-driver.md#error-pages-and-certificate-warnings)): The person goes to a host that policy blocks.
  start with `-block=blocked.test`; the shell sends `{"t": "navigate", "text": "https://www.blocked.test/secret"}`; wait 500 ms.
- **Certificate expired** `notice.certificate.expired` ([doc](daily-driver.md#error-pages-and-certificate-warnings)): A site's certificate has expired.
  fire `certificate https://old.test/`.
- **Certificate untrusted / revoked / invalid** `notice.certificate.other` ([doc](cert-error-page.md#the-warning)): A site's certificate isn't from a trusted authority, was revoked, uses weak security or is otherwise invalid.
  fire `certificate untrusted https://self.test/`.
- **Certificate warning: View certificate** `notice.certificate.view` ([doc](cert-error-page.md#the-warning)): View certificate in a certificate warning's Details: the certificate that failed, over the notice on a desktop, in its own sheet on a phone.
  fire `certificate https://old.test/`; wait for the alert **/old\.test's certificate has expired/**; click the button **Details**; click the button **View certificate**.
- **Your clock is behind** `notice.certificate.clock` ([doc](cert-error-page.md#the-warning)): A certificate's dates fail because this device's clock is wrong: Set date and time and Try again, and no Open anyway.
  fire `certificate clock-behind https://late.test/`.
- **Certificate for the www. name** `notice.certificate.wrongHost` ([doc](cert-error-page.md#the-warning)): A site's certificate is for its www. name: Go to that name first, then Go back, then Details.
  fire `certificate wrong-host https://shop.test/`.
- **Dangerous site: phishing** `notice.unsafe.phishing` ([doc](blocking.md#3-safe-browsing)): Safe Browsing lists the site as phishing.
  the shell sends `{"t": "navigate", "text": "https://phishing.blocking.test/login"}`.
- **Dangerous site: malware** `notice.unsafe.malware` ([doc](blocking.md#3-safe-browsing)): Safe Browsing lists the site as malware.
  the shell sends `{"t": "navigate", "text": "https://malware.blocking.test/"}`.
- **Dangerous site: a name in its own letters** `notice.unsafe.siteName` ([doc](ux-guide.md#site-names)): A site on the dangerous sites' lists, its name in its own letters: the notice names it in them, as the address does.
  the shell sends `{"t": "navigate", "text": "https://xn--mnchen-3ya.blocking.test/login"}`.
- **Dangerous site: a lookalike name** `notice.unsafe.lookalike` ([doc](ux-guide.md#site-names)): A site on the dangerous sites' lists whose name could pass for another's: the notice names it in its xn-- form, as the address does.
  the shell sends `{"t": "navigate", "text": "https://xn--exmple-4nf.blocking.test/login"}`.
- **Site notification (system)** `notification.system` ([doc](daily-driver.md#permissions)): A site allowed to notify shows a notification; the OS draws it.
  the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `permission notifications`; click the button **Allow**; fire `notification n1`.
- **Link copied note** `note.copied` ([doc](shells.md#the-mobile-shell)): A short note over the foot of the page after Copy link, which goes after two seconds.
  on a phone; the shell sends `{"t": "navigate", "text": "https://example.com/docs"}`; wait for the page to load; hold the textbox **Address**; click the menuitem **Copy link**.
- **Link copied toast (native)** `native.toast.copied` ([doc](native-shell.md#building-the-native-mobile-shell)): Native Mobile shell on Android 12 and earlier: a system toast after Copy link (Android 13 and later show the system's own clipboard note).
  Not brought up yet: native only (MobileNativeShell.kt:1051, android.widget.Toast); the web runner can't see it, and drive_android.py would need a toast reader
- **Download notification: running (Android)** `native.notification.downloadRunning` ([doc](daily-driver.md#downloads)): A download runs after notifications were allowed: the file name, its size, its speed and time left beside the app's name, and Pause/Resume and Cancel, in the phone's notification shade.
  Not brought up yet: Android system notification (Downloads.java); the runner can't open the notification shade
- **Download notification: done or failed (Android)** `native.notification.downloadDone` ([doc](daily-driver.md#downloads)): A download ends: the file name with Downloaded · size, or Download failed, in the notification shade. From two, they show as one, whose tap opens the Downloads page.
  Not brought up yet: Android system notification (Downloads.java, Completed downloads channel); not reachable by the runner
- **Curve 'Copied' toast** `notice.toast.curve` ([doc](arshell.md)): In Curve, someone copies the page's address and a brief Copied message shows.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/"}`; wait for the page to load; fire `menu tab.copyAddress`.
- **Curve 'Favorites hold 12' toast** `notice.toast.favoritesFull.curve` ([doc](arshell.md#the-model)): In Curve, someone adds a thirteenth Favorite to a Space that has twelve, and a brief message says Favorites hold 12.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/1"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/2"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/3"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/4"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/5"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/6"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/7"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/8"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/9"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/10"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/11"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/12"}`; wait for the page to load; fire `menu arshell.favorite`; the shell sends `{"t": "navigate", "text": "https://example.com/13"}`; wait for the page to load; fire `menu arshell.favorite`.
- **Curve 'No room for another page' toast** `notice.toast.splitRoom.curve` ([doc](arshell.md#the-model)): In Curve, someone adds a tab to a split view whose active page is too small to share, and a brief message says No room for another page.
  on a desktop; the shell sends `{"t": "navigate", "text": "https://example.com/1"}`; wait for the page to load; the shell sends `{"t": "newTab", "text": "https://example.com/2"}`; wait for the page to load; the shell sends `{"t": "newTab", "text": "https://example.com/3"}`; wait for the page to load; the shell sends `{"t": "newTab", "text": "https://example.com/4"}`; wait for the page to load; the shell sends `{"t": "newTab", "text": "https://example.com/5"}`; wait for the page to load; fire `menu arshell.splitAdd`; fire `menu arshell.splitAdd`; fire `menu arshell.splitAdd`; fire `menu arshell.splitAdd`.
- **Update notification: downloading (system)** `update.notification.downloading` ([doc](update-notifications.md)): On a phone, a new release is downloading: the phone's notification shows Downloading Project B and the version, its progress, and Cancel.
  Not brought up yet: Android system notification (core/update/notes.go over oskit/notify); the runner can't open the notification shade; needs a release server
- **Update notification: ready (system)** `update.notification.ready` ([doc](update-notifications.md)): A downloaded release is ready: the system notification says Project B and the version are ready, with Relaunch (on a phone, Install and "Install it when you're ready.").
  Not brought up yet: OS-drawn notification (core/update/notes.go); needs a release server
- **Update notification: failed (system)** `update.notification.failed` ([doc](update-notifications.md)): On a phone, a release didn't download: the phone's notification says so, with Try again.
  Not brought up yet: Android system notification (core/update/notes.go); needs a failing release server
- **Page cleanup: hidden, with Undo** `spark.pageCleanup.hidden` ([doc](site-features.md#the-built-in-sparks)): Someone picks Hide parts of this page and taps a part: it disappears at once, and a message offers Undo.
  Not brought up yet: core/sparks/builtin/page-cleanup.user.js runs in a web page; the mock engine's pages run no sparks
