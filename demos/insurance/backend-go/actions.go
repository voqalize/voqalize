package insurance

import (
	"github.com/voqalize/voqalize-go"
	"github.com/voqalize/voqalize-go/stage"
)

// events is all the page may send. The brain and the page say everything in Stage's own
// messages; the moves are in the package scene, which `voqalize stage gen` writes from the
// page's scene.json.
var events = func() *voqalize.AppEvents {
	set, err := voqalize.NewAppEvents(stage.StageResult{}, stage.StageHello{}, stage.StageProgress{}, stage.StageEvent{})
	if err != nil {
		panic(err)
	}
	return set
}()
