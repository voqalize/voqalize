package demotest

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/conformance"

	"github.com/voqalize/voqalize/go/brainkit/host"
	"github.com/voqalize/voqalize/go/brainkit/scripted"
)

// Conformance runs the scenarios any brain must pass, over a real socket and with a
// signed token. The others need the reference brain's own words. A brain made without a
// model's key must fail too, and not at its first turn.
func (d Demo) Conformance(t *testing.T) {
	t.Helper()
	const scenarios = 4
	model := d.Model(slices.Repeat([]scripted.Reply{Reply("Yes, of course.")}, 3))
	defer model.Close()
	deps := d.deps(model)
	keys, err := conformance.GenerateKeypair()
	if err != nil {
		t.Fatal(err)
	}
	server, err := conformance.StartBrainServer(t.Context(), func(ctx context.Context, id voqalize.Identity) (voqalize.Brain, error) {
		return d.Brain.New(ctx, deps, id)
	}, conformance.BrainServerOptions{PublicKeys: []string{keys.PublicPEM}})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	report := conformance.Run(t, server.URL(), conformance.SuiteOptions{PrivateKeyPEM: keys.PrivatePEM, IncludeReference: new(false)})
	if report.Passed() != scenarios {
		t.Errorf("%d scenarios passed, want %d", report.Passed(), scenarios)
	}
	if err := model.Err(); err != nil {
		t.Error(err)
	}
	d.needsAKey(t)
}

func (d Demo) needsAKey(t testing.TB) {
	t.Helper()
	if _, err := d.Brain.New(t.Context(), host.NewDeps(host.Config{}), voqalize.Identity{}); err == nil {
		t.Error("a brain without a model's key is made")
	}
}

// FallbackLine checks a brain that speaks through [kit.FallbackLine]. silent is a reply
// that calls a tool that moves the screen and says nothing, and line is what the brain then
// says. When the model does speak, the brain must add nothing. And the line must not be in
// what the model reads next: a model that reads its own turn say it learns to leave the
// brain the saying.
func (d Demo) FallbackLine(t testing.TB, silent scripted.Reply, line string) {
	t.Helper()
	spoke := silent
	spoke.Text = "There you go."
	c := d.Dial(t, spoke)
	if got := c.Says("Please."); !slices.Equal(got.Spoken, []string{spoke.Text}) || len(got.Shown) == 0 {
		t.Errorf("when the model speaks, the turn is %+v", got)
	}
	c = d.Dial(t, silent, Reply("Anytime."))
	if got := c.Says("Please.").Spoken; !slices.Equal(got, []string{line}) {
		t.Errorf("when the model is silent, the brain says %q, want %q", got, line)
	}
	c.Says("Thanks.")
	if got := Conversation(c.Requests()[1]); strings.Contains(got, line) {
		t.Errorf("the model reads the brain's line: %q", got)
	}
}
