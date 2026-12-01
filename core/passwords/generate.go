package passwords

import (
	"crypto/rand"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"projectb/forms"
)

// Generating passwords (docs/password-autofill.md, recommendation 7): only when the person
// asks, in several kinds to pick from, each from crypto/rand, narrowed by what the field
// says of itself: its maxlength and minlength, its pattern and its passwordrules. A kind the
// field's rules leave out isn't offered, and the length starts within them.

// The kinds, in the order the list shows them, and the tag each has there.
const (
	// KindLetters is letters and numbers.
	KindLetters = "letters"
	// KindSymbols is letters, numbers and symbols.
	KindSymbols = "symbols"
	// KindEasy is three groups of six with hyphens between, as typed by hand: lower case with
	// one capital and one number, without l, 1, I, 0 or O.
	KindEasy = "easy"
	// KindDigits is numbers only, offered only where the field asks for digits.
	KindDigits = "digits"
)

var kindTags = map[string]string{KindLetters: "abc 123", KindSymbols: "abc 123 #!", KindEasy: "easy", KindDigits: "123"}

// The lengths: where they start, and the range the person may move them in, which the
// field's rules narrow.
const (
	StartLength    = 20
	ShortestLength = 8
	LongestLength  = 64
)

const (
	lowers  = "abcdefghijklmnopqrstuvwxyz"
	uppers  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digits  = "0123456789"
	symbols = "!#$%&*+-.:;=?@^_~"
	// The easy kind's own, with no letter or number taken for another.
	easyLowers = "abcdefghijkmnopqrstuvwxyz"
	easyUppers = "ABCDEFGHJKLMNPQRSTUVWXYZ"
	easyDigits = "23456789"
	// passwordrules' special and ascii-printable, as its grammar names them.
	specials  = " !\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"
	printable = lowers + uppers + digits + specials
)

// Generated is one password of a kind, for the list to show beside its tag.
type Generated struct {
	Kind     string `json:"kind"`
	Tag      string `json:"tag"`
	Password string `json:"password"`
}

// GeneratedSet is the passwords made at one length, one of each kind the field allows, with
// the range of lengths the field allows.
type GeneratedSet struct {
	Length int         `json:"length"`
	Min    int         `json:"min"`
	Max    int         `json:"max"`
	Kinds  []Generated `json:"kinds"`
}

// fieldRules is what a field says a password for it must be.
type fieldRules struct {
	min, max int
	// required is each set a password must have one of; allowed, when not "", every
	// character it may hold.
	required []string
	allowed  string
	// consecutive is the most of one character in a row, 0 for any.
	consecutive int
	pattern     *regexp.Regexp
	// numeric is the field asking for digits.
	numeric bool
}

// rulesOf reads a field's rules: maxlength and minlength, its pattern where Go's regexp reads
// it (one it can't is left out), and the part of passwordrules a password needs: required,
// allowed, minlength, maxlength and max-consecutive.
func rulesOf(f forms.Field) fieldRules {
	r := fieldRules{min: ShortestLength, max: LongestLength}
	narrow := func(lo, hi int) {
		if lo > 0 && lo > r.min {
			r.min = lo
		}
		if hi > 0 && hi < r.max {
			r.max = hi
		}
	}
	narrow(f.MinLength, f.MaxLength)
	if f.Pattern != "" {
		if re, err := regexp.Compile(`^(?:` + f.Pattern + `)$`); err == nil {
			r.pattern = re
			// A pattern of digits alone sets the length too, as \d{6} does.
			if m := digitsOnly.FindStringSubmatch(f.Pattern); m != nil {
				r.numeric = true
				lo, _ := strconv.Atoi(m[1])
				hi, _ := strconv.Atoi(m[2])
				if m[1] != "" && !strings.Contains(m[0], ",") {
					hi = lo
				}
				narrow(lo, hi)
			}
		}
	}
	allDigits := true
	for _, part := range strings.Split(f.PasswordRules, ";") {
		name, value, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "required":
			set := classes(value)
			r.required = append(r.required, set)
			r.allowed += set
			allDigits = allDigits && strings.Trim(set, digits) == ""
		case "allowed":
			set := classes(value)
			r.allowed += set
			allDigits = allDigits && strings.Trim(set, digits) == ""
		case "minlength":
			n, _ := strconv.Atoi(value)
			narrow(n, 0)
		case "maxlength":
			n, _ := strconv.Atoi(value)
			narrow(0, n)
		case "max-consecutive":
			r.consecutive, _ = strconv.Atoi(value)
		}
	}
	if r.allowed != "" && allDigits {
		r.numeric = true
	}
	if strings.EqualFold(f.InputMode, "numeric") {
		r.numeric = true
	}
	// Rules that ask for less than the shortest the list goes to set the range themselves,
	// as a code of six digits does.
	if r.min > r.max {
		r.min = r.max
	}
	if r.max < 1 {
		r.min, r.max = 1, 1
	}
	return r
}

// digitsOnly is a pattern of digits alone, as \d{6} or [0-9]+, with the least and the most
// of them its braces say.
var digitsOnly = regexp.MustCompile(`^\^?(?:\\d|\[0-9\])(?:\{(\d+)(?:,(\d*))?\}|[*+])?\$?$`)

// classes is the characters a passwordrules value names: upper, lower, digit, special,
// ascii-printable and unicode, which is taken as ascii-printable, and [characters].
func classes(value string) string {
	var out strings.Builder
	for value = strings.TrimSpace(value); value != ""; value = strings.TrimSpace(value) {
		if value[0] == '[' {
			// A ] right after the [ is one of the characters.
			end := strings.IndexByte(value[2:], ']')
			if end < 0 {
				return out.String()
			}
			out.WriteString(value[1 : end+2])
			value = strings.TrimPrefix(value[end+3:], ",")
			continue
		}
		name, rest, _ := strings.Cut(value, ",")
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "upper":
			out.WriteString(uppers)
		case "lower":
			out.WriteString(lowers)
		case "digit":
			out.WriteString(digits)
		case "special":
			out.WriteString(specials)
		case "ascii-printable", "unicode":
			out.WriteString(printable)
		}
		value = rest
	}
	return out.String()
}

// keep is the characters of set the rules allow.
func (r fieldRules) keep(set string) string {
	if r.allowed == "" {
		return set
	}
	var out strings.Builder
	for _, c := range set {
		if strings.ContainsRune(r.allowed, c) {
			out.WriteRune(c)
		}
	}
	return out.String()
}

// fits is whether a password meets the rules: only characters they allow, one of each set
// they require, no character more times in a row than they let, and their pattern.
func (r fieldRules) fits(password string) bool {
	if r.allowed != "" && strings.Trim(password, r.allowed) != "" {
		return false
	}
	for _, set := range r.required {
		if !strings.ContainsAny(password, set) {
			return false
		}
	}
	if r.consecutive > 0 {
		run := 0
		for i := range password {
			if i > 0 && password[i] == password[i-1] {
				run++
			} else {
				run = 1
			}
			if run > r.consecutive {
				return false
			}
		}
	}
	return r.pattern == nil || r.pattern.MatchString(password)
}

// tries is how many passwords a kind makes before the rules are taken to leave it out.
const tries = 200

// GenerateFor makes a password of each kind the field allows, at length, or at the length
// the list starts at for 0, within what the field allows.
func GenerateFor(f forms.Field, length int) GeneratedSet {
	return generate(rulesOf(f), length)
}

func generate(r fieldRules, length int) GeneratedSet {
	if length == 0 {
		length = StartLength
	}
	length = min(max(length, r.min), r.max)
	set := GeneratedSet{Length: length, Min: r.min, Max: r.max, Kinds: []Generated{}}
	kinds := []string{KindLetters, KindSymbols, KindEasy}
	if r.numeric {
		kinds = append(kinds, KindDigits)
	}
	for _, kind := range kinds {
		if password, ok := r.make(kind, length); ok {
			set.Kinds = append(set.Kinds, Generated{Kind: kind, Tag: kindTags[kind], Password: password})
		}
	}
	return set
}

// make is a password of kind at length that fits the rules, false when none comes.
func (r fieldRules) make(kind string, length int) (string, bool) {
	for range tries {
		var password string
		var ok bool
		switch kind {
		case KindLetters:
			password, ok = r.mixed(length, lowers, uppers, digits)
		case KindSymbols:
			password, ok = r.mixed(length, lowers, uppers, digits, symbols)
		case KindDigits:
			password, ok = r.mixed(length, digits)
		case KindEasy:
			password, ok = easy(length), true
		}
		if !ok {
			return "", false
		}
		if r.fits(password) {
			return password, true
		}
	}
	return "", false
}

// mixed is length characters from the sets the rules allow of each class, with at least
// one of every class: false when the rules allow none of one, or the length is shorter than
// the classes.
func (r fieldRules) mixed(length int, sets ...string) (string, bool) {
	all := ""
	for i, set := range sets {
		sets[i] = r.keep(set)
		if sets[i] == "" || length < len(sets) {
			return "", false
		}
		all += sets[i]
	}
	for {
		b := make([]byte, length)
		for i := range b {
			b[i] = one(all)
		}
		password := string(b)
		every := true
		for _, set := range sets {
			every = every && strings.ContainsAny(password, set)
		}
		if every {
			return password, true
		}
	}
}

// easy is groups of six lower-case letters with a hyphen after each, one of them a capital
// and one a number, as kemvor-Tafxi7-wubnyq. A hyphen never ends it.
func easy(length int) string {
	b := make([]byte, length)
	var letters []int
	for i := range b {
		if i%7 == 6 && i != length-1 {
			b[i] = '-'
			continue
		}
		b[i] = one(easyLowers)
		letters = append(letters, i)
	}
	if len(letters) >= 2 {
		at := int(below(len(letters)))
		b[letters[at]] = one(easyUppers)
		letters = append(letters[:at], letters[at+1:]...)
		b[letters[below(len(letters))]] = one(easyDigits)
	}
	return string(b)
}

// one is a character of set, from crypto/rand.
func one(set string) byte { return set[below(len(set))] }

// below is a number from 0 to n-1, from crypto/rand, which never fails.
func below(n int) int64 {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic(err)
	}
	return v.Int64()
}

// OnGenerated has the Filler tell each set of passwords generated for an offer, for the
// shell of the offer's tab alone. Set once, before any message.
func (f *Filler) OnGenerated(generated func(offer int64, tab string, set *GeneratedSet)) {
	f.generated = generated
}

// Generate makes passwords for an offer that offers Generate password, at length, or for 0
// at the length the last set had, or the one the list starts at: one of each kind the
// field's rules allow. The list shows them in its place, the first current; the set
// replaces the one before, and only its passwords can be picked.
func (f *Filler) Generate(offer int64, length int) error {
	f.mu.Lock()
	o := f.open
	if o == nil || o.offer.ID != offer || !o.offer.Generate {
		f.mu.Unlock()
		return ErrNoOffer
	}
	if length == 0 && o.set != nil {
		length = o.set.Length
	}
	set := GenerateFor(o.field, length)
	o.set = &set
	o.offer.Generating, o.offer.At = true, 0
	if len(set.Kinds) == 0 {
		o.offer.At = -1
	}
	now := o.offer
	f.mu.Unlock()
	// The passwords first, so the shell has them as the offer says it shows them.
	if f.generated != nil {
		f.generated(offer, now.Tab, &set)
	}
	f.offered(&now)
	return nil
}

// Back takes the list back from the passwords generated to the logins and Generate
// password, as Escape does. What was generated is forgotten.
func (f *Filler) Back(offer int64) {
	f.mu.Lock()
	o := f.open
	if o == nil || o.offer.ID != offer || !o.offer.Generating {
		f.mu.Unlock()
		return
	}
	o.set = nil
	o.offer.Generating, o.offer.At = false, -1
	now := o.offer
	f.mu.Unlock()
	f.offered(&now)
}

// PickGenerated fills the password of a kind the offer's set holds into the field pressed,
// and the form's field for the new password and its confirm field. A new login is saved at
// once, before the form is sent, so a sign-up that fails or a tab that closes never loses
// it; a login the site has already keeps its password until the form goes through
// (saveMade). The shell names the kind; the password is the one Go made. Not on the main
// thread.
func (f *Filler) PickGenerated(offer int64, kind string) error {
	f.mu.Lock()
	o := f.open
	if o == nil || o.offer.ID != offer || !o.offer.Generating {
		f.mu.Unlock()
		return ErrNoOffer
	}
	password := ""
	for _, g := range o.set.Kinds {
		if g.Kind == kind {
			password = g.Password
		}
	}
	f.mu.Unlock()
	if password == "" {
		return ErrNone
	}
	fill := forms.Fill{Values: map[string]string{o.ref: password}}
	for _, ref := range []string{o.found.New, o.found.Confirm} {
		if ref != "" {
			fill.Values[ref] = password
		}
	}
	f.close(func(now *showing) bool { return now.offer.ID == offer })
	if !f.carry(o.stamp, "fill", fill) {
		return ErrNoOffer
	}
	return f.saveMade(o, password)
}

// saveMade keeps a generated password just filled. A login the site hasn't yet is added at
// once: under the username the tab sent alone on the site a moment before, when it did, or
// with none until the form is sent with one (wentThrough). A password for a login the site
// has already, under that username, or on a form that changes or resets one, is only noted:
// saved now, a change the site then refused would leave no password that works. Once the
// form goes through, wentThrough gives that login the password without asking, as it was
// made here and picked by the person.
func (f *Filler) saveMade(o *showing, password string) error {
	tab, origin := o.stamp.Tab, o.stamp.Origin
	_, _, site := siteOf(origin)
	username := ""
	f.mu.Lock()
	if t, ok := f.usernames[tab+"\x00"+site]; ok && time.Since(t.at) < usernameFor {
		username = t.value
	}
	f.mu.Unlock()
	note := func(made madeLogin) {
		f.mu.Lock()
		f.made[tab] = made
		f.mu.Unlock()
	}
	if o.found.Kind == forms.Change || o.found.Kind == forms.Reset {
		note(madeLogin{username: username, password: password})
		return nil
	}
	if username != "" {
		id, err := f.m.loginFor(origin, username)
		if err != nil {
			return err
		}
		if id != "" {
			note(madeLogin{update: id, username: username, password: password})
			return nil
		}
	}
	id, err := f.m.Add(origin, username, password)
	if err != nil {
		return err
	}
	note(madeLogin{id: id, username: username, password: password})
	return nil
}
