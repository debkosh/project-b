// Languages by name, for whatever chooses one: the translate panels and Settings'
// Languages (docs/translate.md). Codes as core/translate names them: "ja", "zh-Hans", "en".

let names = null;

// languageName is a language's name in the person's own language: "Japanese" for "ja".
export function languageName(code) {
  if (!code) return '';
  try {
    names ??= new Intl.DisplayNames([navigator.language], { type: 'language' });
    return names.of(code) || code;
  } catch {
    return code;
  }
}

// languageChoices are the languages to choose from, by name, for a chooser: each {value,
// label}. A language chosen that the list lacks (the catalogue isn't in yet) is added, so
// the chooser shows what is chosen.
export function languageChoices(languages, ...chosen) {
  const list = [...(languages || [])];
  for (const c of chosen) if (c && !list.includes(c)) list.push(c);
  return list.map((value) => ({ value, label: languageName(value) })).sort((a, b) => a.label.localeCompare(b.label));
}
