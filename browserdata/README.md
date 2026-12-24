# browserdata

Reads what other browsers on a Mac or a Linux desktop keep: which are there and their profiles, and from a
profile its bookmarks with their folders, its history and the
extensions its person installed. It only
reads, each database from a copy, as the browser may have it open. What to do with what
it finds is the caller's: Project B's welcome and Settings' Import bring it over
([docs/onboarding.md](../docs/onboarding.md)).

It is a Go module of its own, with no import of Project B's `core`, so it could move to a
repo of its own as it is. On a Mac it uses nothing but the standard library and macOS's own
`libsqlite3`, through cgo; Safari's property lists are read by a small reader of
its own. On Linux, which has no SQLite or keychain of its own to count on, it uses two
libraries: `mattn/go-sqlite3` for the databases and `zalando/go-keyring`'s Secret Service
client for a Chromium browser's key.

**On Linux** a browser's profiles are looked for in its own folder under the home
(`~/.config/google-chrome`, `~/.mozilla/firefox`), then its Flatpak's
(`~/.var/app/<id>/…`) and its snap's (`~/snap/<name>/…`): the table's `linux`. A Chromium
browser's passwords are "v11", under a secret the Secret Service keeps as "<name> Safe
Storage", or "v10", under the word "peanuts", when it found no Secret Service; one round of
PBKDF2 where the Mac has 1003. A key kept in KWallet isn't read. No Safari.

| Browser | Where | Files |
|---|---|---|
| Chrome | `~/Library/Application Support/Google/Chrome` | Chromium's: `Local State` names the profiles; each has `Bookmarks` (JSON), `History` (SQLite), `Preferences` and `Secure Preferences` (JSON), `Extensions/` |
| Edge | `…/Microsoft Edge` | Chromium's |
| Brave | `…/BraveSoftware/Brave-Browser` | Chromium's |
| Arc | `…/Arc/User Data` | Chromium's |
| Firefox | `…/Firefox` | `profiles.ini` names the profiles; each has `places.sqlite` |
| Safari | `~/Library/Safari`, behind Full Disk Access | one profile: `Bookmarks.plist` (a binary property list), `History.db` (SQLite) |

```go
for _, b := range browserdata.Find(home) {        // the browsers with a profile, forks among them
	for _, p := range b.Profiles {
		if p.Locked() {                           // Safari's, until the app has Full Disk Access
			continue
		}
		c, _ := p.Counts()                        // bookmarks, folders, pages, extensions
		tree, _ := p.Bookmarks()                  // top folders, such as the bookmarks bar, with all they hold
		pages, _ := p.History()                   // each web page visited: title, visits, last visit
		exts, _ := p.Extensions()                 // what its person installed, and why any can't come
	}
}
```

- Safari's folder is there to see but not to read until the app has Full Disk Access:
  `Locked` says so. Safari has one profile, with no name.
- **Forks** are a line each in the table of browsers (`kinds` in `browserdata.go`): an id,
  a name, the folder under Application Support, and whose files it keeps. Chrome Beta and
  Canary, Edge Beta and Dev, Chromium, Vivaldi, Opera, Opera GX, Yandex Browser and Ulaa keep
  Chromium's; Zen, LibreWolf, Waterfox and Floorp keep Firefox's. Opera can keep its one
  profile in its folder itself.
- **`Open(home, dir)`** reads a folder the person chose: a Chromium browser's folder of
  profiles or one profile, or a Firefox one's folder or one profile. A known browser's is
  that browser; another is `OtherChromium` or `OtherFirefox`, named after its folder;
  neither is `ErrNoBrowser`.
- **Passwords:** `p.Logins(Keys{Secret: KeychainSecret, PrimaryPassword: ""})`. A Chromium
  browser's come from Login Data (and Login Data For Account), "v10" AES-128-CBC, the key
  from the keychain's "<name> Safe Storage", which macOS asks the person about. For a
  browser known only by its folder, `KeychainItems` lists those items without asking,
  `p.SafeStorage(items)` says which is its by the folder's name, or which to ask the person
  about, and `Keys.Item` reads that one. A Firefox one's from logins.json, NSS-sealed with
  key4.db's key under the primary password (`HasPrimaryPassword`, `ErrPrimaryPassword`). `Counts.Passwords` counts them unlocked.
- **Files a person exported:** `ReadBookmarksHTML` (Netscape's bookmark file) and
  `ReadPasswordsCSV` (Chrome's, Firefox's or the Passwords app's columns).
- Extensions are a Chromium profile's, those its person installed: what the browser, an
  administrator or Chrome itself installed is left out. Each says why it can't be installed
  again by its id from the Chrome Web Store, if it can't: `SkipUnpacked`, `SkipNotInStore`
  (another store's, or a file's), `SkipManifestV2`. A name its manifest takes from its
  messages (`__MSG_name__`) is looked up in its default locale. `Counts` counts those that
  can come.
- **Arc's sidebar:** `p.Sidebar()` is an Arc profile's Favorites and its Spaces, each with its
  name, emoji, colour, pinned tabs in their folders, and open tabs. Arc keeps them in
  `StorableSidebar.json`, beside `User Data`, one file for all its profiles, in a format it
  never documented: this reads what other importers agree on, and has not met a real Arc's
  file. Easels, Notes, Arc's own pages, a tab with no web address and any kind it doesn't know are
  left out and counted (`Skipped`). A file that isn't built as it expects gives
  `ErrArcSidebar` and nothing of it.
- History is web pages alone (http and https), not hidden, visited at least once.
- Firefox's tags, separators and saved searches (`place:`) aren't bookmarks.
- SQLite needs macOS or Linux; elsewhere (Android, the browser demo) they return
  `ErrNotOnThisSystem`.

`cmd/browserdata` prints what it finds, for checking against a real browser:

```
go run ./cmd/browserdata                          # each browser, profile and counts
go run ./cmd/browserdata -dump chrome/Default     # one profile in full, as JSON
go run ./cmd/browserdata -home testdata/home      # the test home, below
```

Tests: `go test ./...`, against `testdata/home`, a home folder with a Chrome of two
profiles, a Firefox of one and a Safari in the browsers' own formats, which `testdata/make.sh` makes
(it needs `sqlite3` and `python3`). `testdata/arc` is a home with a made-up Arc,
which `testdata/arc.py` makes.
