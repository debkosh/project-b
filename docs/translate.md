# Translating a page

A design, 2026-12-04, **approved by the owner on 2026-12-06** ("yes build it"), with the
recommended answer to each of his choices below. The owner asked for "a page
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

**Speed is not the risk it looked.** The spike (2026-12-05, [below](#the-spike-measured))
built the engine natively for the Mac and Android arm64 and timed Firefox's models: the
first screenful of a 2,000-word article in about 0.3–0.4 seconds, the whole of it in under
2 on one thread, on the Mac and an emulator. A real phone's cores are slower, and the one
number still missing is a real phone's; memory, about 200–350 MB with a language loaded and
up to 740 MB for Chinese, is the cost to watch. Chinese and Indonesian are as fast as German
or faster.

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
   source)`, the event, now `PB_EVENT_PAGE_SCRIPT_MESSAGE`, and `page_send` naming the world. The forms script becomes one world
   of two. The engine still knows nothing of forms or translation, and the mock carries both
   the same way.

3. **`core/translate`, in Go:** the catalogue, the downloads, the files, the person's choices,
   which models are loaded (one or two at a time, closed after a few idle minutes, as a
   direction is 200–350 MB in memory, as the spike measured), the queue of blocks per tab, and the offer.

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
  this site. Not now closes the panel and keeps the button, so a change of mind is one
  press; Never translate Japanese and Never translate this site take the button away, and
  Translate… in the page menu still works.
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
  failed one reads "Failed: couldn't download Spanish", with Try again. The page then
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

**ux's mocks, 2026-12-06** (`~/PW_TOOLS/ux-pass/translate/` on the build Mac: desktop, phone,
site panel and Settings, light and dark) settle these details:

- **The phone's translated card** is one line with no ×: "Translated from Japanese · Show
  original". It goes on scroll or after 8 seconds, whichever is first; it shows once.
- **Downloading** is two lines: "Downloading Japanese", with "24 of 50 MB" muted under it,
  then a thin progress bar, and Cancel as the accent text button. The desktop panel stacks
  the same way.
- **Failed, desktop:** "Failed: couldn't download Spanish", and under it why in plain words
  when it is known ("No connection", "Not enough space"), no line when it isn't; Try again
  filled and Not now beside it. **Phone:** one line, "Failed: couldn't download Spanish",
  with Try again and ×. A page that couldn't be translated reads "Failed: couldn't
  translate the page".
- **Both languages as two choosers side by side,** From and Into, an arrow between them in
  place of the words, which a screen reader hears, in the translated panel and in Translate….
  The translated panel's one action is Show original, outlined, on the right; Translate… has
  Cancel and Translate.
- **Settings › Languages** opens with "Pages are translated on this device: their words never
  leave it." (true: only a language's model is downloaded). Always and never translate are
  groups of their own; a site never translated sits in the Never translate group with "Site"
  under its name.
- **The site panel's Translate row** goes after Pop-ups and before Use HTTP/3, a `Segmented`
  as the rows beside it.

## The spike, measured

2026-12-05, throwaway evidence: branch `translate-spike` holds the bench and how it was built.
Nothing of it is product code.

**What ran.** bergamot-translator (browsermt, main of 2024-05) built natively with CMake:
on the Mac with ruy for the 8-bit maths and Apple Accelerate for the rest; for Android
arm64 with the NDK and ruy alone. A bench of ours (`bench.cpp`, 90 lines) loads one direction
and times, on one process: the first sentence; the first 300 words, about a screenful; the
whole 2,000-word text; and the same text as page HTML, each paragraph a `<p>` with a link in
it, as the page script would send blocks. Firefox's current models (Remote Settings,
`translations-models-v2`): English to German and German to English (base-memory, 31 MB each
unpacked), English to Hindi (tiny, 17 MB). The text: about 2,000 words of Wikipedia's
Bicycle article, in English and in German.

**Where.** The Mac is an M3 Ultra, quiet. The emulator is emu-5600, Android 14 arm64, 4
cores, running beside two other emulators' drives: its cores are the Mac's own, so it says
the arm64 build works and how it scales, not how fast a phone is.

| | Threads | Load | First sentence | First 300 words | 2,000 words | As HTML | Memory loaded / peak |
|---|---|---|---|---|---|---|---|
| Mac, en→de | 1 | 0.07 s | 0.06 s | 0.37 s | 1.69 s (1,190 words/s) | 1.65 s | 345 / 404 MB |
| Mac, en→de | 2 | 0.07 s | 0.08 s | 0.38 s | 0.96 s (2,120 words/s) | 0.93 s | 345 / 592 MB |
| Mac, de→en | 1 | 0.07 s | 0.09 s | 0.39 s | 1.91 s (1,050 words/s) | 1.90 s | 345 / 414 MB |
| Mac, en→hi | 1 | 0.06 s | 0.03 s | 0.17 s | 0.76 s (2,680 words/s) | 0.78 s | 218 / 251 MB |
| Mac, en→hi | 2 | 0.05 s | 0.04 s | 0.18 s | 0.42 s (4,850 words/s) | 0.42 s | 218 / 369 MB |
| Emulator, en→de | 1 | 0.13–0.16 s | 0.09 s | 0.30–0.32 s | 1.30 s (1,550 words/s) | 1.32–1.34 s | 277 MB |
| Emulator, en→de | 2 | 0.15 s | 0.09 s | 0.38 s | 0.76 s (2,670 words/s) | 0.78 s | 276 / 449 MB |
| Emulator, en→hi | 1 | 0.11 s | 0.04 s | 0.13 s | 0.61 s (3,320 words/s) | 0.60 s | 186 MB |
| Emulator, en→hi | 2 | 0.12 s | 0.10 s | 0.15 s | 0.37 s (5,400 words/s) | 0.40 s | 186 / 303 MB |

**Chinese and Indonesian,** the owner's languages (2026-12-05, Mac, during a quiet moment
of a release's light emulator check): Wikipedia's Bicycle article in Chinese, 3,300
characters, about as much as the 2,000 English words, its screenful 500 characters; and in
Indonesian, 1,900 words. Mozilla ships two Chinese to English models: "base" for computers
and a smaller base-memory one for Android.

| | Threads | Load | First sentence | A screenful | Whole article | As HTML | Memory loaded / peak |
|---|---|---|---|---|---|---|---|
| Mac, zh→en (computer model) | 1 | 0.17 s | 0.05 s | 0.40 s | 1.59 s | 1.71 s | 736 / 805 MB |
| Mac, zh→en (computer model) | 2 | 0.13 s | 0.10 s | — | 1.05 s | 1.07 s | 736 / 1,189 MB |
| Mac, zh→en (Android model) | 1 | 0.12 s | 0.04 s | 0.33 s | 1.40 s | 1.42 s | 559 / 613 MB |
| Mac, en→zh | 1 | 0.12 s | 0.05 s | 0.33 s | 1.42 s (1,420 words/s) | 1.43 s | 549 / 603 MB |
| Mac, id→en | 1 | 0.05 s | 0.02 s | 0.18 s | 0.78 s (2,430 words/s) | 0.81 s | 219 / 255 MB |
| Mac, id→en | 2 | 0.05 s | 0.03 s | 0.15 s | 0.40 s (4,710 words/s) | 0.44 s | 219 / 376 MB |
| Mac, en→id | 1 | 0.05 s | 0.02 s | 0.16 s | 0.66 s (3,050 words/s) | 0.67 s | 220 / 253 MB |

**Against what a person accepts,** under about 2 seconds for what is on the screen:

- **The screen's text comes in a third of a second** on both, and the first sentence in under
  a tenth, so the page can visibly start at once. A phone whose cores are three to four
  times slower than an M3's, as a mid-range one's are, would still show the screen in
  about a second to a second and a half. That is an estimate until a real phone is measured.
- **The whole article in under 2 seconds on one thread,** under 1 on two. The page script
  translates what is on screen first, so the rest is never waited for.
- **HTML costs nothing extra:** the links came back in place (`<a href="#x">` around the
  right German words), at the same speed as plain text.
- **Chinese is as fast as German and Indonesian twice as fast,** but Chinese costs more
  memory: 550–740 MB loaded, against 220 MB for Indonesian, from its larger vocabularies.
  On a phone we'd take Mozilla's Android model, which is both smaller and quicker. Its
  English joins Chinese sentences with no space ("pedal.In Chinese"), so the page script
  puts a space between sentences when the source has none.
- **The tiny models are twice as fast** and smaller in memory; Firefox uses them for most
  languages, and the base-memory size for a few.
- **Memory is the cost:** about 200–350 MB with one direction loaded, and 100–200 MB more for
  each further thread. Most of it is the engine's working area, set to 128 MB per thread
  here as Firefox sets it; lowering it is the first thing to try. So Go loads a direction
  only while a page needs it, uses one thread on a phone, and closes it after a few idle
  minutes, as [How it fits the engine](#how-it-fits-the-engine) says.
- **Size:** the bench stripped is 7.2 MB on the Mac and 8.0 MB on Android, the engine with
  everything it links; the library would be about the same.
- **The build** needed four small patches to its 2019–2024 code for today's compilers (CMake
  4's minimum version, a `constexpr` in SentencePiece's trainer, zlib's old Mac check, and
  `-Werror` on a new warning). Our library would pin the source and carry these patches.
- **Not measured:** a real phone, Linux, and WebAssembly. WebAssembly wasn't needed once
  the native build worked; Mozilla's own figure is about six times slower than native
  without Firefox's built-in fast path.

## Steps

1. **Spike, measured:** done for the Mac and an emulator ([below](#the-spike-measured));
   still to do, the same bench on a real phone.
2. `libpbtranslate`, `core/translate` and the models release, with Go tests on a small model.
3. The page script carrier made general, the translate script, and the e2e on the mock with a
   fixture page: blocks walked, links kept, show original, a page that adds text.
4. The offer, panel, card and Settings in the Standard and Mobile shells, after ux's review;
   then the other shells.
5. Drives on the Mac and a phone: a Japanese and a Spanish page, always translate, a
   download cancelled and retried.

## The owner's choices

All decided 2026-12-06; the first four took the recommendation.

1. **One engine everywhere, or Android's own on a phone?** Decided: Bergamot on every
   platform, so a page translates the same way on each and nothing depends on Google or the
   phone's maker. ML Kit would bring Google's downloads, metrics and attribution;
   Android's own service is missing on many phones.
2. **Where the models come from:** decided: our own GitHub release, mirrored and signed,
   not straight from Mozilla's servers, which would save the workflow but depend on
   Mozilla's service staying where it is and tell it what each person downloads.
3. **Native or WebAssembly:** decided: native: it built for both
   platforms with small patches and is fast; WebAssembly would be several times slower
   without Firefox's own fast path.
4. **The offer:** decided: a quiet button and panel on the desktop and a card on the phone (ux agrees), not
   a bar over the page everywhere, as Chrome once had.
5. **Languages at the start:** **decided by the owner, 2026-12-05:** "i want chinese..
   indonasian and some other major languages too". So all of Firefox's languages, each
   downloaded only when asked. Mozilla's collection today has 57 languages both ways with
   English: among them Chinese (Simplified and Traditional), Indonesian, Spanish, Arabic,
   Portuguese, Russian, Japanese, Korean, French, German, Hindi, Bengali, Urdu, Tamil,
   Telugu, Marathi, Gujarati, Kannada, Malayalam, Vietnamese, Thai, Turkish, Persian, Malay,
   Tagalog and Ukrainian. A language both ways: Indonesian 28 MB (tiny models), Traditional
   Chinese 72 MB, Simplified Chinese 120 MB (its Chinese to English model is the larger
   "base", 84 MB; measured, it is as fast as German but
   uses 740 MB loaded, so a phone takes Mozilla's smaller Android model). Major languages Mozilla doesn't have:
   Swahili, Punjabi, Hausa, Amharic, Yoruba, Javanese and Burmese; those wait for Mozilla
   or another open model.
