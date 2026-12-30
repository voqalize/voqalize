package payrollsite

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/voqalize/voqalize/go/brainkit/kit"
)

// job is what the agent is there for on the page the visitor is on. Its text is what the
// model reads.
type job string

const (
	salesRep job = "sales rep: qualify them, fill the lead card, show the modules that fit"
	pricer   job = "pricing: work out their plan and price on the calculator"
	booker   job = "demo booking: find a slot on the sales calendar and book it after their yes"
)

// id is the job's name in a log line.
func (j job) id() string {
	name, _, _ := strings.Cut(string(j), ":")
	return name
}

func jobOf(path string) job {
	switch {
	case strings.HasPrefix(path, "/pricing"):
		return pricer
	case strings.HasPrefix(path, "/book-demo"):
		return booker
	}
	return salesRep
}

// canonical is the route under the site's base, without query or trailing slash.
func canonical(path string) string {
	path, _, _ = strings.Cut(path, "?")
	path, _, _ = strings.Cut(path, "#")
	path = strings.TrimRight(strings.TrimPrefix(path, "/demos/payroll_site"), "/")
	if path == "" {
		return "/"
	}
	return path
}

// modulePage is the id of the module a path is the page of; ok is false when there is no
// such module.
func modulePage(path string) (id string, ok bool) {
	rest, ok := strings.CutPrefix(path, "/modules/")
	id, _, _ = strings.Cut(rest, "/")
	return id, ok && isModule(id)
}

func isModulePage(path string) bool { _, ok := modulePage(path); return ok }

func pageTitle(path string) string {
	if id, ok := modulePage(path); ok {
		return "the " + moduleOf(id).Name + " module page"
	}
	if path == "/" {
		return "the home page"
	}
	title := path
	if known, ok := pages.Get(path); ok {
		title = kit.PyStr(known)
	}
	return "the " + kit.Lower(title) + " page"
}

// moveTo puts the visitor on a page, and says whether the job is another there.
func (c *call) moveTo(path string) (newJob bool) {
	before := c.job
	c.path, c.job = path, jobOf(path)
	return c.job != before
}

// lead is the lead card on the home page. The visitor and the brain both fill it.
//
// A text the visitor left empty is nil, as the page reports it, and not the "" it is at the
// start. See [setText].
type lead struct {
	company, name *string
	headcount     int
	currentTool   string
	plan          string // the suggested one's id
	states, pains []string
	hasEmail      bool // the page never sends the email itself
}

// emptyLead is the card as a call begins.
func emptyLead() lead { return lead{company: new(""), name: new("")} }

func (l lead) String() string {
	var bits []string
	add := func(field, value string) {
		if value != "" {
			bits = append(bits, field+" "+value)
		}
	}
	add("company", orEmpty(l.company))
	add("name", orEmpty(l.name))
	if l.headcount != 0 {
		add("headcount", strconv.Itoa(l.headcount))
	}
	add("current_tool", l.currentTool)
	add("recommended_plan", l.plan)
	add("states", strings.Join(l.states, ", "))
	add("pains", strings.Join(l.pains, ", "))
	if l.hasEmail {
		bits = append(bits, "email given")
	}
	return strings.Join(bits, "; ")
}

// empty are the fields to ask about, by their names on the card.
func (l lead) empty() []string {
	var out []string
	for _, f := range []struct {
		field string
		empty bool
	}{
		{"company", orEmpty(l.company) == ""},
		{"name", orEmpty(l.name) == ""},
		{"headcount", l.headcount == 0},
		{"states", len(l.states) == 0},
		{"current_tool", l.currentTool == ""},
		{"pains", len(l.pains) == 0},
	} {
		if f.empty {
			out = append(out, kit.Lower(site.Lead.Labels[f.field]))
		}
	}
	return out
}

// calculator is the pricing page's controls and the plan they give. A field the page left
// out is nil, which the model reads as None.
type calculator struct {
	headcount *int
	modules   []string // beyond the plan's core six
	billing   *string
	filing    bool
	plan      *string
	monthly   *int
}

// String is the calculator as the model reads it.
//
// Known bug, kept as in Python: a custom quote has no plan and a fee of 0, and reads as
// ₹0 a month.
func (p calculator) String() string {
	modules, filing := strings.Join(p.modules, ", "), "off"
	if modules == "" {
		modules = "core only"
	}
	if p.filing {
		filing = "on"
	}
	return fmt.Sprintf("%s employees, modules %s, %s billing, filing %s: %s, ₹%s a month before GST",
		kit.PyStr(p.headcount), modules, kit.PyStr(p.billing), filing, kit.PyStr(p.plan), kit.PyStr(p.monthly))
}

// booking is what the calendar and the form show.
type booking struct {
	day, slotID string
	reference   string // once it is booked
}

// screenNow is the page, the job and what is on screen, for the model to read in front of
// what the visitor says.
func (c *call) screenNow() string {
	parts := []string{fmt.Sprintf("[Screen: %s (%s). Your job: %s.]", pageTitle(c.path), c.path, c.job)}
	if filled := c.lead.String(); filled != "" {
		parts = append(parts, "[Lead card: "+filled+".]")
	}
	if c.job == pricer && c.price != nil {
		parts = append(parts, "[Calculator: "+c.price.String()+".]")
	}
	if c.job == booker {
		note := "[Calendar: today is " + today().Format("Mon 02 Jan 2006") + " IST"
		if c.booking.day != "" {
			note += "; showing " + c.booking.day
		}
		if c.booking.slotID != "" {
			note += "; slot picked " + c.booking.slotID
		}
		if c.booking.reference != "" {
			note += "; booked, reference " + c.booking.reference
		}
		parts = append(parts, note+".]")
	}
	if c.held != nil {
		parts = append(parts, "[Waiting for their yes to confirm "+c.held.slot.id+".]")
	}
	parts = append(parts, "[Language: "+persona.languageName(c.lang)+"]")
	return strings.Join(parts, " ")
}
