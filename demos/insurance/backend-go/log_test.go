package insurance

import (
	"testing"

	"github.com/voqalize/voqalize/go/brainkit/demotest"
)

// Logs are kept for months, and a claim holds what is wrong with somebody. Nothing the
// customer said or typed, and nothing the agent said to them, may be in one.
func TestNoWordOfTheCustomerIsLogged(t *testing.T) {
	python.LogsNoWords(t, demo, demotest.SDKUnknownArgument, demotest.SDKNumberTooBig, demotest.SDKUnknownEvent, demotest.SDKRefusedEvent)
}
