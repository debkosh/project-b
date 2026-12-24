# The update, before it is published

The app updates itself from the manifest of the published releases, so an update to a build that
isn't out yet can't be tried with it. Here a copy of the older app asks a server on this machine
instead, and everything after that is real: its own updater, the download, the check of the
signature, Relaunch or Android's installer.

1. **The test copy.** `readdress.py` changes one string, the manifest's address, at the same
   length: in the Mac app's `project_b`, in the APK's `libcore.so`. The copy is signed again
   as a release is, has TEST-ONLY in its name, stays on the test machines and is deleted after.
2. **The list.** `manifest.py <folder> stable=<version> dev=<version> "<version>:darwin/arm64=<zip>"`
   writes `releases.json`. What it offers is the real file, not a copy.
3. **The server.** `serve.py <folder>`, on 127.0.0.1:8177.
4. **The Mac, in a test Mac only,** from the source tree: `mac_update.py <test copy> <channel>
   <version wanted, or none>`. Tabs, a pin with its icon, colours and a login are put in, and
   compared after the update. `ext_update.py <test copy> <version> [--flag] [--byhand]` does it
   with an extension: still there, still blocking, its own settings kept.
5. **A phone:** `PB_TREE=<source tree> ADB_SERIAL=... OUT=... and_update.py <test copy> <channel>
   <version, or none>`; and `password_upgrade.py`, with OLD and NEW, for a saved password that has
   to open in the new build. `tools/phone_secret_upgrade.py` is its companion for sync's key.

The cases, for a Stable: the last Stable to it; the newest Dev moved to Stable; the newest Dev
on Dev, offered nothing; the Stable on Stable, offered nothing; the Stable moved to Dev, while
Dev is older and once it is newer. An extension once with extensions turned on by hand in the
last Stable, and once from Dev.

On 2026-12-25 it found that a Dev build moved to 0.3.18 loses sight of its extensions until
their flag is turned on.
