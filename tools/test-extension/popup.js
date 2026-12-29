// Shows what the background script knows, and opens a tab through chrome.tabs.
//
// Keep this file over 1,024 characters, its comments counted: Chromium keeps no shorter script
// compiled (kMinimalCodeLengthForNonInlineScript, v8_code_cache.cc), and an extension's page that
// offers one was once ended for it, with its popup left empty. At 503 characters this one was
// never offered, so the checks of this popup passed (docs/fragility.md, 2026-12-29). A real
// extension's scripts are nearly all longer. drive_extensions checks that this one is kept, and
// fails if a shorter one ever takes its place.
chrome.runtime.sendMessage({ type: 'state' }).then((state) => {
  document.getElementById('pages').textContent = state.pages;
  for (const tab of state.tabs) {
    const item = document.createElement('li');
    item.textContent = tab.url;
    document.getElementById('tabs').append(item);
  }
});

document.getElementById('open').addEventListener('click', () => {
  chrome.tabs.create({ url: 'https://example.com/' });
});
