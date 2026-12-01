package passwords

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/debkosh/project-b/browserdata"

	"projectb/forms"
)

// kindsOf is a set's kinds, in order.
func kindsOf(set GeneratedSet) string {
	out := []string{}
	for _, g := range set.Kinds {
		out = append(out, g.Kind)
	}
	return strings.Join(out, ",")
}

func password(set GeneratedSet, kind string) string {
	for _, g := range set.Kinds {
		if g.Kind == kind {
			return g.Password
		}
	}
	return ""
}

// A field that says nothing of itself gets letters and numbers, with symbols, and easy, at
// 20 to start and from 8 to 64, each with one of every class its kind names; easy is groups
// of six with no letter or number taken for another; and no two sets are the same.
func TestGeneratedKindsAndTheirClasses(t *testing.T) {
	seen := map[string]bool{}
	for range 50 {
		set := GenerateFor(forms.Field{Type: "password"}, 0)
		if kindsOf(set) != "letters,symbols,easy" || set.Length != 20 || set.Min != 8 || set.Max != 64 {
			t.Fatalf("the set: %+v", set)
		}
		for _, g := range set.Kinds {
			if len(g.Password) != 20 || g.Tag != kindTags[g.Kind] || seen[g.Password] {
				t.Fatalf("%s: %q, tag %q", g.Kind, g.Password, g.Tag)
			}
			seen[g.Password] = true
		}
		letters, symbols, easy := password(set, KindLetters), password(set, KindSymbols), password(set, KindEasy)
		has := func(p, set string) bool { return strings.ContainsAny(p, set) }
		if !has(letters, lowers) || !has(letters, uppers) || !has(letters, digits) || strings.Trim(letters, lowers+uppers+digits) != "" {
			t.Fatalf("letters and numbers: %q", letters)
		}
		if !has(symbols, lowers) || !has(symbols, uppers) || !has(symbols, digits) || !has(symbols, symbols) {
			t.Fatalf("with symbols: %q", symbols)
		}
		groups := strings.Split(easy, "-")
		if len(groups) != 3 || len(groups[0]) != 6 || len(groups[1]) != 6 || len(groups[2]) != 6 ||
			strings.ContainsAny(easy, "l1I0O") || !has(easy, easyUppers) || !has(easy, easyDigits) || !has(easy, easyLowers) {
			t.Fatalf("easy: %q", easy)
		}
	}
}

// The length moves from 8 to 64 and no further; a field's maxlength and minlength narrow it,
// and the length starts within them.
func TestGeneratedLengths(t *testing.T) {
	for _, c := range []struct {
		field          forms.Field
		ask            int
		length, lo, hi int
	}{
		{forms.Field{}, 8, 8, 8, 64},
		{forms.Field{}, 64, 64, 8, 64},
		{forms.Field{}, 3, 8, 8, 64},
		{forms.Field{}, 99, 64, 8, 64},
		{forms.Field{MaxLength: 16}, 0, 16, 8, 16},
		{forms.Field{MinLength: 24}, 0, 24, 24, 64},
		{forms.Field{MinLength: 10, MaxLength: 12}, 0, 12, 10, 12},
		{forms.Field{PasswordRules: "minlength: 12; maxlength: 14;"}, 0, 14, 12, 14},
	} {
		set := GenerateFor(c.field, c.ask)
		if set.Length != c.length || set.Min != c.lo || set.Max != c.hi {
			t.Fatalf("%+v at %d: %d from %d to %d", c.field, c.ask, set.Length, set.Min, set.Max)
		}
		for _, g := range set.Kinds {
			if len(g.Password) != c.length {
				t.Fatalf("%+v: %s is %q", c.field, g.Kind, g.Password)
			}
		}
	}
}

// What a field's rules say narrows the kinds: passwordrules' required and allowed and
// max-consecutive, and its pattern; a field that asks for digits, by inputmode, pattern or
// passwordrules, gets numbers only as well, at the length its rules set; a kind the rules
// leave out isn't made.
func TestGeneratedNarrowedByTheFieldsRules(t *testing.T) {
	for _, c := range []struct {
		name  string
		field forms.Field
		kinds string
		fits  func(string) bool
	}{
		{"no symbols allowed", forms.Field{PasswordRules: "required: lower; required: upper; required: digit"}, "letters",
			func(p string) bool { return strings.Trim(p, lowers+uppers+digits) == "" }},
		{"a hyphen the only symbol allowed", forms.Field{PasswordRules: "required: lower; required: upper; required: digit; allowed: [-]"}, "letters,symbols,easy",
			func(p string) bool { return strings.Trim(p, lowers+uppers+digits+"-") == "" }},
		{"a symbol of its own required", forms.Field{PasswordRules: "required: lower, upper; required: digit; required: [!@];"}, "symbols",
			func(p string) bool {
				return strings.ContainsAny(p, "!@") && strings.Trim(p, lowers+uppers+digits+"!@") == ""
			}},
		{"no two alike in a row", forms.Field{PasswordRules: "max-consecutive: 1"}, "letters,symbols,easy",
			func(p string) bool {
				for i := 1; i < len(p); i++ {
					if p[i] == p[i-1] {
						return false
					}
				}
				return true
			}},
		{"a pattern of letters and numbers", forms.Field{Pattern: "[A-Za-z0-9]+"}, "letters",
			func(p string) bool { return strings.Trim(p, lowers+uppers+digits) == "" }},
		{"digits by pattern", forms.Field{Pattern: `\d{6}`}, "digits",
			func(p string) bool { return len(p) == 6 && strings.Trim(p, digits) == "" }},
		{"digits by inputmode", forms.Field{InputMode: "numeric", MaxLength: 6}, "letters,symbols,easy,digits",
			func(p string) bool { return len(p) == 6 }},
		{"digits by passwordrules", forms.Field{PasswordRules: "required: digit; minlength: 4; maxlength: 4"}, "digits",
			func(p string) bool { return len(p) == 4 && strings.Trim(p, digits) == "" }},
		{"a pattern Go can't read is left out", forms.Field{Pattern: `(?<=a)b`}, "letters,symbols,easy",
			func(string) bool { return true }},
	} {
		for range 20 {
			set := GenerateFor(c.field, 0)
			if kindsOf(set) != c.kinds {
				t.Fatalf("%s: kinds %s, want %s", c.name, kindsOf(set), c.kinds)
			}
			for _, g := range set.Kinds {
				if !c.fits(g.Password) {
					t.Fatalf("%s: %s made %q", c.name, g.Kind, g.Password)
				}
			}
		}
	}
	if set := GenerateFor(forms.Field{PasswordRules: "required: [é]"}, 0); len(set.Kinds) != 0 {
		t.Fatalf("rules nothing fits made %+v", set)
	}
}

var signUp = forms.Fields{Fields: []forms.Field{
	{Ref: "e", Form: "F1", Tag: "input", Type: "email", Name: "email", Guess: "email", Visible: true, Focusable: true, Empty: true},
	{Ref: "n", Form: "F1", Tag: "input", Type: "password", Name: "new", Guess: "password.new", MaxLength: 30, Visible: true, Focusable: true, Empty: true},
	{Ref: "c", Form: "F1", Tag: "input", Type: "password", Name: "confirm", Guess: "password.new", Visible: true, Focusable: true, Empty: true},
}}

// Generate password is offered at a field for a new password, with no saved login listed
// there, and not at a sign-in's; Generate makes the field's kinds, told apart from the
// offer, which says it shows them; the arrows go round them and Escape goes back; a pick of
// a kind fills the field and its confirm field with the password Go made, never one the
// shell names, and saves it at once; and the sign-up, sent, offers nothing more to save and
// gives the login its username.
func TestGeneratingAtASignUp(t *testing.T) {
	old := Settle
	Settle = 30 * time.Millisecond
	t.Cleanup(func() { Settle = old })
	x := newFilling(t, browserdata.Login{Origin: "https://shop.example", Username: "asha", Password: "correct horse"})
	var sets []*GeneratedSet
	x.f.OnGenerated(func(offer int64, tab string, set *GeneratedSet) { sets = append(sets, set) })
	var saves []*SaveOffer
	x.f.OnSave(func(o *SaveOffer) { saves = append(saves, o) })

	x.tell(shop, "fields", login)
	x.tell(shop, "pressed", forms.Pressed{Ref: "f2"})
	if o := x.last(); o == nil || o.Generate {
		t.Fatalf("a sign-in's password offered Generate: %+v", o)
	}
	at := shop
	at.Document = "d2"
	x.tell(at, "fields", signUp)
	x.tell(at, "pressed", forms.Pressed{Ref: "n"})
	o := x.last()
	if o == nil || !o.Generate || o.Generating || len(o.Logins) != 0 || o.Field != forms.NewPassword {
		t.Fatalf("the offer at a new password: %+v", o)
	}
	if err := x.f.Generate(o.ID, 0); err != nil {
		t.Fatal(err)
	}
	if len(sets) != 1 || kindsOf(*sets[0]) != "letters,symbols,easy" || sets[0].Max != 30 || !x.last().Generating || x.last().At != 0 {
		t.Fatalf("generated %+v, the offer %+v", sets, x.last())
	}
	if b, _ := json.Marshal(x.last()); strings.Contains(string(b), sets[0].Kinds[0].Password) {
		t.Fatalf("the offer holds a generated password: %s", b)
	}
	// Longer makes a new set at its length; the keys go round it; Escape goes back.
	x.f.Generate(o.ID, 24)
	if len(sets) != 2 || sets[1].Length != 24 || sets[1].Kinds[0].Password == sets[0].Kinds[0].Password {
		t.Fatalf("the second set: %+v", sets[1])
	}
	x.tell(at, "key", forms.Key{Ref: "n", Key: "ArrowUp"})
	if x.last().At != 2 {
		t.Fatalf("ArrowUp from the first kind: %d", x.last().At)
	}
	x.tell(at, "key", forms.Key{Ref: "n", Key: "Escape"})
	if l := x.last(); l == nil || l.Generating || !l.Generate || l.At != -1 {
		t.Fatalf("after Escape: %+v", l)
	}
	if err := x.f.PickGenerated(o.ID, KindLetters); !errors.Is(err, ErrNoOffer) {
		t.Fatalf("a pick after going back: %v", err)
	}
	// Enter on the Generate row opens it, from the keys alone.
	x.tell(at, "key", forms.Key{Ref: "n", Key: "ArrowDown"})
	x.tell(at, "key", forms.Key{Ref: "n", Key: "Enter"})
	if !x.last().Generating || len(sets) != 3 {
		t.Fatalf("Enter on Generate password: %+v", x.last())
	}
	if err := x.f.PickGenerated(o.ID, "mine"); !errors.Is(err, ErrNone) || len(x.of("fill")) != 0 {
		t.Fatalf("a kind Go didn't make: %v, %v", err, x.of("fill"))
	}
	made := password(*sets[2], KindEasy)
	if err := x.f.PickGenerated(o.ID, KindEasy); err != nil {
		t.Fatal(err)
	}
	fills := x.of("fill")
	want, _ := json.Marshal(forms.Fill{Values: map[string]string{"n": made, "c": made}})
	if len(fills) != 1 || fills[0].payload != string(want) || fills[0].to != at || x.last() != nil {
		t.Fatalf("the fill: %+v, the offer %+v", fills, x.last())
	}
	saved := func() string {
		t.Helper()
		out := ""
		all, _ := x.m.List()
		for _, l := range all {
			p, err := x.m.Password(Checked(context.Background()), l.ID)
			if err != nil {
				t.Fatal(err)
			}
			out += l.Username + ":" + p + "|"
		}
		return out
	}
	if got := saved(); got != ":"+made+"|asha:correct horse|" {
		t.Fatalf("saved at once: %s", got)
	}
	// The sign-up sent, and gone through: nothing to save, and the login has its name.
	x.tell(at, "submitted", forms.Sent{Form: "F1", Values: map[string]string{"e": "alex@example.org", "n": made, "c": made}})
	x.f.Navigated("7", "https://shop.example/welcome")
	x.f.Loaded("7")
	time.Sleep(6 * Settle)
	if len(saves) != 0 {
		t.Fatalf("the generated password's sign-up offered %+v", saves[0])
	}
	if got := saved(); got != "alex@example.org:"+made+"|asha:correct horse|" {
		t.Fatalf("after the sign-up was sent: %s", got)
	}
}

// A generated password for a login the site has already, on a form that changes it, changes
// nothing at the pick: the login keeps the password that works until the site takes the new
// one. Once the form goes through, the login has the new one, with no offer to ask; a change
// that never goes through, its tab closed, leaves the old one.
func TestAGeneratedPasswordForASavedLoginWaitsForItsForm(t *testing.T) {
	old := Settle
	Settle = 30 * time.Millisecond
	t.Cleanup(func() { Settle = old })
	x := newFilling(t, browserdata.Login{Origin: "https://shop.example", Username: "asha", Password: "correct horse"})
	x.f.OnGenerated(func(int64, string, *GeneratedSet) {})
	var saves []*SaveOffer
	x.f.OnSave(func(o *SaveOffer) { saves = append(saves, o) })
	change := forms.Fields{Fields: []forms.Field{
		{Ref: "o", Form: "F1", Tag: "input", Type: "password", Name: "old", Guess: "password.current", Visible: true, Focusable: true, Empty: true},
		{Ref: "n", Form: "F1", Tag: "input", Type: "password", Name: "new", Guess: "password.new", Visible: true, Focusable: true, Empty: true},
		{Ref: "c", Form: "F1", Tag: "input", Type: "password", Name: "confirm", Guess: "password.new", Visible: true, Focusable: true, Empty: true},
	}}
	saved := func() string {
		t.Helper()
		out := ""
		all, _ := x.m.List()
		for _, l := range all {
			p, err := x.m.Password(Checked(context.Background()), l.ID)
			if err != nil {
				t.Fatal(err)
			}
			out += l.Username + ":" + p + "|"
		}
		return out
	}
	picked := func(tab, doc string) (forms.Stamp, string) {
		t.Helper()
		at := shop
		at.Tab, at.Document = tab, doc
		x.tell(at, "fields", change)
		x.tell(at, "pressed", forms.Pressed{Ref: "n"})
		o := x.last()
		if o == nil || !o.Generate {
			t.Fatalf("the offer at a change's new password: %+v", o)
		}
		var set *GeneratedSet
		x.f.OnGenerated(func(_ int64, _ string, s *GeneratedSet) { set = s })
		x.f.Generate(o.ID, 0)
		if err := x.f.PickGenerated(o.ID, KindLetters); err != nil {
			t.Fatal(err)
		}
		return at, password(*set, KindLetters)
	}

	at, made := picked("7", "d1")
	if got := saved(); got != "asha:correct horse|" || len(x.of("fill")) != 1 {
		t.Fatalf("at the pick: %s, %d fills", got, len(x.of("fill")))
	}
	x.tell(at, "submitted", forms.Sent{Form: "F1", Values: map[string]string{"o": "correct horse", "n": made, "c": made}})
	x.f.Navigated("7", "https://shop.example/done")
	x.f.Loaded("7")
	time.Sleep(6 * Settle)
	if got := saved(); got != "asha:"+made+"|" || len(saves) != 0 {
		t.Fatalf("after the change went through: %s, offers %+v", got, saves)
	}

	// Another change, picked and never sent: its tab closes.
	_, again := picked("8", "d2")
	x.f.Left("8", "")
	time.Sleep(6 * Settle)
	if got := saved(); got != "asha:"+made+"|" || again == made || len(saves) != 0 {
		t.Fatalf("after a change that never went through: %s", got)
	}
}
