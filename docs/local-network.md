# Local network access

A secure public page that fetches an address on the local network (a printer, a router, a
NAS) or on this device (`localhost`, a server another app runs) asks first, as Chrome does.
Before, the engine sent the request to Go, which didn't know the kind and denied it unasked,
so the fetch failed with nothing shown.

## What Chrome does, and where

- **Content decides when to ask.** The network service sorts every address into public, local
  or loopback, and a request to a more private space than the page's goes to
  `StoragePartitionImpl::OnLocalNetworkAccessPermissionRequired`. For a document or a subframe
  it reads the permission and asks for it while it is Ask; for a worker it reads it and never
  asks. A main frame's navigation is allowed and a prerender's or fenced frame's is blocked,
  without asking. A non-secure page is blocked without asking
  (`local_network_access_util.cc`). All of this is content's, and ours already runs it.
- **Two permissions**: `LOCAL_NETWORK` for a local address and `LOOPBACK_NETWORK` for this
  device, each an Ask, Allow or Block content setting kept per origin
  (`content_settings_registry.cc`). `LOCAL_NETWORK_ACCESS` is the two as one, for
  `navigator.permissions.query({name: 'local-network-access'})`: the decided one where the
  other is Ask, else Block where either is, else what both are
  (`LocalNetworkAccessCompatPermissionContext`). It is never requested.
- **No Allow this time**: neither is among the kinds with one-time grants
  (`GetTypesWithTemporaryGrants`), and neither needs a press.
- **Words** (`permissions_strings.grdp`, `site_settings_strings.grdp`): "site wants to access
  other devices on your local network", "site wants to access other apps and services on this
  device"; in site settings, "Local network" and "Apps on device".
- **On Android**, a connection the OS refuses for want of its own local network permission
  (`ACCESS_LOCAL_NETWORK`, enforced only for an app targeting Android 17, SDK 37) comes to
  `ContentBrowserClient::RequestPlatformLocalNetworkPermission`, where Chrome asks for the OS
  permission, as it does for the camera.

## Ours

- `core/sites` knows `local-network` and `loopback-network` as askable kinds, kept for the
  origin like the camera's, with no Allow this time and no press needed, and computes
  `local-network-access` from them as Chrome does. That is all Go needed: the engine already
  named the three kinds (`engine/browser/permissions.cc`), and the prompt and the site sheet's
  rows come from the kinds.
- Each shell's prompt says Chrome's words, with a network glyph (`sdk/sites.js`
  `permissionAsk`); the site sheet and Settings list "Local network" and "Apps on device".
- The native Mobile shell draws these prompts in its sheet, as it draws the downloads
  question. It drew no other site question until now, and a local network one left undrawn
  would leave the page's fetch waiting for ever.

- An extension's own pages and its worker count as this device, as in Chrome
  (`DetermineAddressSpaceFromURL` and, for the worker,
  `ShouldServiceWorkerInheritPolicyContainerFromCreator`,
  `engine/extensions/browser/content_hooks.cc`), so their requests are never asked about,
  whichever sites the extension is allowed on. One not allowed on the address is held by the web's
  cross-site rules instead: it reads nothing unless the server agrees, and a request that needs
  the server's yes first isn't sent without it. A plain GET does reach the server, though its
  answer can't be read: Chrome does the same with the same extension (Chrome for Testing,
  2026-12-26). Tried with a server on the same device and with one on another machine. A script it puts in a site's page is still the page's.

## Left out

- **The Android OS permission.** We target SDK 34, so Android never refuses the connection
  and content never asks; `RequestPlatformLocalNetworkPermission` stays content's default.
  When we target 37 it needs the camera's OS path (docs/media-permissions.md).
- **The warn-only mode and enterprise policy overrides**
  (`ShouldOverrideLocalNetworkAccessRequestPolicy`): we have no policies for it.
