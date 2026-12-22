package combat

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
)

// StepState is the state the gates of steps read at now, fighting id: what
// kit.Passes takes. The features that play steps of their own (pvp's sighted
// buff, its cast order) read the gates through it, so a step passes here as it
// does in the fight. Off: the zero state.
func (c *Combat) StepState(id int32, steps []botclient.Step, now time.Time) kit.StepState {
	if c == nil {
		return kit.StepState{}
	}
	return c.stepState(id, steps, now)
}
