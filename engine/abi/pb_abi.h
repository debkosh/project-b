// The boundary between the Go core and the C++ adapter: plain C, ids and values.
// Content's types never cross it, and each side only holds a table of the other's
// functions, so the library has no link-time reference to Go.
//
// Everything the adapter tells Go goes through one call, hook: a number and a flat
// list of values. The numbers are the adapter's own events below (PBEvent), which any
// engine can fire. A Chromium engine also carries content's hooks, from 100 up
// (pb_content_abi.h); Go's app is told only through events.
//
// Threading: every call in both directions happens on the main thread, except
// post_wakeup and the timeline's calls, which any thread may make.
//
// Strings are only valid for the length of the call. Whoever keeps one copies it.

#ifndef PROJECT_B_ENGINE_ABI_PB_ABI_H_
#define PROJECT_B_ENGINE_ABI_PB_ABI_H_

#include <stddef.h>
#include <stdint.h>

// One value in a hook's argument list or answer. Which field is used follows from the
// hook; the generated code on both sides agrees. A string answer from Go is malloc'd
// and the adapter frees it.
typedef struct PBValue {
  int64_t i;      // integers, booleans, enums, ids
  double d;       // floating point
  const char* s;  // UTF-8 text, not NUL-terminated
  size_t len;
} PBValue;

// The adapter's own events, which are not content hooks. Their values are listed
// beside each. Matches core/abi.
typedef enum PBEvent {
  PB_EVENT_SHELL_MESSAGE = 1,           // i: window, s: json
  PB_EVENT_TAB_OPENED = 2,              // i: opener, i: tab, s: url, s: its workspace,
                                        // "" for the profile's own storage; i: foreground,
                                        // i: in a new window of its own; i: tapped, a
                                        // real tap, click or key reached the opener's
                                        // page just before (Chromium's user activation)
  PB_EVENT_FAVICON_CHANGED = 3,         // i: tab, s: data url or ""
  PB_EVENT_WINDOW_CHANGED = 4,          // i: window; d: w, d: h, the content area; d: x,
                                        // d: y, d: w, d: h, the window buttons; d: corner
                                        // radius; i: full screen; d: x, d: y, d: w, d: h,
                                        // its frame on screen, y down from the top of the
                                        // main screen; i: minimised; i: zoomed
  PB_EVENT_PING = 5,                    // nothing; the driver measures the crossing
  PB_EVENT_SHELL_CRASHED = 6,           // i: window; its shell page's renderer died
  // 7 was the settings page's own; every page of ours in a tab now has PB_EVENT_PAGE_MESSAGE.
  PB_EVENT_MENU_CHOSEN = 8,             // s: the chosen item's action id
  PB_EVENT_OS_BINDINGS = 9,             // s: json, {title: {code, mods}}, the keys the
                                        // OS gives our menu items (macOS App Shortcuts)
  PB_EVENT_MODS_CHANGED = 10,           // i: the modifiers held now, PBMods
  PB_EVENT_PROCESS_CRASHED = 11,        // s: process type, s: how it ended, "exited
                                        // abnormally", "was killed", "crashed", "failed to
                                        // launch", "ran out of memory" or "was evicted for
                                        // memory";
                                        // i: exit code, i: pid, s: a renderer's page or ""
  PB_EVENT_DEVTOOLS_COMMAND = 12,       // s: method, s: params json; answers s: the
                                        // reply's body, {"result": ...} or {"error": ...}.
                                        // Only ProjectB.* methods; no answer leaves the
                                        // command to content
  PB_EVENT_WINDOW_CLOSED = 13,          // i: window; it closed, asked by Go or by its own
                                        // close button, and its pages went with it
  PB_EVENT_WINDOW_FOCUSED = 14,         // i: window; it became the key window
  PB_EVENT_WINDOW_CLOSE_ASKED = 26,     // i: window; the person pressed its own close
                                        // button. It stays until Go closes it
  PB_EVENT_QUIT_ASKED = 27,             // i: 1 at a logout, a restart or a shutdown, which
                                        // waits for the app to end or for refuse_quit; the OS
                                        // asked for a quit, as the Dock's Quit does. The app
                                        // goes on until Go quits
  PB_EVENT_MENU_LIST = 15,              // s: a menu list's name, as Go's menu names it;
                                        // answers s: json, Go's engine.Menu, its items
                                        // now. Asked each time a menu holding it opens
  PB_EVENT_PICKER_MESSAGE = 16,         // i: window, s: json, from its picker page
  PB_EVENT_DOWNLOAD_TARGET = 17,        // i: download, i: its tab or 0, s: url, s: the
                                        // file name content suggests, s: mime type, i: it
                                        // asked for the Save panel, s: the addresses it
                                        // was redirected through, one a line, before its
                                        // url, or ""; answers s: json,
                                        // {"path", "prompt"}, or no path to refuse it,
                                        // or {"hold": true}: it waits, nothing saved,
                                        // until target_download gives the answer
  PB_EVENT_DOWNLOAD_UPDATED = 18,       // i: download, s: path, s: url, s: mime type,
                                        // i: PBDownloadState, i: bytes received, i: total
                                        // bytes or -1, i: paused, s: why a failed one
                                        // failed: "connection", "server", "disk" or "",
                                        // s: the page it came from, or "", s: the
                                        // address of the server it came from, an IP,
                                        // or ""
  PB_EVENT_FILE_CHOOSER = 19,           // i: tab, i: 0 one file, 1 several, 2 a folder,
                                        // 3 a file to save; s: the accept types, comma
                                        // separated; answers s: json, {"allow", "folder"}
                                        // where the panel opens; none refuses
  PB_EVENT_FILES_CHOSEN = 20,           // i: tab, i: how many files, s: the folder they
                                        // came from
  PB_EVENT_DIALOG_OPENED = 21,          // i: dialog, i: tab, i: PBDialogKind, s: message,
                                        // s: a prompt's default text, s: the asking
                                        // frame's origin, i: a leave-page question asked
                                        // for a reload. The page waits for answer_dialog
  PB_EVENT_DIALOG_CLOSED = 22,          // i: dialog; content gave up on it, as when its
                                        // tab navigated or closed
  PB_EVENT_PASSKEY_STEP = 25,           // i: dialog, s: the step ("key", "pin", "touch",
                                        // "account", "phone", "phoneBusy", "error"),
                                        // s: json, what the step carries: what a passkey
                                        // request, a dialog of kind PB_DIALOG_PASSKEY,
                                        // asks of the person now (docs/passkeys.md)
  PB_EVENT_SITE_DATA = 24,              // s: workspace, s: json, [{"host", "cookies",
                                        // "bytes"}]: what list_site_data found, the
                                        // cookies by their domain and the bytes each host
                                        // keeps

  // A page's requests for what it may use, 40 to 49 (docs/daily-driver.md).
  PB_EVENT_PERMISSION_REQUEST = 40,     // i: request, i: its tab or 0, s: the origin
                                        // asking, s: its kinds, comma-separated, as the
                                        // Permissions API names them, i: a user gesture
                                        // led to it. No answer: Go answers with
                                        // answer_permission, now or later. One kind is
                                        // ours: "automatic-downloads", a download the
                                        // tab's page is about to start, which goes only
                                        // when granted; its gesture is a click, a tap or a
                                        // key on the page since its last download
  PB_EVENT_PERMISSION_STATUS = 41,      // i: tab or 0, s: origin, s: kind; answers i: a
                                        // PBPermissionStatus
  PB_EVENT_NOTIFICATION_SHOW = 42,      // s: notification, s: origin, s: the page showing
                                        // it or "" for a service worker, s: title, s:
                                        // body; answers i: 1 to let it, which fires the
                                        // page's show event; Go puts it on the system
  // 43 was a notification's click, which reaches Go from the system now (core/system).
  PB_EVENT_CONNECTION_CHANGED = 44,     // i: tab, i: PBConnection, s: why it is insecure:
                                        // "not-encrypted", "certificate" or
                                        // "mixed-content", "" when it isn't, s: an
                                        // https page's certificate chain as JSON, ""
                                        // for none (engine/browser/certificates.h)
  PB_EVENT_CERTIFICATE_ERROR = 45,      // i: tab or 0, s: the address asked for, s: why:
                                        // "expired", "not-yet-valid", "clock-behind",
                                        // "clock-ahead", "untrusted", "wrong-host",
                                        // "revoked", "weak", "interception" or
                                        // "invalid", i: it is a tab's own page, i: it
                                        // may be passed, s: for "wrong-host", the www.
                                        // name the certificate is for or "", s: the
                                        // chain as JSON, for a tab's own page; answers
                                        // i: 1 to let it through
  PB_EVENT_PRINT_REQUESTED = 46,        // i: tab; a frame of its page asked to print, as
                                        // window.print() does; answers i: 1 to print it,
                                        // through the system's panel as print does
  PB_EVENT_SPARKS_FOR = 47,             // i: tab, s: url, i: the tab's own frame;
                                        // answers s: json, [{"id", "source", "runAt":
                                        // "document-start" or "document-end"}], or "" for
                                        // none: the scripts a frame runs in the page it is
                                        // about to show, each in a world of its own
  PB_EVENT_AD_BLOCKED = 48,             // i: tab; the ad blocker kept one request of its
                                        // page from its host
  PB_EVENT_NOTIFICATION_CLOSED = 49,    // s: notification; the page, or its service worker,
                                        // closed one it showed
  PB_EVENT_PAGE_SCRIPT_MESSAGE = 50,    // i: PBPageWorld, i: tab, s: frame, s: document,
                                        // s: the frame's committed origin or "null", i:
                                        // bits: 1 the tab's own frame, 2 a frame of another
                                        // origin above it, 4 sandboxed or with no origin of
                                        // its own, 8 https with a certificate that checks,
                                        // i: x, i: y, the frame's top left corner in the
                                        // tab's page, s: kind, s: json. A message from a
                                        // frame's page script of that world
                                        // (docs/password-autofill.md): everything before
                                        // kind is the engine's own word, never the page's

  // What a tab's page does, 60 to 79, as any engine can say it: Go's core/abi turns each
  // into the engine.Listener call of its name. A tab here is never a page of ours.
  PB_EVENT_NAVIGATION_STARTING = 60,    // i: tab, i: navigation, s: url; answers i: a
                                        // PBNavigation. Asked as a top-level navigation
                                        // starts and on each redirect. navigation is the
                                        // engine's number for it, greater for each newer
                                        // one, the same until it finishes or fails
  PB_EVENT_NAVIGATION_FINISHED = 61,    // i: tab, i: navigation, s: url; the page there is
                                        // now the tab's
  PB_EVENT_NAVIGATION_FAILED = 62,      // i: tab, i: navigation, s: url, s: why, in
                                        // engine.Failure's words; s: the engine's own
                                        // name for it, to show; s: engine.LoadDetail as
                                        // JSON, for the failed load's report. Not for
                                        // one a newer navigation replaced. With why and
                                        // the name "", nothing showed instead (a
                                        // download, a stop, a 204), and url is the page
                                        // the tab still shows
  PB_EVENT_HISTORY_CHANGED = 63,        // i: tab, i: can go back, i: can go forward
  PB_EVENT_TITLE_CHANGED = 64,          // i: tab, s: the page's own title, "" for none
  PB_EVENT_LOADING_CHANGED = 65,        // i: tab, i: loading
  PB_EVENT_LOAD_PROGRESS_CHANGED = 66,  // i: tab, d: 0 to 1
  PB_EVENT_CONTEXT_MENU = 67,           // i: tab, d: x, d: y, in the page; s: link, s: its
                                        // words, s: src, s: its medium, "image", "video",
                                        // "audio", "canvas", "file", "plugin" or "";
                                        // s: selection, i: in a field; s: the address of
                                        // the frame it was in, i: that frame's id, 0 for
                                        // the page's own, i: in a frame inside the page;
                                        // s: the misspelt word it was on, "" for none,
                                        // s: the system's suggestions, one on a line.
                                        // Answers i: 1 when
                                        // the app shows a menu of its own, 0 to leave the
                                        // press to the engine
  PB_EVENT_SCROLL_DIRECTION_CHANGED = 68,  // i: tab, i: 1 down, 0 up
  PB_EVENT_TAB_FOCUSED = 69,            // i: tab; the keyboard went into its page
  PB_EVENT_PAGE_CRASHED = 70,           // i: tab; its page's process died
  PB_EVENT_CLOSE_REQUESTED = 71,        // i: tab; something asked to close it
  PB_EVENT_ACTIVATE_REQUESTED = 72,     // i: tab; something asked to show it
  PB_EVENT_KEY = 73,                    // i: Windows virtual-key code, i: PBMods,
                                        // i: PBKeyPhase, i: PBSurface; answers i: 1 when
                                        // the app used the key. Key presses only
  PB_EVENT_FIND_REPLY = 74,             // i: tab, i: request, i: matches so far, i: the
                                        // active one, from 1; i: final
  PB_EVENT_PAGE_FULL_SCREEN = 75,       // i: tab, i: 1 its page asked to fill the screen,
                                        // 0 to stop
  PB_EVENT_IS_PAGE_FULL_SCREEN = 76,    // i: tab; answers i: 1 when its page has the
                                        // screen now
  PB_EVENT_THUMBNAIL = 77,              // i: tab, i: revision, greater for each newer
                                        // one; capture_thumbnail kept a new picture of
                                        // its page, at chrome://thumb/<tab> for our pages
  // 78 and 79 were the default browser's and notifications' answers, which the Go core
  // has from the OS itself now (core/system, docs/layers.md).
  PB_EVENT_FOLDER_CHOSEN = 80,          // i: window, s: the folder, or "" for none; how
                                        // choose_folder ended
  PB_EVENT_APP_LINK = 81,               // i: tab, s: url; a press in a tab's own page
                                        // started a navigation to a link no page loads:
                                        // one of the app's own, project-b:, or another
                                        // app's, a scheme nothing here loads (tel:,
                                        // intent:), and it goes no further. One with no
                                        // user gesture or in a frame goes nowhere,
                                        // unheard, and so does a redirect to the app's
                                        // own; a redirect to another app's is told when
                                        // a press started the navigation
  PB_EVENT_IMAGE_SAVED = 82,            // s: path, i: 1 when save_image wrote the image
                                        // there, 0 when it couldn't
  PB_EVENT_DOWNLOAD_ACTION = 83,        // i: download, Go's id as show_download had it,
                                        // i: PBDownloadCommand; Android only, its
                                        // notification's Pause, Resume or Cancel
  PB_EVENT_DOWNLOAD_PUBLISHED = 84,     // s: a finished file's path, s: its copy in the
                                        // phone's shared Downloads, a content:// address,
                                        // or "" when the copy failed; Android only. The
                                        // address is the download's path from then on
  PB_EVENT_SECURE_DNS_CHECKED = 85,     // s: the template check_secure_dns had, i: 1 when
                                        // its server looked a name up, 0 when it didn't
  PB_EVENT_FETCHED = 86,                // i: fetch, as fetch had it, i: PBFetchResult,
                                        // i: the HTTP status or 0, i: the PBAddressSpace
                                        // of the server that answered, s: the address
                                        // that answered, after any redirects, s: mime
                                        // type, s: the file name the server gave it, or
                                        // "". How a fetch ended, its file whole at its
                                        // path when it is PB_FETCH_OK and gone otherwise
  PB_EVENT_HISTORY_LISTED = 87,         // i: tab, i: the index of the entry it shows,
                                        // s: json, [{"url", "title"}]: what list_history
                                        // found, the tab's session history, oldest first
  PB_EVENT_NET_LOG_FINISHED = 88,       // s: the net log finish_net_log closed, complete,
                                        // or "" when none was running
  PB_EVENT_HTTPS_FAILED = 89,           // i: tab, i: navigation, s: the http address it
                                        // was asked for, s: why: "certificate",
                                        // "timeout", "redirect-loop" or "error"; a
                                        // navigation answered PB_NAVIGATION_UPGRADE failed
                                        // over https. Answers i: 1 to load it over http,
                                        // 0 to stop it, blocked
  PB_EVENT_HOST_RESOLVED = 90,          // i: the lookup, as resolve_host had it, s: its
                                        // addresses, one a line, or "", s: its error,
                                        // "ERR_NAME_NOT_RESOLVED", or "" when it found some
  PB_EVENT_DESKTOP_SITE = 91,           // i: tab, i: 1 when the page its navigation
                                        // committed was loaded as its desktop site.
                                        // Android only
  PB_EVENT_MANIFEST = 92,               // i: tab, s: the address of the page it is of,
                                        // s: id, s: name, s: short name, s: start page,
                                        // i: 1 when the site named that one, s: scope,
                                        // s: display, s: its theme colour, "#rrggbb" or
                                        // "" for none, s: its icons, one a line: the
                                        // shorter side of its largest size, 0 for none or
                                        // any, 1 when it is for showing as it is, else 0,
                                        // and its address, a space between. Told as the
                                        // tab's page names a manifest, and with the rest
                                        // empty once it shows a page that has none
  PB_EVENT_BADGE = 93,                  // s: workspace, s: the address of the page that set
                                        // its app's badge, or a service worker's scope, i: 1
                                        // for a worker, i: the count, -1 for a badge with no
                                        // number, 0 for none
  PB_EVENT_SILENT_PUSHES = 94,          // s: the origin of a site sent three pushes in a row
                                        // that showed the person nothing
  PB_EVENT_TAB_SOUND = 95,              // i: tab, i: 1 while its page makes sound, muted or
                                        // not, i: 1 while the tab is muted, i: 1 while a
                                        // video of its page floats; told when any changes
  PB_EVENT_FRAME_STARTING = 96,         // i: tab, s: the address of the tab's page, s: url;
                                        // answers s: "" and it goes on, or the page,
                                        // whole, as HTML, to show in its place.
                                        // Asked as an http or https navigation of a frame
                                        // inside a tab's page starts and on each redirect
  PB_EVENT_UNSAVED_ANSWERED = 97,       // i: tab, i: 1 when its page would lose something
                                        // (ask_unsaved)
  PB_EVENT_MEMORY_READ = 98,            // s: json, what read_memory read: {"computer": the
                                        // computer's memory in bytes, "processes": [{"kind",
                                        // "bytes", "tabs", "pages", "sites"}]}, as
                                        // engine.Memory has them, none when it failed
  PB_EVENT_DOCUMENT_MESSAGE = 99,       // i: tab, i: 1 for bytes and 0 for JSON, s: the message,
                                        // i: how many clicks, taps and keys its page has had;
                                        // from the page of a document's tab, which isn't to
                                        // be trusted. None comes from one that isn't sealed
                                        // (docs/documents.md)
  PB_EVENT_PAGE_MESSAGE = 23,           // i: tab, s: the page's name ("settings",
                                        // "history", "bookmarks", "downloads", "tasks",
                                        // "report", "welcome"), s: json, from the page of ours
                                        // the tab shows
} PBEvent;

// What becomes of a navigation, PB_EVENT_NAVIGATION_STARTING's answer. Matches
// engine.Navigation. Any other answer blocks it.
typedef enum PBNavigation {
  PB_NAVIGATION_BLOCK = 0,      // it stops, and the tab shows that it was blocked
  PB_NAVIGATION_PROCEED = 1,    // it goes on
  PB_NAVIGATION_ELSEWHERE = 2,  // it stops with nothing shown, the tab staying as it was:
                                // the app took the address to another tab
  PB_NAVIGATION_UPGRADE = 3,    // an http one goes on over https first, and asks
                                // PB_EVENT_HTTPS_FAILED if that fails; over http as asked
                                // where Chromium's HTTPS-Upgrades exempts the address
} PBNavigation;

// When the engine asks about a key. Matches engine.KeyPhase.
typedef enum PBKeyPhase {
  PB_KEY_BEFORE_PAGE = 1,  // it is about to go to a page; a yes keeps it from the page
  PB_KEY_UNHANDLED = 2,    // the page had it and didn't use it
} PBKeyPhase;

// Which of our pages had the keyboard. Matches engine.Surface.
typedef enum PBSurface {
  PB_SURFACE_PAGE = 1,
  PB_SURFACE_SHELL = 2,
} PBSurface;

// What a page's dialog asks.
typedef enum PBDialogKind {
  PB_DIALOG_ALERT = 0,
  PB_DIALOG_CONFIRM = 1,
  PB_DIALOG_PROMPT = 2,
  PB_DIALOG_BEFOREUNLOAD = 3,
  PB_DIALOG_SIGN_IN = 4,  // A site's or a proxy's request for a username and password,
                          // answered with answer_sign_in; its origin is the one asking
  PB_DIALOG_PASSKEY = 5,  // A page's passkey request (docs/passkeys.md): its message is the
                          // site's RP ID. Its steps come as PB_EVENT_PASSKEY_STEP, and
                          // it is answered with answer_passkey, any number of times
} PBDialogKind;

// Where a download is.
typedef enum PBDownloadState {
  PB_DOWNLOAD_PROGRESS = 0,
  PB_DOWNLOAD_DONE = 1,
  PB_DOWNLOAD_CANCELLED = 2,
  PB_DOWNLOAD_FAILED = 3,
  // Its network went, and it goes on by itself once there is one again: any network, or
  // Wi-Fi alone for one begun on Wi-Fi, so it never spends mobile data unasked; a resume
  // asked for goes on over whatever there is. Android only.
  PB_DOWNLOAD_WAITING = 4,
  PB_DOWNLOAD_WAITING_WIFI = 5,
} PBDownloadState;

// What can be done to a running download.
typedef enum PBDownloadCommand {
  PB_DOWNLOAD_CANCEL = 1,
  PB_DOWNLOAD_PAUSE = 2,
  PB_DOWNLOAD_RESUME = 3,
  PB_DOWNLOAD_REMOVE = 4,
  PB_DOWNLOAD_OPEN = 5,  // a tap on a finished download's notification: Open, as Go's list's
  PB_DOWNLOAD_LIST = 6,  // a tap on those notifications as one, of no download: the Downloads page
} PBDownloadCommand;

// Where on the network an address is, as Chromium's local network access sorts them: this
// computer, the network it is on, or the internet. Matches engine.AddressSpace.
typedef enum PBAddressSpace {
  PB_SPACE_ANY = 0,  // for fetch's from only: the person's own request, refused nothing
  PB_SPACE_LOOPBACK = 1,
  PB_SPACE_LOCAL = 2,
  PB_SPACE_PUBLIC = 3,
} PBAddressSpace;

// How a fetch ended. Matches engine.FetchResult.
typedef enum PBFetchResult {
  PB_FETCH_OK = 0,
  PB_FETCH_REFUSED = 1,     // not http or https, or its server is on a more private
                            // address than the request was made from
  PB_FETCH_CONNECTION = 2,  // its connection failed or dropped
  PB_FETCH_SERVER = 3,      // the server answered with an error
} PBFetchResult;

// A permission's state. Matches engine.PermissionStatus.
typedef enum PBPermissionStatus {
  PB_PERMISSION_ASK = 0,  // undecided; as an answer, neither granted nor denied
  PB_PERMISSION_GRANTED = 1,
  PB_PERMISSION_DENIED = 2,
} PBPermissionStatus;

// How the page a tab shows reached it. Matches engine.ConnectionState.
typedef enum PBConnection {
  PB_CONNECTION_NONE = 0,  // not a site: one of our pages, the blank page, a file
  PB_CONNECTION_SECURE = 1,
  PB_CONNECTION_INSECURE = 2,
} PBConnection;

// The page scripts Go gives the engine, each run in a world of its own: the engine knows
// them only by this number. Matches engine.PageForms and engine.PageTranslate.
typedef enum PBPageWorld {
  PB_PAGE_FORMS = 0,      // the form script (docs/password-autofill.md)
  PB_PAGE_TRANSLATE = 1,  // the translate script (docs/translate.md)
} PBPageWorld;

// Modifier bits, as Go's engine.Mods has them.
typedef enum PBMods {
  PB_MOD_CTRL = 1,
  PB_MOD_ALT = 2,  // Option on a Mac
  PB_MOD_SHIFT = 4,
  PB_MOD_CMD = 8,
} PBMods;

// What an erase takes, as Go's engine.EraseKind has it.
typedef enum PBEraseKind {
  PB_ERASE_SITE_DATA = 1,  // cookies, every kind of site storage, service workers
  PB_ERASE_CACHE = 2,      // the HTTP cache, and prefetched and prerendered pages
} PBEraseKind;

// What an erase takes of a workspace's storage, as Go's engine.Erasure has it.
typedef struct PBErasure {
  int64_t since;      // stored since this Unix time in seconds; 0 for from the start
  int32_t kinds;      // PBEraseKind bits
  const char* sites;  // only these sites' storage, registrable domains, comma-separated;
                      // "" for every site's
  const char* keep;   // or every site's but these, as sites; "" for none kept
} PBErasure;

typedef enum PBEditCommand {
  PB_EDIT_UNDO = 1,
  PB_EDIT_REDO = 2,
  PB_EDIT_CUT = 3,
  PB_EDIT_COPY = 4,
  PB_EDIT_PASTE = 5,
  PB_EDIT_PASTE_AND_MATCH_STYLE = 6,
  PB_EDIT_DELETE = 7,
  PB_EDIT_SELECT_ALL = 8,
} PBEditCommand;

typedef enum PBAppCommand {
  PB_APP_ABOUT = 1,
  PB_APP_HIDE = 2,
  PB_APP_HIDE_OTHERS = 3,
  PB_APP_SHOW_ALL = 4,
  PB_APP_BRING_ALL_TO_FRONT = 5,
  PB_APP_QUIT = 6,  // ends the app, every window at once
} PBAppCommand;

// What a press inside a region does. Matches engine.Area in core/engine/engine.go.
typedef enum PBArea {
  PB_AREA_PAGE = 0,   // it goes to the visible tab's page under it
  PB_AREA_SHELL = 1,  // it goes to the shell
  PB_AREA_DRAG = 2,   // it moves the window
} PBArea;

typedef struct PBRegion {
  double x, y, w, h;
  int32_t area;  // PBArea
} PBRegion;

// A tab whose page a window shows, and where.
typedef struct PBVisibleTab {
  int64_t tab;
  double x, y, w, h;
} PBVisibleTab;

// Everything about how a window behaves, from Go's window manager, with its regions and
// its visible tabs passed beside it. Rectangles are in shell coordinates, y measured
// down from the top.
typedef struct PBWindowLayout {
  // The window size the shell measured; the pages are placed only while it still fits.
  double view_w, view_h;
  // The frame: the colour the window paints under the page and the shell, 0xRRGGBB,
  // the one in its place while the window is dark, the same unless no colour is picked,
  // and the width of the band it draws around its edge, in points.
  int32_t frame_rgb;
  int32_t frame_rgb_dark;
  double frame_width;
  // Our own pages' background, light and dark, 0xRRGGBB: where the window shows one of our
  // pages, it paints this until the page draws.
  int32_t page_rgb;
  int32_t page_rgb_dark;
  // How the window's own parts (buttons, title bar) are drawn: 0 as the system is,
  // 1 light, 2 dark.
  int32_t theme;
  // Whether Android's navigation bar is the frame's colour too, as its status bar is.
  int32_t frame_bars;
  // Android's navigation bar while frame_bars is 0, 0xRRGGBB; -1 for its own colour.
  int32_t foot_rgb;
} PBWindowLayout;

// Matches engine.WindowRequest. The first four do what pressing that window button does.
typedef enum PBWindowRequest {
  PB_WINDOW_CLOSE = 1,
  PB_WINDOW_MINIMISE = 2,
  PB_WINDOW_ZOOM = 3,
  PB_WINDOW_FULL_SCREEN = 4,
  PB_WINDOW_FRONT = 5,  // brings the window to the front and makes the app active
} PBWindowRequest;

// How a window sits on screen. Matches engine.WindowMode.
typedef enum PBWindowMode {
  PB_WINDOW_NORMAL = 0,
  PB_WINDOW_MINIMISED = 1,
  PB_WINDOW_ZOOMED = 2,
  PB_WINDOW_IN_FULL_SCREEN = 3,
} PBWindowMode;

// What an entry on the timeline is. Matches timelineKinds in core/cmd/lib/main.go.
typedef enum PBTimelineKind {
  PB_TIMELINE_MARK = 0,   // a moment
  PB_TIMELINE_BEGIN = 1,  // a span's two ends
  PB_TIMELINE_END = 2,
  PB_TIMELINE_INFO = 3,   // a line of log
  PB_TIMELINE_WARN = 4,
  PB_TIMELINE_ERROR = 5,
} PBTimelineKind;

// A blocker's functions (docs/blocking.md), the one table in this interface whose
// functions the engine calls on any thread: never on the main thread's behalf, never
// blocking, never reaching Go. Strings returned are freed with free_string.
// Chromium's compiler check, that a C++ class's pointer fields are its raw_ptr, leaves this
// C table's one alone: the field is the blocker's own, passed back to it, never followed.
#if defined(__clang__)
#define PB_RAW_POINTER __attribute__((annotate("raw_ptr_exclusion")))
#else
#define PB_RAW_POINTER
#endif

typedef struct PBBlockerHooks {
  PB_RAW_POINTER void* blocker;
  // A request of a page: its address, the address of the page's site (its top frame's, as
  // cookies see it), and its kind in adblock's words: script, image, stylesheet, xhr,
  // sub_frame, font, media, websocket, ping or other. PB_BLOCKER_ALLOW, _BLOCK, or
  // _REDIRECT with *redirect set to what loads instead.
  int32_t (*request)(void* blocker, const char* url, const char* source, const char* type,
                     char** redirect);
  // What a frame at url hides and runs, as JSON: {"hide": [selectors], "procedural":
  // [actions], "exceptions": [selectors], "scripts": [sources], "generichide": bool}; null
  // for nothing. Asked once per frame load, before its document starts.
  char* (*page)(void* blocker, const char* url);
  // The watcher's question, JSON {"classes": [...], "ids": [...]}, for the page at
  // page_url; the answer a JSON array of selectors to hide.
  char* (*hide)(void* blocker, const char* page_url, const char* query);
  void (*free_string)(char* s);
  // The watcher: a script the engine runs at document start in every frame where the
  // blocker is on, in a world of its own, with one function bound there,
  // __pbBlockerAsk(json, callback), which asks hide and calls back with its answer. The
  // engine hides what the answer names itself, in the frame's stylesheet of the user's,
  // before the callback, so the watcher only asks.
  const char* watcher_script;
} PBBlockerHooks;

enum {
  PB_BLOCKER_ALLOW = 0,
  PB_BLOCKER_BLOCK = 1,
  PB_BLOCKER_REDIRECT = 2,
};

// What Go can ask the adapter to do. Handed over once, at start. A window is named by
// Go's id for it, 1 for the first.
typedef struct PBEngineCalls {
  // Makes the profile's context, with Chromium's files in the profile folder dir, and the
  // extension runtime with it. Go calls it once, as the copy becomes that profile's, before
  // anything asks for a tab.
  void (*open_profile)(const char* dir);
  // Makes a hidden tab in a workspace, by Go's id for it: "" is the profile's own storage.
  // A window's layout shows it. An empty one loads nothing yet, so it starts no renderer
  // until it does; one about to load takes content's spare renderer, which is quicker.
  int64_t (*create_tab)(const char* workspace, int empty);
  // Makes a hidden tab of ours, for one of our own pages, in their context: in no
  // workspace, and of that kind for its life. load_url takes it to its page.
  int64_t (*create_internal_tab)(void);
  // Makes a hidden tab for a document (docs/documents.md), whose one page is the HTML given: with a
  // process and a storage of its own, in memory, no network and nowhere to go. load_url with
  // the file's address loads the page, once, and that address is the tab's from then on.
  int64_t (*create_document_tab)(const char* page, size_t length);
  // One message to that page, JSON or, when binary, bytes. The page's come as
  // PB_EVENT_DOCUMENT_MESSAGE, and the page speaks first: until then there is nobody to hear.
  void (*send_to_document)(int64_t tab, const char* data, size_t length, int binary);
  // The workspace a tab the engine makes on its own goes in, one a client of the debugging
  // port or an extension asks for: the first in the profile's list. Go says which at start,
  // before anything asks for such a tab, and again whenever the first changes.
  void (*set_first_workspace)(const char* workspace);
  // Erases what the erasure says of a workspace's storage. Deleting a workspace asks for
  // all of it once Go has closed its tabs; Settings' Clear browsing data asks with them
  // open, and their pages stay. For "", the profile's own storage, extensions' own data
  // stays.
  void (*erase_workspace)(const char* workspace, const PBErasure* erasure);
  // Counts what a workspace's storage holds by host, and says in PB_EVENT_SITE_DATA.
  void (*list_site_data)(const char* workspace);
  // What to erase as the app quits, in each of the count workspaces, "" being the
  // profile's own storage: a quit runs it and waits for it before the app ends, at most a
  // few seconds. An erasure of no kinds erases nothing. A desktop's: a phone's app has no
  // quit of its own.
  void (*set_quit_erasure)(const char* const* workspaces, size_t count,
                           const PBErasure* erasure);
  void (*close_tab)(int64_t tab);
  // A person closing a tab. A page with no beforeunload or unload handler has nothing to
  // say: it returns 0, and the caller closes the tab. Otherwise it returns 1, the
  // page's beforeunload runs, asking through PB_EVENT_DIALOG when it wants to, then its
  // unload, and PB_EVENT_CLOSE_REQUESTED comes once the tab may go; nothing comes when the
  // person stays.
  int (*ask_to_close_tab)(int64_t tab);
  // Whether closing a tab would lose something its page has: its beforeunload runs and
  // nothing shows, whatever it says, and the tab stays as it was. A page with no
  // beforeunload handler has nothing to lose: it returns 0. Otherwise it returns 1, and
  // PB_EVENT_UNSAVED_ANSWERED comes, in half a second for a page that hangs, which then
  // counts as having nothing. None comes for a tab that closes first, or one whose
  // ask_to_close_tab is still waiting for the person.
  int (*ask_unsaved)(int64_t tab);
  // What of a tab's page keeps it from sleeping (docs/sleeping-tabs.md): core/sleep's words,
  // a space between, "" for one that may, and "unknown" among them when that can't be told.
  // Never NULL; the caller frees it with free_string.
  char* (*keeps_awake)(int64_t tab);
  // Gives a hidden tab's page back, whatever keeps it awake, and returns 1, or 0 when content
  // leaves it be. The tab keeps its title, icon and history, and its page loads again once
  // the tab is next shown.
  int (*sleep_tab)(int64_t tab);
  // Reads the private memory of every process of ours; PB_EVENT_MEMORY_READ follows. These
  // three are null on Android, where nothing sleeps yet.
  void (*read_memory)(void);
  // The person stays: a logout, a restart or a shutdown that waits on PB_EVENT_QUIT_ASKED is
  // told no, and macOS says what stopped it. Nothing with none waiting.
  void (*refuse_quit)(void);
  void (*load_url)(int64_t tab, const char* url);
  // load_url for a link another app sent: on Android a page it loads may hand on to another
  // app as it loads, within 15 seconds, as Chrome lets a page an intent opened.
  void (*load_url_from_app)(int64_t tab, const char* url);
  void (*go_back)(int64_t tab);
  void (*go_forward)(int64_t tab);
  // Lists the tab's session history in PB_EVENT_HISTORY_LISTED, on a later task.
  void (*list_history)(int64_t tab);
  // Moves the tab to the entry at index of that list, in one step.
  void (*go_to_history)(int64_t tab, int32_t index);
  void (*reload)(int64_t tab);
  void (*reload_bypassing_cache)(int64_t tab);
  void (*stop)(int64_t tab);
  // Page zoom as a factor, 1 for actual size, kept for the page's host.
  void (*set_zoom)(int64_t tab, double factor);
  double (*get_zoom)(int64_t tab);
  // Mutes the tab, or not, whatever its page plays; PB_EVENT_TAB_SOUND follows.
  void (*set_muted)(int64_t tab, int on);
  // Floats the video playing in the tab's page in a small window over every app, or puts it
  // back in its page still playing (docs/popout-video.md); PB_EVENT_TAB_SOUND follows when it
  // does. Nothing when the page has no one video that can. Null where the engine has no such
  // window.
  void (*set_video_floating)(int64_t tab, int on);
  // Names the tab whose video floats if the person leaves the app now, or 0 for none. Android
  // asks before the app has gone, so it is told ahead. Null but on a phone.
  void (*set_leave_video)(int64_t tab);
  // Makes a hidden copy of the tab, history included, of its kind, and returns its id.
  int64_t (*duplicate_tab)(int64_t tab);
  // Runs a PBEditCommand in whichever of our pages has the keyboard.
  void (*edit)(int32_t command);
  // Puts plain text on the system clipboard, as a page's Copy would.
  void (*write_clipboard)(const char* text, size_t length);
  // Downloads url as tab's page would, through the Save panel when save_as; tab 0
  // downloads it as the browser's own. It comes from referrer, as Retry has it, or, when
  // that is "", from the page of the tab's last menu.
  void (*download_url)(int64_t tab, const char* url, const char* referrer, int save_as);
  // Runs a PBDownloadCommand on a running download.
  void (*download_command)(uint32_t download, int32_t command);
  // Gives a download PB_EVENT_DOWNLOAD_TARGET held its answer, json as that event's would
  // be: {"path", "prompt"}, or no path to refuse it. One not held, or gone, is ignored.
  void (*target_download)(uint32_t download, const char* json);
  // Answers a page's dialog: OK or not, and a prompt's text.
  void (*answer_dialog)(int64_t dialog, int ok, const char* text);
  // Answers a sign-in dialog: the username and password, or no to cancel.
  void (*answer_sign_in)(int64_t dialog, int ok, const char* username, const char* password);
  // What the person did at a passkey request's step: the action ("cancel", "pin",
  // "account", "phone", "key", "bluetoothOn", "bluetoothSettings", "retry") and its text,
  // a PIN or an account's index (docs/passkeys.md). The Mac only; nothing elsewhere.
  void (*answer_passkey)(int64_t dialog, const char* action, const char* text);
  // Answers the QR code a computer's browser shows for a passkey on a phone: code is its
  // text, and dialog Go's own number for it, below zero (docs/passkeys.md, A computer's QR
  // code). What the computer asks comes as PB_EVENT_PASSKEY_STEP, key, ownMake and ownSign;
  // computerEnded, with a reason, "offline" or "away", says the computer wasn't reached or
  // went. answer_passkey answers with cancel, own, made, signed or ownFailed. No dialog is
  // opened or closed for it. Android only; nothing elsewhere.
  void (*answer_computer)(int64_t dialog, const char* code);
  // Finds text in a tab's page, a new search or the next match forward or back; the
  // counts come back through the FindReply hook with request.
  void (*find)(int64_t tab, int32_t request, const char* text, int forward, int find_next);
  // Ends a tab's search, keeping the active match selected.
  void (*stop_finding)(int64_t tab);
  // Prints a tab's page through the system's print panel, which has its own preview:
  // the Mac's as a sheet on its window, Android's print sheet on a phone.
  void (*print)(int64_t tab);
  // Makes a hidden tab of ours, as create_internal_tab does, that shows Chromium's developer
  // tools for a web tab once they are loaded in it (docs/devtools.md). They follow that tab
  // from page to page. 0 for a tab of ours, and anywhere but the Mac.
  int64_t (*create_tools)(int64_t tab);
  // Has the tools open for a tab, or the next to open, show what its last menu was opened on.
  void (*inspect_menu_target)(int64_t tab);
  // Copies what a tab's page shows now, scaled down to at most max_width pixels across,
  // never up, its shape kept, and keeps it as a JPEG, one per tab, until the next or the
  // tab closes. Our pages' context serves it at chrome://thumb/<tab>, any query ignored,
  // and PB_EVENT_THUMBNAIL follows once it is kept; a copy that fails tells nothing. A tab
  // hidden just after still gets its copy on Android: the window's compositor keeps the
  // page's surface until it is done.
  void (*capture_thumbnail)(int64_t tab, int32_t max_width);
  // Takes a tab's page out of full screen, as its own exitFullscreen() would.
  void (*exit_page_full_screen)(int64_t tab);
  // Fires the click event of a notification a page or its service worker showed, as the
  // person's click on it does, which reaches Go from the system first. A service worker's may
  // be an earlier run's: it is looked for in each of the count workspaces, "" being the
  // profile's own storage. One closed or gone is ignored.
  void (*click_notification)(const char* id, const char* const* workspaces, size_t count);
  // Ends the pushes of sites that may no longer notify, and connects to the push service when a
  // site is still subscribed. Called when the start is over (docs/startup.md), and after that
  // when a site's setting changes.
  void (*check_pushes)(void);
  // Answers PB_EVENT_PERMISSION_REQUEST: a PBPermissionStatus for each of its kinds, in
  // their order. A request answered already, or whose page has gone, is ignored.
  void (*answer_permission)(uint32_t request, const int32_t* statuses, size_t count);
  // What sites are allowed has changed. Once this call has returned, PB_EVENT_PERMISSION_STATUS
  // is asked again for each permission a page uses or watches, and the page is told of one
  // whose answer is another now.
  void (*permissions_changed)(void);
  // Makes a window and the page covering it, chrome://<page>/: a shell, "shell/<id>", or
  // "picker" in a copy that hasn't chosen its profile. It puts it on screen with its first layout, a
  // little down and right of window near, or where a first window goes when near is 0.
  // Its first state follows once this call has returned.
  void (*create_window)(int64_t window,
                        int64_t near,
                        const char* page,
                        const PBWindowLayout* layout,
                        const PBRegion* regions,
                        size_t region_count,
                        const PBVisibleTab* tabs,
                        size_t tab_count);
  // Loads another page in the window in place of the one covering it, as create_window
  // names one. The tabs stay where its layout last put them.
  void (*set_window_page)(int64_t window, const char* page);
  // On Linux, gives the window an app id of its own, by which the desktop shows it under an
  // installed site's icon. Elsewhere it does nothing.
  void (*set_window_app)(int64_t window, const char* app);
  void (*request_window)(int64_t window, int32_t request);  // PBWindowRequest
  // Puts the window's frame on screen there, y down from the top of the main screen.
  void (*set_window_bounds)(int64_t window, double x, double y, double w, double h);
  // Puts the window into a PBWindowMode from whatever it is in now.
  void (*set_window_mode)(int64_t window, int32_t mode);
  // regions are in order: the first that holds a point decides. None holds it: the page
  // there. tabs are the tabs the window shows; every other tab is hidden.
  void (*set_window_layout)(int64_t window,
                            const PBWindowLayout* layout,
                            const PBRegion* regions,
                            size_t region_count,
                            const PBVisibleTab* tabs,
                            size_t tab_count);
  // Gives the keyboard to a tab's page in the window: at once while the window shows it,
  // else to the window's shell until a layout shows it.
  void (*focus_tab)(int64_t window, int64_t tab);
  void (*focus_shell)(int64_t window);
  void (*send_to_shell)(int64_t window, const char* json, size_t length);
  // Whether the phone's back key goes to the shell first: while on, the window reports
  // the key on the shell's channel as {"t":"backKey"}. Only Android has the key.
  void (*set_shell_back)(int64_t window, int on);
  // Offers the file at path to the system's share sheet, anchored on x, y, w, h, a
  // rectangle in the window's shell coordinates: Android's chooser, the Mac's picker.
  void (*share_file)(int64_t window,
                     const char* path,
                     double x,
                     double y,
                     double w,
                     double h);
  // Offers text, such as a link, to the system's share sheet: Android's chooser; nothing on
  // the Mac, whose menus don't offer it.
  void (*share_text)(int64_t window, const char* text);
  // Fetches the image at url as tab's page would, from its cache when it has it, scales it
  // down to at most max_size pixels on its longer side (0 keeps its size), and writes it at
  // path as a PNG; PB_EVENT_IMAGE_SAVED follows with path.
  void (*save_image)(int64_t tab, const char* url, const char* path, int32_t max_size);
  // Puts the image file at path on the system's clipboard, as a page's Copy image would:
  // Android's; nothing on the Mac, whose menus don't offer it.
  void (*copy_image)(const char* path);
  // Puts word in place of the misspelt one the last right click in tab's page was on. The page
  // has the keyboard.
  void (*replace_misspelling)(int64_t tab, const char* word);
  // Hands a finished file in the downloads folder to the system: a finished download, a
  // stream's MP4, or a file Go put there itself, such as a saved crash report. On a phone it
  // is copied into the shared Downloads, PB_EVENT_DOWNLOAD_PUBLISHED saying where, and opened
  // from there; on a Mac it's typed as a download. mime_type is its type, or "" for the phone
  // to tell from its name. Go asks for each finished download it keeps: one that is a
  // stream's playlist is read instead (docs/video-streams.md).
  void (*publish_file)(const char* path, const char* mime_type);
  // Delivers one message to the page of ours a tab shows: settings, history, bookmarks or downloads.
  void (*send_to_page)(int64_t tab, const char* json, size_t length);
  // Replaces the native menu bar: json is Go's engine.Menu.
  void (*set_menu)(const char* json, size_t length);
  void (*app_command)(int32_t command);  // PBAppCommand
  // The hosts no request of a page may reach, nor any under them, one per line, lower
  // case: the page, its frames, its subresources and its WebSockets. Go sets them once, at
  // start, before any tab.
  void (*set_block_rules)(const char* hosts);
  // The blocker (docs/blocking.md): its table, or null for none, when Block ads is off. Go
  // sets it at start, before any tab, and again whenever it is turned on or off; the table
  // stays valid until the next call. The engine asks it of a page's requests, and of each
  // frame's parts, and runs its watcher.
  void (*set_blocker)(const PBBlockerHooks* hooks);
  // The blocker's rules changed: every renderer forgets the answers it kept.
  void (*blocker_changed)(void);
  // The origins of the pages where the blocker is off, one per line: their requests and
  // parts aren't asked about at all. Go sets them at start and whenever they change.
  void (*set_blocking_off)(const char* origins);
  // Secure DNS (docs/secure-dns.md): mode is net::SecureDnsMode's value, 0 off, 1
  // automatic, 2 secure, and template the DNS-over-HTTPS server's, "" when off. Go sets it
  // at start, before any tab, and again whenever it changes; it holds for every workspace.
  void (*set_secure_dns)(int32_t mode, const char* doh_template);
  // Asks template's server alone, over DNS-over-HTTPS, to look a known name up, as
  // Chrome's settings check a provider; PB_EVENT_SECURE_DNS_CHECKED answers.
  void (*check_secure_dns)(const char* doh_template);
  // HTTP/3 off for some sites (docs/http3.md): their requests go through the app's tunnel
  // at 127.0.0.1:port, so Chromium loads them over TCP. domains is one registrable domain a
  // line, each covering the hosts under it. Go sets it at start, before any tab, and
  // whenever it changes; "" or port 0 sends nothing through the tunnel.
  void (*set_http3_off)(int32_t port, const char* domains);
  // Android only, null elsewhere: which pages the browser loads as their desktop site
  // (docs/desktop-site.md), every site's when by_default but those of domains, and the other
  // way round; domains is one registrable domain a line, each covering the hosts under it.
  // Go sets it at start, before any tab, and whenever it changes.
  void (*set_desktop_sites)(int by_default, const char* domains);
  // Android only, null elsewhere: loads the tab's page again as its desktop site, or not,
  // from the address that first led to it, as Chrome's Desktop site does;
  // PB_EVENT_DESKTOP_SITE follows as it commits. Nothing on the tab's first blank page.
  void (*set_desktop_site)(int64_t tab, int on);
  // Looks host up for the app's tunnel, as a load of it would, with the Secure DNS
  // set_secure_dns last set: in Secure mode never the system's resolver. Chromium hands a
  // proxy the name, not an address. PB_EVENT_HOST_RESOLVED answers with id.
  void (*resolve_host)(int64_t id, const char* host);
  // What an engine built on Chromium's content layer adds: its generated hooks, the
  // table in pb_content_abi.h. Null in an engine without them.
  const struct PBContentHooks* (*content_hooks)(void);
  // Asks the main thread to call run_posted soon.
  void (*post_wakeup)(void);
  // Android only: opens the system's package installer for the APK at path, where the user
  // confirms. The Mac swaps its own bundle, and leaves this null.
  void (*install_update)(const char* path);
  // What a build with extensions adds: the table in pb_extensions_abi.h. Null in a build
  // without, where nothing calls it.
  const struct PBExtensionCalls* (*extensions)(void);
  // Android only: shows how a download stands in its notification, id being Go's for the
  // download's whole life: its name, its file, a PBDownloadState, the bytes so far and of
  // all (-1 unknown), and whether paused. Running, it shows progress; done, a tap opens the
  // file; cancelled, it goes; failed, it says so. The Mac leaves this null.
  void (*show_download)(int64_t id,
                        const char* name,
                        const char* path,
                        int32_t state,
                        int64_t received,
                        int64_t total,
                        int paused);
  // A desktop's: asks the user for a folder, in Chromium's own file dialog as a sheet on the
  // window, opening at start, or where it last was for "": as Import asks for another
  // browser's, starting where the browsers keep theirs. PB_EVENT_FOLDER_CHOSEN says which.
  // Android leaves it null.
  void (*choose_folder)(int64_t window, const char* start);
  // Android only: why the app's process with this id, one from an earlier run, ended, as
  // Android 11 and later keep it: ApplicationExitInfo's REASON_ number. Before 11, or with
  // no record of it, the app's crash log says: REASON_CRASH or REASON_CRASH_NATIVE for a
  // crash logged of that process, -2 for none; -1 when neither can be read. The Mac leaves
  // it null.
  int32_t (*exit_reason)(int64_t pid);
  // Android only: deletes a finished download's copy in the phone's shared Downloads, by
  // the app's own path for it; 1 when it did, 0 when there is none. The Mac leaves it null.
  int (*delete_download)(const char* path);
  // Linux only: whether the desktop is dark, 1, or light, 0, as its Settings portal says,
  // once at start and at each change (core/system/platform/portal_linux.go): the windows'
  // frames and every page that follows the system, the shells among them, turn with it. The
  // Mac and Android follow their own, and leave this null.
  void (*set_system_dark)(int dark);
  // A page script for world, a PBPageWorld, given once before any tab opens: the engine
  // runs it at document start in every frame of every tab's page, in that world of its
  // own, with a send function bound only there, and tells its messages as
  // PB_EVENT_PAGE_SCRIPT_MESSAGE with the world. The engine knows nothing of what it does.
  // Any other world is ignored.
  void (*set_page_script)(int32_t world, const char* source);
  // Sends a message, kind and its json, to world's page script in a tab's frame, by the
  // names PB_EVENT_PAGE_SCRIPT_MESSAGE gave. 1 when it went; 0 when that document isn't
  // the frame's any more, or the world isn't one, which gets nothing.
  int (*page_send)(int32_t world, int64_t tab, const char* frame, const char* document, const char* kind, const char* json);
  // Fetches url into a new file at path, as a page at the address page in workspace would
  // (docs/video-streams.md): through Chromium's own network in the workspace's storage, so
  // it decides which cookies go and Go sees none, with the page's origin as the initiator,
  // its site as the site for cookies and its address as the referrer; with page "", as the
  // person's own request of url. Only http and https. from is the PBAddressSpace the request
  // is made from, as the one the playlist naming url came from: the network service refuses
  // a server on a more private address, as Chromium's local network access does for a page;
  // PB_SPACE_ANY refuses none. range is "first-last", bytes of it, or "" for all.
  // PB_EVENT_FETCHED follows with fetch, Go's number for it, once, unless cancel_fetch
  // comes first.
  void (*fetch)(int64_t fetch,
                const char* workspace,
                const char* page,
                const char* url,
                const char* path,
                const char* range,
                int32_t from);
  // Stops a fetch, whose file goes; nothing is told of it after.
  void (*cancel_fetch)(int64_t fetch);

  // Closes the net log that is running, so its file is complete, and starts the next at
  // once; PB_EVENT_NET_LOG_FINISHED hands over the closed one
  // (docs/crash-and-error-reports.md).
  void (*finish_net_log)(void);
  // The newest crash dumps, up to newest of them, read as text: each one's process, time,
  // signal, Chromium's message and the crashing thread's frames. Never NULL; the caller
  // frees it with free_string.
  char* (*crash_dumps)(int32_t newest);
  // The name a site's host shows by (docs/ux-guide.md, "Site names"): host, as an address
  // has it (ASCII, its xn-- form for a name in other letters), in its own letters when
  // Chromium's IDN spoof check passes (url_formatter's IDNToUnicode), else unchanged, so a
  // lookalike keeps its xn-- form. UTF-8, any thread, never NULL; the caller frees it with
  // free_string.
  char* (*site_name)(const char* host);
  // Frees a string the adapter returned, crash_dumps' and the extensions' list, with the
  // allocator that made it: the content library's, which on Android is Chromium's own and
  // not the C library's, whose free aborts on it. tools/abi_frees.py checks that Go frees
  // nothing of the adapter's with C.free, and the adapter nothing of Go's with free().
  void (*free_string)(char* s);
} PBEngineCalls;

// What the adapter can tell the Go core, once PBInit (pb_exports.h) has said this copy runs.
// The main binary fills it in from Go's exports and hands it to ProjectBMain. Helpers have no
// Go and no table.
typedef struct PBGoCalls {
  // The folder this copy keeps its own files in, which PBInit claimed (pb_exports.h): the
  // profile's, or the root for a copy that picks its profile later, through open_profile.
  // malloc'd; the caller frees it with free below.
  char* (*copy_dir)(void);

  // skip_welcome is --skip-welcome: a start that would open the welcome notes it
  // finished instead.
  void (*start)(const PBEngineCalls* calls,
                const char* blocked_hosts,
                int skip_welcome);
  // Opens the browser's window in a copy started for a push (--push), which has none, as a
  // start would have: the person opened the app. Android's alone.
  void (*open)(void);
  void (*stop)(void);
  void (*run_posted)(void);

  // Every event: the adapter's own (PBEvent) and content's hooks. Returns 1 when Go
  // answered and result holds the answer, 0 to let content do its default.
  int (*hook)(int32_t hook, const PBValue* args, size_t count, PBValue* result);

  // Development only, used by the driver to measure the boundary.
  void (*force_gc)(void);
  // Returns 1 if a nil dereference in Go was recovered as a normal panic.
  int (*recover_nil_deref)(void);
  // Crashes on purpose, to test the crash log: 0 a nil dereference in Go on the calling
  // thread, 1 a panic there, 2 a nil dereference in a new goroutine, 3 a nil
  // dereference in C called from Go.
  void (*crash)(int32_t kind);
  // Returns a string the caller frees with free below.
  char* (*go_stats)(void);
  // One of the shell's built files, which Go holds (core/shellfiles), by its name under the
  // shell's folder, as "settings/index.html" or "shell/pbshell/pbshell.js": its bytes,
  // length long, which the caller frees with free below; NULL when there is no such file.
  char* (*shell_file)(const char* name, size_t* length);


  // The timeline, Go's record of what happened and when (core/timeline). The adapter
  // uses these through engine/browser/timeline.h. Times are nanoseconds since process
  // start. timeline_start comes first: the file goes in the folder copy_dir names,
  // and the process is already process_age old.
  void (*timeline_start)(const char* profile_dir, int64_t process_age);
  int64_t (*timeline_now)(void);
  // kind is a PBTimelineKind; t is the entry's time, or -1 for now.
  void (*timeline_record)(int32_t kind,
                          int64_t t,
                          const char* name,
                          size_t name_length,
                          const char* text,
                          size_t text_length);
  // The moment one of our pages' own clock started, by its channel's name.
  void (*timeline_page_origin)(const char* page, int64_t t);

  // Frees a string Go returned, with the allocator that made it: Go's C library's. The
  // content library's own free is Chromium's allocator on Android, which can't.
  void (*free)(void* p);
} PBGoCalls;

#endif  // PROJECT_B_ENGINE_ABI_PB_ABI_H_
