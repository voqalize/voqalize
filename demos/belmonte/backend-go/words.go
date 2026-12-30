package belmonte

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/voqalize/voqalize-go/stage"

	"github.com/voqalize/voqalize/go/brainkit/kit"

	"github.com/voqalize/voqalize/demos/belmonte/backend-go/hotel"
	"github.com/voqalize/voqalize/demos/belmonte/backend-go/spoken"
)

// The model passes on what the guest said. These functions find what in the hotel it
// means, by words that give it away and then by likeness to a name.
//
// Known bugs, kept as in Python: the words are looked for inside others too, so a lost
// jacket, which has "ac" in it, goes to maintenance. And some names cannot be found: "the
// spa" is no place, "a glass of Pinot Noir" no drink and "the courier" no visitor.

// fold makes "Late-Night" and "late_night" the same words.
func fold(s string) string {
	s = strings.NewReplacer("-", " ", "_", " ").Replace(kit.Lower(s))
	return strings.Join(kit.Fields(s), " ")
}

// anyIn says whether one of the words is in s.
func anyIn(s string, words ...string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(s, w) })
}

// firstWord and lastWord are of a folded name.
func firstWord(name string) string { return kit.Fields(fold(name))[0] }

func lastWord(name string) string {
	words := kit.Fields(fold(name))
	return words[len(words)-1]
}

// clues are the words that give away each of a few things. The first that fits counts.
type clues []struct {
	id    string
	words []string
}

// find is the id that s has a word of, or "".
func (c clues) find(s string) string {
	for _, clue := range c {
		if anyIn(s, clue.words...) {
			return clue.id
		}
	}
	return ""
}

func (c clues) has(id string) bool {
	for _, clue := range c {
		if clue.id == id {
			return true
		}
	}
	return false
}

// like is the first of items whose name is the one that said is most like, or nil.
func like[T any](said string, items []*T, name func(*T) string) *T {
	label, ok := stage.MatchLabel(said, hotel.Names(items, name))
	if !ok {
		return nil
	}
	return items[slices.IndexFunc(items, func(item *T) bool { return name(item) == label })]
}

// pointers are to each of items.
func pointers[T any](items []T) []*T {
	out := make([]*T, len(items))
	for i := range items {
		out[i] = &items[i]
	}
	return out
}

// list is "a, b and c", or with "or".
func list(names []string, word string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " " + word + " " + names[last]
}

var topics = clues{
	{"pets", []string{"pet", "dog", "cat", "animal"}},
	{"smoking", []string{"smok", "vap", "cigar", "cannabis"}},
	{"pools", []string{"pool", "swim", "cabana", "lifeguard"}},
	{"wifi", []string{"wifi", "wi fi", "internet", "password", "network"}},
	{"parking", []string{"park", "valet", "car", "ev ", "charger"}},
	{"quiet", []string{"quiet", "noise", "loud", "music"}},
	{"checkin", []string{"check in", "checkin", "check out", "checkout", "late check", "early check"}},
	{"house_rules", []string{"rule", "visitor", "party", "parties", "guests allowed", "balcony"}},
	{"accessibility", []string{"access", "wheelchair", "roll in", "hearing", "disab", "mobility"}},
	{"dining_hours", []string{"restaurant", "bar", "breakfast", "dinner", "tidewater", "compass", "dining", "room service"}},
	{"fitness", []string{"gym", "fitness", "workout", "spa hours", "steam"}},
	{"contact", []string{"contact", "phone", "call", "address", "front desk", "number"}},
}

// topicOf is the section of the hotel's information that they ask about, or nil.
func topicOf(said string) *hotel.Section {
	byID := func(id string) *hotel.Section {
		return hotel.Find(hotel.Data.Info, func(s *hotel.Section) bool { return s.ID == id })
	}
	if s := byID(said); s != nil {
		return s
	}
	if id := topics.find(" " + fold(said) + " "); id != "" {
		return byID(id)
	}
	return like(said, pointers(hotel.Data.Info), func(s *hotel.Section) string { return s.Title })
}

func outletOf(said string) hotel.Outlet {
	if anyIn(fold(said), "bar", "drink", "wine", "beer", "cocktail") {
		return hotel.Bar
	}
	return hotel.Dining
}

var floors = clues{
	{"high", []string{"high", "top", "upper"}},
	{"low", []string{"low", "ground", "bottom"}},
	{"any", []string{"any", "no pref", "doesn"}},
}

// itemOf is what they ask for from a menu, or nil. Of two dishes with one name it is the
// one that is served now.
func itemOf(menu *hotel.Menu, said string, now hotel.Time) *hotel.Item {
	if item := menu.Item(said); item != nil {
		return item
	}
	items := menu.Items()
	if menu.Outlet == hotel.Dining {
		slices.SortStableFunc(items, func(a, b *hotel.Item) int {
			return rank(b.Section.Open(now)) - rank(a.Section.Open(now))
		})
	}
	return like(said, items, func(i *hotel.Item) string { return i.Name })
}

func rank(open bool) int {
	if open {
		return 1
	}
	return 0
}

// sectionOf is the part of a menu that they ask for, or nil.
func sectionOf(menu *hotel.Menu, said string) *hotel.MenuSection {
	if said == "" {
		return nil
	}
	if s := menu.Section(strings.ReplaceAll(fold(said), " ", "_")); s != nil {
		return s
	}
	return like(said, pointers(menu.Sections), func(s *hotel.MenuSection) string { return s.Label })
}

// treatmentOf is the treatment that they name, or nil when that is none, or one that comes
// in two lengths and they did not say which.
func treatmentOf(said string) *hotel.Treatment {
	treatments := pointers(hotel.Data.Spa.Treatments)
	name := func(t *hotel.Treatment) string { return t.Name }
	if i := slices.IndexFunc(treatments, func(t *hotel.Treatment) bool { return t.ID == said }); i >= 0 {
		return treatments[i]
	}
	s := fold(said)
	named := like(said, treatments, name)
	if named == nil {
		i := slices.IndexFunc(treatments, func(t *hotel.Treatment) bool { return strings.Contains(s, firstWord(t.Name)) })
		if i < 0 {
			return nil
		}
		named = treatments[i]
	}
	minutes, told := firstNumber(s)
	var fits []*hotel.Treatment
	for _, t := range treatments {
		if t.Name == named.Name && (!told || t.Minutes == minutes) {
			fits = append(fits, t)
		}
	}
	if len(fits) == 0 || len(fits) > 1 && !told {
		return nil
	}
	return fits[0]
}

// firstNumber is the first word that is all digits.
func firstNumber(s string) (n int, ok bool) {
	for _, w := range kit.Fields(s) {
		if strings.IndexFunc(w, func(r rune) bool { return !unicode.IsDigit(r) }) < 0 {
			return spoken.Number(w), true
		}
	}
	return 0, false
}

// treatmentOptions is what to offer when treatmentOf is nil: the lengths of the one that
// they named, or everything.
func treatmentOptions(said string) string {
	s := fold(said)
	var options, all []string
	for _, t := range hotel.Data.Spa.Treatments {
		option := t.Label() + " (" + hotel.Money(t.Price) + ")"
		all = append(all, option)
		if strings.Contains(s, firstWord(t.Name)) {
			options = append(options, option)
		}
	}
	if options == nil {
		options = all
	}
	return list(options, "or")
}

// therapistOf is whom they want for a treatment: "female", "male", an id, or anybody.
func therapistOf(said string, t *hotel.Treatment) string {
	s := fold(said)
	switch {
	case anyIn(s, "female", "woman", "women", "lady"):
		return "female"
	case s == "male" || anyIn(s, " male", "man", "men", "guy"):
		return "male"
	}
	for _, id := range t.Therapists {
		if strings.Contains(s, kit.Lower(hotel.TherapistOf(id).Name)) {
			return id
		}
	}
	return hotel.AnyTherapist
}

var activityClues = clues{
	{"kayak-tour", []string{"kayak"}},
	{"tide-pools", []string{"tide"}},
	{"wine-shuttle", []string{"wine"}},
	{"golf", []string{"golf"}},
	{"tennis", []string{"tennis"}},
	{"sunrise-yoga", []string{"yoga"}},
	{"hiit", []string{"hiit"}},
	{"pilates", []string{"pilates"}},
	{"kids-club", []string{"kids"}},
	{"jazz-trio", []string{"jazz", "music"}},
	{"smores", []string{"s'more", "smore"}},
}

// activityOf is the activity that they name, or nil.
func activityOf(said string) *hotel.Activity {
	byID := func(id string) *hotel.Activity {
		return hotel.Find(hotel.Data.Activities, func(a *hotel.Activity) bool { return a.ID == id })
	}
	if a := byID(said); a != nil {
		return a
	}
	s := fold(said)
	inName := func(a *hotel.Activity) bool {
		return strings.Contains(s, fold(a.Name)) || strings.Contains(fold(a.Name), s)
	}
	if a := hotel.Find(hotel.Data.Activities, inName); a != nil {
		return a
	}
	if id := activityClues.find(s); id != "" {
		return byID(id)
	}
	return like(said, pointers(hotel.Data.Activities), func(a *hotel.Activity) string { return a.Name })
}

var activityKinds = clues{
	{"pools", []string{"pool"}},
	{"kids", []string{"kid"}},
	{"golf", []string{"golf"}},
	{"sport", []string{"tennis", "sport"}},
	{"fitness", []string{"fitness", "yoga", "class"}},
	{"tours", []string{"tour"}},
	{"music", []string{"music", "tonight", "live"}},
}

// layoutOf is how they want a meeting room set up, or "".
func layoutOf(said string) hotel.Layout {
	s := fold(said)
	switch {
	case strings.Contains(s, "boardroom"):
		return "boardroom"
	case strings.Contains(s, "classroom"):
		return "classroom"
	case anyIn(s, "theatre", "theater"):
		return "theatre"
	case strings.Contains(s, "banquet"):
		return "banquet"
	case slices.Contains(kit.Fields(s), "u"), strings.Contains(s, "u shape"):
		return "u_shape"
	}
	return ""
}

// meetingRoomOf is the meeting room that they name, or nil.
func meetingRoomOf(said string) *hotel.MeetingRoom {
	rooms := hotel.Data.Meetings.Rooms
	if r := hotel.Find(rooms, func(r *hotel.MeetingRoom) bool { return r.ID == said }); r != nil {
		return r
	}
	s := fold(said)
	if r := hotel.Find(rooms, func(r *hotel.MeetingRoom) bool { return strings.Contains(s, firstWord(r.Name)) }); r != nil {
		return r
	}
	return like(said, pointers(rooms), func(r *hotel.MeetingRoom) string { return r.Name })
}

var blockWords = clues{
	{hotel.FullDay, []string{"full"}},
	{hotel.Morning, []string{"morn"}},
	{hotel.Afternoon, []string{"after"}},
}

// visitorOf is the one at the front desk whom they name, or nil.
func visitorOf(said string) *hotel.Visitor {
	s := fold(said)
	named := func(v *hotel.Visitor) bool {
		return v.ID == said || slices.ContainsFunc(kit.Fields(fold(v.Name)), func(w string) bool {
			return utf8.RuneCountInString(w) > 3 && strings.Contains(s, w)
		})
	}
	if v := hotel.Find(hotel.Data.Visitors.Pending, named); v != nil {
		return v
	}
	return like(said, pointers(hotel.Data.Visitors.Pending), func(v *hotel.Visitor) string { return v.Name })
}

// The kinds of request that the front desk takes.
const (
	housekeeping = "housekeeping"
	maintenance  = "maintenance"
	wakeUp       = "wakeup"
	valet        = "valet"
	transport    = "transport"
	lostFound    = "lost_found"
)

var requestWords = clues{
	{housekeeping, []string{"house", "towel", "pillow", "clean", "turndown", "toiletr", "robe", "crib", "disturb"}},
	{maintenance, []string{"mainten", "repair", "broken", "fix", "engineer", "ac", "heat", "leak"}},
	{wakeUp, []string{"wake"}},
	{valet, []string{"valet", "my car", "car from"}},
	{transport, []string{"transport", "taxi", "cab", "ride", "airport", "shuttle", "house car", "sedan"}},
	{lostFound, []string{"lost", "found", "missing", "left"}},
}

// requestOf is the kind of request that they make, or "".
func requestOf(said string) string {
	s := fold(said)
	if id := strings.ReplaceAll(s, " ", "_"); requestWords.has(id) {
		return id
	}
	return requestWords.find(s)
}
