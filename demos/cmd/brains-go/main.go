// Command brains-go serves the demos' Go brains, each at /<name>. What it reads from
// the environment is in go/brainkit/CONTRACT.md.
package main

import (
	"github.com/voqalize/voqalize/go/brainkit/host"

	belmonte "github.com/voqalize/voqalize/demos/belmonte/backend-go"
	ethics "github.com/voqalize/voqalize/demos/ethics/backend-go"
	forge "github.com/voqalize/voqalize/demos/forge/backend-go"
	holidays "github.com/voqalize/voqalize/demos/holidays/backend-go"
	insurance "github.com/voqalize/voqalize/demos/insurance/backend-go"
	interviewbot "github.com/voqalize/voqalize/demos/interview_bot/backend-go"
	leadqual "github.com/voqalize/voqalize/demos/lead_qual/backend-go"
	legal "github.com/voqalize/voqalize/demos/legal/backend-go"
	payrollsite "github.com/voqalize/voqalize/demos/payroll_site/backend-go"
	realtycrm "github.com/voqalize/voqalize/demos/realty_crm/backend-go"
	servicing "github.com/voqalize/voqalize/demos/servicing/backend-go"
	shopping "github.com/voqalize/voqalize/demos/shopping/backend-go"
	sugar "github.com/voqalize/voqalize/demos/sugar/backend-go"
	support "github.com/voqalize/voqalize/demos/support/backend-go"
)

// brains is every demo ported to Go, by name. Add a port here;
// TestEveryBackendGoIsServed fails until it is.
var brains = []host.Brain{
	belmonte.Brain,
	forge.Brain,
	insurance.Brain,
	holidays.Brain,
	ethics.Brain,
	interviewbot.Brain,
	leadqual.Brain,
	legal.Brain,
	payrollsite.Brain,
	realtycrm.Brain,
	servicing.Brain,
	shopping.Brain,
	sugar.Brain,
	support.Brain,
}

func main() { host.Main(brains...) }
