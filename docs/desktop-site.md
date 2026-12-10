# Desktop site, on Android

A page asks for the site's desktop version, as Chrome on Android's "Desktop site" does: the
desktop user agent, the page laid out at a desktop width and zoomed out to fit, remembered
for the site. This page is the spec: what Chrome does, with its code, and ours beside it.

## What Chrome does

**The menu.** "Desktop site", with a checkbox, in the app menu of every Android Chrome but
desktop Android (which always asks for desktop sites), and not on Chrome's own pages
(`AppMenuPropertiesDelegateImpl.maybeBuildRequestDesktopSiteListItem`). It is checked while
the page was loaded with the desktop user agent: the committed entry's
`GetIsOverridingUserAgent()`, not the saved setting. Its spoken names are "Turn on Request
desktop site" and "Turn off Request desktop site".

**Pressing it** (`ChromeActivity`, `request_desktop_site_id`):

1. Saves the site's setting (`DesktopSiteUtils.setRequestDesktopSiteContentSettingsForUrl`):
   a domain-wide exception, `[*.]example.com` for the page's registrable domain, and drops
   any exception for the exact host. When the new value equals the global setting, the
   exception is removed rather than kept.
2. Switches the tab (`TabUtils.switchUserAgent` →
   `NavigationControllerAndroid::SetUseDesktopUserAgentInternal`): sets the committed
   entry's `SetIsOverridingUserAgent`, has the renderer's preferences sent again, and reloads
   with `LoadOriginalRequestURL()`, so a page reached by a redirect asks the first address
   again. Nothing happens on the tab's initial blank entry.

**The user agent** (`content_utils.cc`, set on every tab's WebContents at its start):

- The string: Chrome's desktop Linux one, `Mozilla/5.0 (X11; Linux x86_64) ...` with the
  same product and version.
- Client hints: the phone's own metadata with `mobile ?0`, platform `"Linux"`, an empty
  platform version, an empty model, the desktop form factor, architecture `x86`, bitness
  `64`, not WoW64.
- `SetUserAgentOverride(ua, override_in_new_tabs)`: the override is used only for an entry
  marked overriding.

**Which navigation gets it** (`TabImpl.calculateUserAgentOverrideOption`): for each load the
browser starts (the address bar, a new tab, a reload) it reads the site's setting for the
URL. If it differs from the tab's current state, the load says TRUE or FALSE; otherwise
INHERIT. A page's own links inherit the current entry's state
(`WebContentsImpl::ShouldOverrideUserAgentForRendererInitiatedNavigation`), so a link from a
desktop page stays desktop. A reload first switches if the setting for the page changed
(`switchUserAgentIfNeeded`). Preloads ask the same through
`WebContentsDelegate::ShouldOverrideUserAgentForPreloading`.

**The layout** is content's, not Chrome's: with the entry overriding and the override's
`mobile` false, `WebContentsImpl::ComputeWebPreferences` turns `viewport_meta_enabled` off.
The page ignores its `<meta name=viewport>`, lays out at Blink's default 980 px and starts
zoomed out to fit the width. On a large tablet content also applies desktop scale limits;
on a phone it doesn't.

**Defaults** (`DesktopSiteUtils`):

- The global setting (Site settings → Desktop site) is off by default.
- It is turned on once, by itself, on a device with a screen of at least 10 inches, a
  smallest width of at least 600 dp, at least 6.5 GB of memory and an ARM CPU, not on an
  external display, and only if the person never changed it. A message then says so.
- On a tablet (smallest width ≥ 600 dp) a "window setting" asks for the mobile site while
  the window is narrow, as in split screen.
- An external display of a desktop size asks for desktop sites unless the person set
  otherwise.
- `--request-desktop-sites` on the command line asks for them everywhere.

## Ours

Before this, main had none of it: the engine had `ShouldOverrideUserAgentForPreloading` only
as a generated hook nobody answered.

- **Go keeps the setting** as a site kind, `desktop-site`, Off or On, in `core/sites`,
  offered on Android alone. It is kept, as Chrome's, for the registrable domain
  (`Kind.Domain`), so `m.example.com` and `www.example.com` share it, and a value equal to
  the default is removed. Go hands the engine the domains that differ from the default
  (`set_desktop_sites`) at start and on every change (`core/app/desktop_site.go`).
- **The menu** has `page.desktopSite`, "Desktop site", under View with `only: android`,
  lifted to the shell's menu's top level (`shell: top`). It is checked while the tab's
  page was loaded as its desktop site (`Tab.Desktop`, from `PB_EVENT_DESKTOP_SITE` at each
  commit), and not shown on our own pages. Both Mobile shells draw it as a checkbox, spoken
  "Desktop site, checkbox, checked" or "not checked" (ux, 2026-12-10: one name, the
  checkbox role and its state, not Chrome's "Turn on Request desktop site"). A menu item
  with a check is `checkable` in Go's menu, so the web shell gives every such item the
  checkbox role, on or off.
- **Pressing it** keeps the site's value and asks the engine to switch the tab
  (`set_desktop_site`): `entry->SetIsOverridingUserAgent`, then
  `WebContents::OnWebPreferencesChanged()` (content's `UpdateOverridingUserAgent` is just
  that), then `LoadOriginalRequestURL()`, with Chrome's skip on the initial entry.
- **The engine** (`engine/browser/desktop_site.cc`) gives every web tab Chrome's desktop
  user agent and client hints, made as `content_utils.cc` makes them. The address bar's
  loads (`Engine::LoadURL`), a link's new tab (`OpenURLFromTab`) and preloads pass TRUE,
  FALSE or INHERIT as `calculateUserAgentOverrideOption` does. A reload first switches if
  the site's choice changed. A page's own links inherit, in content.
- **The site panel** of the web Mobile shell has a Desktop site row, Off or On, beside
  Translate; a change applies when the page reloads, as the panel's others do. The native
  Mobile shell has no site panel.
- **Layout:** nothing of ours; content does it, as for Chrome.
- **Defaults:** off, as Chrome's on a phone.

## Not copied, and why

1. **No global switch in Settings yet.** Chrome has Site settings → Desktop site for every
   site. Ours is off for every site; the menu and the site panel set it per site.
2. **No large-screen default.** Chrome turns the global setting on by itself for a screen of
   10 inches or more (600 dp, 6.5 GB, ARM). That needs the display's size from Android's
   Java at start, a new piece of oskit or of the engine, and a phone never meets it.
3. **No tablet window setting** (mobile site in a narrow split-screen window). On Android a
   narrow window already loads a Mobile shell. Recommendation: leave it out until a tablet
   is in use.
4. **No message** when the large-screen default turns on.
5. **No external-display rule** and no `--request-desktop-sites` switch.

None of the five changes what a phone does, and each can be added later (agreed
2026-12-10).
