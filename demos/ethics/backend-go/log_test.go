package ethics

import (
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

// What people say here can put them at risk, and logs are kept for months. No word of the
// caller's or of the agent's may be in one, whatever a tool or a message holds.
func TestNoWordOfTheCallerIsLogged(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKNumberTooBig, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}
