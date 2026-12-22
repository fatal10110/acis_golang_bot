// Package goal holds rule "goal" of the new brain (docs/new-brain.md section
// 1, layer 1; #1157), the port of botclient's ruleGoal: the persona's goal,
// which acts when no rule before it wants to. It selects nothing of another
// package. Everything is owned by the brain's goroutine and nothing here sends.
// Every exported method is safe on a nil receiver and answers as no goal.
package goal

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Goal is one session's rule "goal".
type Goal struct {
	world   *botclient.World
	persona *botclient.Persona
}

// New returns rule "goal" of a bot in world w with persona p, whose Goal it
// asks at each decision that reaches it.
func New(w *botclient.World, p *botclient.Persona) *Goal {
	return &Goal{world: w, persona: p}
}

// Rule is rule "goal": the persona's goal, none when it has none.
func (g *Goal) Rule(now time.Time) (botclient.Action, bool) {
	if g == nil || g.persona.Goal == nil {
		return botclient.Action{}, false
	}
	return g.persona.Goal(g.world, now)
}
