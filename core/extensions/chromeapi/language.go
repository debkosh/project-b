//go:build extensions

package chromeapi

import "projectb/engine"

// SetLanguageOf is how the API learns a page's language, which the app detects on the device to
// offer a translation (core/app/translate.go). Set as the app starts.
func (a *API) SetLanguageOf(f func(engine.TabID) string) { a.languageOf = f }

// chromeLanguages are Chrome's names for the languages core/translate names in another way.
var chromeLanguages = map[string]string{"": "und", "zh-Hans": "zh-CN", "zh-Hant": "zh-TW", "nb": "no"}

func init() {
	// "und" is Chrome's word for a language that can't be told. It is ours for a page still
	// loading too, where Chrome's answer waits.
	functions["tabs.detectLanguage"] = func(a *API, c call) (any, error) {
		t, err := a.tabArg(c, 0)
		if err != nil {
			return nil, err
		}
		lang := a.languageOf(t.ID)
		if name, ok := chromeLanguages[lang]; ok {
			lang = name
		}
		return lang, nil
	}
}
