package app

import (
	"encoding/json"

	"projectb/engine"
	"projectb/licences"
	"projectb/settings"
)

// licencesSettingsPart answers Settings' Open source licences (docs/licences.md): the list when
// its page shows, a part's licence when its row opens, and its home in a tab beside Settings.
func (a *App) licencesSettingsPart() settings.Part {
	return settings.Part{
		// Few people open the page, so the snapshot has nothing.
		Snapshot: func(map[string]any) {},
		Handle: func(tab engine.TabID, t string, msg []byte) bool {
			var m struct {
				ID string `json:"id"`
			}
			json.Unmarshal(msg, &m)
			switch t {
			case "licences":
				a.Settings.SendTo(tab, map[string]any{"t": "licences", "licences": licences.All()})
			case "licence":
				a.Settings.SendTo(tab, map[string]any{"t": "licence", "id": m.ID, "text": licences.Text(m.ID)})
			case "openLicenceHome":
				u := licences.Home(m.ID)
				if t, ok := a.Tabs.Get(tab); ok && u != "" {
					a.Tabs.OpenFrom(tab, u, t.Workspace, true)
				}
			default:
				return false
			}
			return true
		},
	}
}
