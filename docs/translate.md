# Translating a page

A design for discussion, 2026-12-04. Nothing here is built. The owner asked for "a page
translate feature similar to google chrome", and would "prefer on device translation via
some model downloads or using android native ones". This doc says what exists to build it
from, how it fits our engine interface, what the person sees, and the choices that are his.

## In short

**Recommendation:** translate on the device, everywhere, with Mozilla's Bergamot engine and
Firefox's translation models. Both are open (MPL-2.0), need nothing from Google, and run on
the Mac, Linux and Android. We mirror the models on our own GitHub release, download a
language the first time it is needed, and keep it. Our own small library wraps the engine
outside `engine/`, as `libpbblock` wraps the ad blocker, so the engine can be swapped later.
A script of ours walks the page's text in a world of its own, as the form script does, and
puts the translation back in place, as Firefox does. Nothing the page says ever leaves the
device.

**The risk** is speed on a phone. Firefox runs the same models on Android, but as
WebAssembly with a fast path only Firefox has; a native arm64 build of the engine is ours to
make. So the first step is a spike that measures it on a phone and a Mac before anything
else is built ([Steps](#steps)).

## What exists

### Chromium's translate: not on device, not usable without Google

- **Chrome's page translation is Google's server.** The renderer runs a script in an
  isolated world (`components/translate/content/renderer/translate_agent.cc`), but that
  script, `element.js`, is fetched at run time from `translate.googleapis.com` with Chrome's
  API key (`components/translate/core/browser/translate_script.cc`), and it walks the page
  and sends its text to Google. The bundled `translate.js` is only glue for it.
- **What a fork could reuse** is plumbing: the driver and agent mojo interfaces, language
  prefs, and CLD3 language detection. The page text for detection and the translate UI both
  live in `chrome/`, which we don't build. Reusing the plumbing without its script buys
  little; our form script's carrier already does the same job ([below](#how-it-fits-the-engine)).
- **On-device translation in Chromium** is the web's Translator API (Blink's
  `modules/ai/on_device_translation`, served by `components/on_device_translation`). Behind
  it is **TranslateKit**, a closed Google library that Chrome downloads, with its language
  packs, through Google's component updater. No licence or redistribution terms are
  published, and Chromium doesn't build it for Android at all. Not usable by us.
- **Language detection:** Chrome's newer detector is a TFLite model served only from Google's
  model service. CLD3 (Apache-2.0) is still in the tree.

### Other browsers

- **Firefox:** on device since 2022. Bergamot (a fork of Marian) as WebAssembly in a worker,
  one model per direction with English as the pivot (Spanish to French is Spanish to English
  to French), CLD2 for detection, models downloaded per language from Mozilla's servers. On
  Android too. Its page script (`translations-document.sys.mjs`) is the model for ours.
- **Brave and Vivaldi:** a server, Lingvanex on their own machines. Not on device.
- **Cromite:** translation turned off. No Chromium fork we found runs Firefox's models.

### On-device engines

| Engine | Licence | Per direction | Platforms | Needs Google |
|---|---|---|---|---|
| **Bergamot + Firefox models** | MPL-2.0, code and models | 10–45 MB, about 24 MB typical | Mac, Linux, Android | No |
| CTranslate2 + OPUS-MT | MIT, models CC-BY 4.0 | about 50 MB | Mac, Linux; Android unproven | No |
| Android ML Kit | Closed, Google's terms | about 30 MB per language | Android | Yes: Google downloads, usage metrics to Google, Google's attribution on screen |
| Android `TranslationManager` | The phone maker's service | The maker's | Android 12+, only where the maker ships a service | Depends on the phone |
| Apple Translation | Apple's | Apple's | macOS 26 without UI, installed languages only | No |

- **Firefox's models today:** 115 directions, 57 out of English and 58 into it, about 52
  languages. A language both ways is about 50 MB to download. Mozilla moved the models'
  home to `mozilla/translations` in 2025; the files are MPL-2.0, so we may mirror them with
  the licence beside them.
- **Speed:** Mozilla measured about 105 words a second for plain WebAssembly against about
  625 for native code on an x86 desktop. Nobody publishes phone numbers. Native arm64 needs
  the ruy matrix library in place of intgemm: translateLocally (MIT) builds the engine that
  way on Apple silicon; an F-Droid app runs Firefox's models on Android through slimt, which
  is GPL-2.0, so we can't use it, but it shows a phone can.
- **Android's own:** ML Kit is closed, sends metrics to Google, and is a Google dependency in
  an app that has none; whether it works without Play services is unknown.
  `TranslationManager` returns nothing on a phone whose maker ships no service, and there is
  no list of which do. Neither gives the same languages, quality or behaviour on the Mac and
  Linux, so the page would translate differently per platform.

### Language detection

- **CLD2** (Apache-2.0, small, built in, no download): what Firefox uses, after trying
  fastText and finding it too slow.
- **CLD3** (Apache-2.0): in Chromium's tree, but inside `engine/` it would tie detection to
  Chromium.
- fastText's lid.176 is CC-BY-SA, lingua-rs is 300 MB with all languages. Not worth it.

Detection reads the page's own `lang` and the text, as Chrome and Firefox do, and trusts the
text when they disagree.

## How it fits the engine

```
GitHub release (models + signed catalogue) ──▶ core/translate (Go)
                                                 │ downloads, checks, keeps, picks
                                                 ▼
                                     libpbtranslate (C++, Bergamot + CLD2)
                                                 ▲
             detect / translate blocks ──────────┘ (Go calls it off the main thread)
                        │
   engine: page script carrier ──PB_EVENT_PAGE_MESSAGE──▶ Go ──page_send──▶ the frame's script
```

1. **`libpbtranslate`**, our small library in `core/translate/lib/`: Bergamot's engine and
   CLD2 behind a plain C interface. A shared library, as `libpbblock` is, so its C++ and its
   matrix code stay to themselves; built by `engine/build_go.py` beside the Rust one, pinned
   by commit. Core links it and is the only part that does. Replacing it, with another
   engine or with a platform's own (ML Kit, Apple's), is another library with the same
   interface; nothing in the engine or the shells changes.

   ```c
   char* pbtr_detect(const char* text, size_t len, const char* declared); // "ja", or "" unsure
   PBTranslator* pbtr_open(const char* model_dir);   // one direction, from its files
   char* pbtr_translate(PBTranslator*, const char* const* blocks, size_t n, int html); // JSON
   void  pbtr_close(PBTranslator*);
   void  pbtr_free(char*);
   ```

   `pbtr_translate` blocks while it works; Go calls it from a goroutine, never the main
   thread, and posts the answer back. Pivoting through English is two directions open, done
   by Go.

2. **The page script carrier, made general.** The form script already has what translation
   needs: Go gives the engine a script, the renderer runs it in a world of its own in every
   frame, and its messages reach Go as `PB_EVENT_FORM_MESSAGE` with the frame's names; Go
   answers with `form_send`. The change is to carry more than one: `set_page_script(world,
   source)`, the event and `page_send` naming the world. The forms script becomes one world
   of two. The engine still knows nothing of forms or translation, and the mock carries both
   the same way.

3. **`core/translate`, in Go:** the catalogue, the downloads, the files, the person's choices,
   which models are loaded (one or two at a time, closed after a few idle minutes, as a
   direction is 50–100 MB in memory), the queue of blocks per tab, and the offer.

4. **The models release** on GitHub ([below](#where-the-models-come-from)).

### What the page script does

The script is Firefox's way, written again for our carrier:

- **Detect.** Once a page has loaded and been still for a moment, the tab's own frame sends a
  sample of its visible text (a few KB) and its `lang`. Go detects and decides whether to
  offer. Only a page's own text, only to Go, never stored.
- **Walk.** On Translate, each frame's script walks its document with a TreeWalker into
  blocks: an element whose children are text and inline elements is one block, sent as its
  inner HTML with each inline child marked by an id. It skips `script`, `style`, `code`,
  `pre`, `textarea`, inputs, SVG, editable areas, and anything marked `translate="no"` or
  `notranslate`. `title`, `alt`, `placeholder` and `aria-label` go as text of their own.
- **Order.** Blocks near the viewport go first; the rest follow as the person scrolls. A
  block scrolled far past before its turn is dropped from the queue.
- **Put back.** The engine translates HTML and keeps the marked tags. The script rebuilds each
  block from the original nodes in the translated order, so links, buttons and their
  listeners are the page's own still, not copies. It keeps the original of every block it
  changed.
- **Keep up.** A MutationObserver translates text the page adds or changes while it is
  translated: a feed loading more, a reply opening.
- **Show original** puts every block back from what it kept. A reload shows the original,
  unless the language is one to always translate.
- **Frames:** each frame's script works its own document; Go asks each frame of the tab. A
  frame of another site is translated too, as the person sees it as part of the page.

### Where the models come from

- **We mirror Firefox's models on a GitHub release** of our own, made by a workflow, as the
  blocking lists are: the files as Mozilla publishes them, the licence beside them, and a
  catalogue (each direction, its files, sizes and checksums) signed with our lists key. Go
  checks the signature and each file's checksum; a model that fails is never loaded.
- **Downloaded on first use,** one language at a time: both directions with English, about
  50 MB. English itself needs nothing. Kept in the copy's folder, shared by every profile.
- **A new model** is a new catalogue; Go fetches it on its own schedule, never at start
  ([startup.md](startup.md), `core/later`), and replaces a language's files only after the
  new ones check.

### Privacy

The page's text stays on the device. The one network call is the model download from GitHub,
which says only which language was asked for.

## What the person sees

Drawn by each shell from Go's state (`tab.translate`: the page's language, the target,
whether it is offered, translating, translated, downloading with progress, or failed), with
every choice one message back. ux reviewed this section (2026-12-04) and draws the mocks once
the owner approves the direction.

- **The offer differs on purpose.** On the desktop the offer is the button alone: on a page in
  a language the person doesn't read, the address field shows a quiet translate button, and
  its panel never opens by itself. The desktop's address field has room for a quiet button;
  the phone's doesn't, so the phone shows a card instead.
- **The desktop panel** hangs from the button, as the star's does: "Translate from
  Japanese?", with the target as a small chooser under it ("into English ▾"),
  **Translate** filled on the right, Not now beside it, and Never translate Japanese as a
  quiet text button on the left. Its ⋯ has Always translate Japanese and Never translate
  this site.
- **The phone card** is the design system's nudge card, above the address bar: "Page in
  Japanese", then Translate as an accent text button, ⋯ and ×. The × is Not now. The ⋯ has
  Never translate Japanese, Always translate Japanese and Never translate this site. It goes
  when the page scrolls, as the bars do, and doesn't come back on that page.
- **Always translate Japanese:** once chosen, a Japanese page is translated as it loads, with
  no offer.
- **The page menu** has Translate… on every page, offered or not: it opens the panel (on a
  phone, a sheet) with both languages to choose, for a page whose language was missed or a
  person who wants it in another language. On a translated page it reads Show original.
- **While a language downloads**, the panel or card says "Downloading Japanese, 24 of 50 MB",
  with Cancel alone, as a download has: a language can't pause, and Try again shows only once
  it has failed or been cancelled ([ux-guide.md](ux-guide.md#anything-that-takes-time)). A
  failed one reads "Failed: " and why in plain words, with Try again. The page then
  translates from the top of the screen down.
- **Translated, desktop:** the button is drawn in the accent colour, as the star is on a
  bookmarked page, not filled; its panel says "Translated from Japanese", with Show original
  and the two languages.
- **Translated, phone:** the card comes back once as "Translated from Japanese · Show
  original" and goes on scroll; after that, Show original is in the page menu.
- **Never translate this site** is kept in `core/sites` as a new kind, `translate` (`offer` or
  `never`). The site panel's row is "Translate" with a small Offer · Never `Segmented` on its
  right, drawn only when the page isn't in a language the person reads or the site has a
  saved choice. Site settings lists it too.
- **Settings, a Languages section:** Offer to translate pages (on by default); the languages
  the person reads (the system's to start), never offered; translate into (the system's
  language); always translate (a list, each removable); never translate (the same); and the
  downloaded languages with their sizes, each with Remove.

## Steps

1. **Spike, measured:** Bergamot built natively with ruy for Mac arm64 and Android arm64, one
   Firefox model, words a second on the Mac and on a real phone and an emulator. Beside it,
   Firefox's WebAssembly build in a page of ours, as the fallback's number. The result
   decides native or WebAssembly before step 2.
2. `libpbtranslate`, `core/translate` and the models release, with Go tests on a small model.
3. The page script carrier made general, the translate script, and the e2e on the mock with a
   fixture page: blocks walked, links kept, show original, a page that adds text.
4. The offer, panel, card and Settings in the Standard and Mobile shells, after ux's review;
   then the other shells.
5. Drives on the Mac and a phone: a Japanese and a Spanish page, always translate, a
   download cancelled and retried.

## Choices for the owner

1. **One engine everywhere, or Android's own on a phone?** Recommended: Bergamot on every
   platform, so a page translates the same way on each and nothing depends on Google or the
   phone's maker. ML Kit would bring Google's downloads, metrics and attribution;
   Android's own service is missing on many phones.
2. **Where the models come from:** our own GitHub release, mirrored and signed
   (recommended), or straight from Mozilla's servers, which saves the workflow but depends on
   Mozilla's service staying where it is and tells it what each person downloads.
3. **Native or WebAssembly:** decided by the spike's numbers, unless he would rather start
   with WebAssembly, which needs no native build and is slower.
4. **The offer:** a quiet button and panel on the desktop and a card on the phone (recommended, ux agrees), or
   a bar over the page everywhere, as Chrome once had.
5. **Languages at the start:** all of Firefox's, each downloaded only when asked
   (recommended), or a short list first.
