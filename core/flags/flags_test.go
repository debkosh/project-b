package flags

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Every row of registry.json holds together, and ids and switches are each used once.
func TestTheRegistry(t *testing.T) {
	ids, switches := map[string]bool{}, map[string]bool{}
	for _, f := range All {
		if ids[f.ID] || f.Switch != "" && switches[f.Switch] {
			t.Errorf("%s: id or switch used twice", f.ID)
		}
		ids[f.ID], switches[f.Switch] = true, true
	}
	for _, bad := range []string{
		`[{"id":"a","name":"A","description":"d","switch":"a","type":"bool"}]`,
		`[{"id":"a","name":"A","description":"d","switch":"a","type":"enum"}]`,
		`[{"id":"a","name":"A","description":"d","switch":"a","type":"string","choices":["x"]}]`,
		`[{"id":"a","name":"A","description":"d","switch":"a","type":"string","min":1}]`,
		`[{"id":"a","name":"A","description":"d","switch":"a","type":"number","pattern":"x"}]`,
		`[{"id":"a","name":"A","description":"d","switch":"a","type":"string","pattern":"("}]`,
		`[{"id":"a","name":"A","switch":"a","type":"boolean"}]`,
		`[{"id":"a","name":"A","description":"d","switch":"a","type":"boolean","defualt":"on"}]`,
		`[{"id":"a","name":"A","description":"d","type":"boolean"}]`,
		`[{"id":"a","name":"A","description":"d","switch":"a","type":"boolean","default":"off"}]`,
		`[{"id":"a","name":"A","description":"d","switch":"a","type":"number","max":5,"default":"6"}]`,
	} {
		if _, err := Parse([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

// Each type takes what it should, refuses the rest, and becomes its switch.
func TestTheTypes(t *testing.T) {
	rows, err := Parse([]byte(`[
		{"id":"b","name":"B","description":"d","switch":"b","type":"boolean"},
		{"id":"n","name":"N","description":"d","switch":"n","type":"number","min":1,"max":10},
		{"id":"e","name":"E","description":"d","switch":"e","type":"enum","choices":["low","high"]},
		{"id":"s","name":"S","description":"d","switch":"s","type":"string","pattern":"^[a-z]+$"},
		{"id":"ns","name":"NS","description":"d","switch":"ns","type":"numbers","min":0},
		{"id":"ss","name":"SS","description":"d","switch":"ss","type":"strings"}
	]`))
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct{ good, bad []string }{
		"b":  {[]string{"on"}, []string{"off", "true"}},
		"n":  {[]string{"1", "10"}, []string{"0", "11", "x", "1.5"}},
		"e":  {[]string{"low", "high"}, []string{"mid", "Low"}},
		"s":  {[]string{"abc"}, []string{"ABC", "a b"}},
		"ns": {[]string{"0", "1, 2,3"}, []string{"1,,2", "-1", "1,x"}},
		"ss": {[]string{"A", "A, B"}, []string{"A,", ",B"}},
	}
	for _, f := range rows {
		for _, v := range cases[f.ID].good {
			if _, ok := f.normal(v); !ok {
				t.Errorf("%s refused %q", f.ID, v)
			}
		}
		for _, v := range cases[f.ID].bad {
			if _, ok := f.normal(v); ok {
				t.Errorf("%s took %q", f.ID, v)
			}
		}
	}
	if v, _ := rows[4].normal(" 1, 2 ,3 "); v != "1,2,3" {
		t.Errorf("a list is saved as %q", v)
	}
	if rows[0].toSwitch("on") != "--b" || rows[1].toSwitch("5") != "--n=5" {
		t.Error("switches")
	}
}

func pending(m *Manager, id string) bool {
	for _, f := range m.View() {
		if f.ID == id {
			return f.Pending
		}
	}
	return false
}

func TestAChangeWaitsForTheNextLaunch(t *testing.T) {
	dir := turnedOff(t)
	m := New(dir)
	if len(m.Switches()) != 0 || pending(m, RemoteDebugging) {
		t.Fatalf("a new profile has flags: %v", m.Switches())
	}
	changes := 0
	m.OnChanged(func() { changes++ })
	m.Set(RemoteDebugging, "9333")
	m.Set(RemoteDebugging, "9333")
	if changes != 1 || !pending(m, RemoteDebugging) || pending(m, Features) || m.IsOn(RemoteDebugging) || len(m.Switches()) != 0 {
		t.Fatalf("changes %d, view %+v, switches %v", changes, m.View(), m.Switches())
	}
	m.Set(RemoteDebugging, "")
	if pending(m, RemoteDebugging) {
		t.Fatal("relaunch offered with nothing changed")
	}

	m.Set(RemoteDebugging, "9333")
	m.Set(Features, "Foo, Bar:x/y")
	m.Set(Features, "Foo, Bar")
	next := New(dir)
	want := []string{"--remote-debugging-port=9333", "--enable-features=Foo,Bar"}
	if !slices.Equal(next.Switches(), want) || !next.IsOn(RemoteDebugging) || pending(next, RemoteDebugging) {
		t.Fatalf("next launch: %v", next.Switches())
	}
}

// turnedOff is a new profile's folder with the Extensions flag, on by default, turned off,
// so the switches are the test's alone.
func turnedOff(t *testing.T) string {
	dir := t.TempDir()
	New(dir).Set(Extensions, "")
	return dir
}

func TestValuesThatCantBeUsedAreDropped(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	for _, v := range []string{"80", "port", "70000"} {
		m.Set(RemoteDebugging, v)
	}
	m.Set("nope", "on")
	if len(m.saved) != 0 {
		t.Fatalf("saved %v", m.saved)
	}
	os.WriteFile(filepath.Join(dir, "flags.json"), []byte(`{"extensions":"","remoteDebugging":"22","features":"A","nope":"on"}`), 0o600)
	if got := New(dir).Switches(); !slices.Equal(got, []string{"--enable-features=A"}) {
		t.Fatalf("switches %v", got)
	}
}

// Extensions are on until turned off: a new profile launches with them, one that turned them
// off keeps them off, and turned on again it is as new. A profile from when they were off by
// default, with nothing saved or "on", has them on.
func TestAFlagOnByDefaultCanBeTurnedOff(t *testing.T) {
	if !builds[Extensions] {
		if m := New(t.TempDir()); m.IsOn(Extensions) || len(m.Switches()) != 0 {
			t.Fatalf("on in a build without them: %v", m.Switches())
		}
		return
	}
	on := func(m *Manager) bool {
		return m.IsOn(Extensions) && slices.Contains(m.Switches(), "--pb-extensions") && !pending(m, Extensions)
	}
	dir := t.TempDir()
	m := New(dir)
	if !on(m) {
		t.Fatalf("off in a new profile: %v", m.Switches())
	}
	m.Set(Extensions, "")
	if !m.IsOn(Extensions) || !pending(m, Extensions) {
		t.Fatal("turned off, it waits for a relaunch")
	}
	m = New(dir)
	if m.IsOn(Extensions) || len(m.Switches()) != 0 || pending(m, Extensions) {
		t.Fatalf("on after it was turned off: %v", m.Switches())
	}
	// The command line still turns it on for one launch.
	m.Given(map[string]string{"pb-extensions": ""})
	if !m.IsOn(Extensions) {
		t.Fatal("off with its switch given")
	}
	m = New(dir)
	m.Set(Extensions, "on")
	if len(m.saved) != 0 || !on(New(dir)) {
		t.Fatalf("turned on again: saved %v", m.saved)
	}
	os.WriteFile(filepath.Join(dir, "flags.json"), []byte(`{"extensions":"on"}`), 0o600)
	if !on(New(dir)) {
		t.Fatal("off in a profile that had turned them on")
	}
}

// In a Stable extensions are off until they are turned on, and stay on then; in a Dev and in
// a build of our own they are on by default. A profile turned off in a Dev is off in a Stable.
func TestExtensionsAreOffByDefaultInAStable(t *testing.T) {
	was := slices.Clone(All)
	defer func() { All = was }()
	for _, c := range []struct {
		version, saved string
		on             bool
	}{
		{"", `{}`, true},
		{"0.3.18-dev.202612241324", `{}`, true},
		{"0.3.18-dev.202612241324", `{"extensions":""}`, false},
		{"0.3.18", `{}`, false},
		{"0.3.18", `{"extensions":""}`, false},
		{"0.3.18", `{"extensions":"on"}`, true},
	} {
		All = slices.Clone(was)
		ForVersion(c.version)
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "flags.json"), []byte(c.saved), 0o600)
		if got, want := New(dir).IsOn(Extensions), c.on && builds[Extensions]; got != want {
			t.Errorf("version %q with %s saved: on %v", c.version, c.saved, got)
		}
	}
	if !builds[Extensions] {
		return
	}
	All = slices.Clone(was)
	ForVersion("0.3.18")
	dir := t.TempDir()
	New(dir).Set(Extensions, "on")
	if m := New(dir); !m.IsOn(Extensions) || !slices.Contains(m.Switches(), "--pb-extensions") {
		t.Errorf("turned on in a Stable, they are off at the next launch: %v", m.Switches())
	}
}

func TestBuildFlagsNeedTheBuild(t *testing.T) {
	dir := t.TempDir()
	m := New(dir)
	var view FlagView
	for _, f := range m.View() {
		if f.ID == Extensions {
			view = f
		}
	}
	if view.Built != builds[Extensions] || (view.Value == "on") != builds[Extensions] {
		t.Fatalf("view %+v", view)
	}
	if builds[Extensions] && !slices.Contains(New(dir).Switches(), "--pb-extensions") {
		t.Fatal("no --pb-extensions")
	}
	// Only a build flag has a tagged file saying it is built.
	for id := range builds {
		if f, ok := byID(id); !ok || !f.Build {
			t.Errorf("%s is built but isn't a build flag", id)
		}
	}
}

// A flag's switch on the command line turns it on for Go too, as for content, over what is
// saved; a value the flag can't take, or a switch that is no flag's, does nothing.
func TestASwitchGivenAtLaunchWins(t *testing.T) {
	dir := t.TempDir()
	saved := New(dir)
	saved.Set(RemoteDebugging, "9222")
	m := New(dir)
	m.Given(map[string]string{"pb-show-welcome": "", "remote-debugging-port": "9333", "user-data-dir": "/x"})
	if !m.IsOn(ShowWelcome) || m.launched[RemoteDebugging] != "9333" || m.saved[RemoteDebugging] != "9222" {
		t.Fatalf("launched %v saved %v", m.launched, m.saved)
	}
	m = New(t.TempDir())
	m.Given(map[string]string{"pb-show-welcome": "yes", "remote-debugging-port": "80"})
	if m.IsOn(ShowWelcome) || m.IsOn(RemoteDebugging) {
		t.Fatalf("launched %v", m.launched)
	}
}
