package ethics

import (
	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"
)

// What the brain and the page say to each other beside Stage's own messages. The moves
// are in the package scene, which `voqalize stage gen` writes from the page's scene.json.

// LanguageChanged says that the call's language moved; the page's EN / हिंदी toggle
// follows.
type LanguageChanged struct {
	Language string `json:"language"`
}

func (LanguageChanged) ActionName() string { return "language_changed" }

// LanguageRequested says that the caller pressed the other language on the toggle.
type LanguageRequested struct {
	Language string `json:"language" default:"en"`
	By       string `json:"by" default:"visitor"`
}

func (LanguageRequested) EventName() string { return "language_requested" }

// events is all the page may send.
var events = func() *voqalize.AppEvents {
	set, err := voqalize.NewAppEvents(LanguageRequested{}, stage.StageResult{}, stage.StageHello{},
		stage.StageProgress{}, stage.StageEvent{})
	if err != nil {
		panic(err)
	}
	return set
}()
