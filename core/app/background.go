package app

import (
	"encoding/json"
	"reflect"
	"time"

	"projectb/background"
	"projectb/engine"
	"projectb/settings"
	"projectb/shell"
	"projectb/timeline"
)

// backgroundShellPart draws the picture behind the new tab for the shell that asks, off the
// main thread, and what its panel offers (docs/wallpapers.md). Each ask has an id its answer
// carries, and either the person's choice or one of its own, tried before it is kept.
func (a *App) backgroundShellPart(e engine.Engine) shell.Part {
	drawer := &background.Drawer{}
	return shell.Part{
		Snapshot: func(map[string]any) {},
		Handle: func(w engine.WindowID, t string, msg []byte) bool {
			if t != "background" && t != "backgroundChoices" && t != "backgroundMoves" {
				return false
			}
			c := struct {
				ID     int64              `json:"id"`
				W      int                `json:"w"`
				H      int                `json:"h"`
				Dark   bool               `json:"dark"`
				Show   string             `json:"show"`
				Round  int                `json:"round"`
				From   float64            `json:"from"`
				Behind float64            `json:"behind"`
				Choice *background.Choice `json:"choice"`
			}{}
			if err := json.Unmarshal(msg, &c); err != nil {
				timeline.Warnf("background: %v", err)
				return true
			}
			choice := a.Prefs.Background()
			if c.Choice != nil {
				choice = c.Choice.Clean()
			}
			now := time.Now()
			tried := !reflect.DeepEqual(choice, a.Prefs.Background())
			go func() {
				answer := map[string]any{"t": t, "id": c.ID}
				var err error
				ask := background.Ask{Choice: choice, W: c.W, H: c.H, Dark: c.Dark, Show: c.Show, Behind: c.Behind}
				switch t {
				case "background":
					var p background.Drawn
					p, err = drawer.Picture(ask, now)
					answer["src"], answer["foot"] = p.Src, p.Foot
					answer["layer"] = choice.Layer(c.Dark)
				case "backgroundMoves":
					answer["seconds"] = background.PlaySeconds
					if a.System.SavingPower() {
						ask.Choice.Moving = false
					}
					answer["moves"], err = background.Moves(ask, c.From, now)
				default:
					answer["saving"] = a.System.SavingPower()
					answer["scenes"], answer["sets"], err = background.Choices(choice, c.Dark, c.Round, c.W, c.H)
				}
				if err != nil {
					timeline.Warnf("%v", err)
				}
				if t == "background" && !tried {
					timeline.Infof("background: %s, %d × %d in %d ms", choice.Scene, c.W, c.H, time.Since(now).Milliseconds())
				}
				e.Post(func() { a.Shell.SendTo(w, answer) })
			}()
			return true
		},
	}
}

// backgroundSettingsPart is Settings' Background: a new tab in the page's window, whose shell
// opens the panel over it.
func (a *App) backgroundSettingsPart() settings.Part {
	return settings.Part{
		Snapshot: func(map[string]any) {},
		Handle: func(tab engine.TabID, t string, _ []byte) bool {
			if t != "chooseBackground" {
				return false
			}
			w := a.Tabs.WindowOf(tab)
			a.Tabs.Create(w)
			a.Shell.SendTo(w, map[string]any{"t": "chooseBackground"})
			return true
		},
	}
}
