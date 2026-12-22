package brain

import (
	"fmt"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// The kernel's send file (docs/new-brain.md section 4): the list of the
// hooks that run after a frame went out, in their order, and what a feature
// supplies for each.
//
// The frame itself leaves in Brain.send (run.go), the one place a frame
// leaves, and the limit that bounds every sender of the kernel is the
// present pacer's (botclient.Pacer): FrameRate frames a second with a burst
// of ten in one bucket for the brain, the reuse gates of the kinds the server
// flood-protects (emote, chat, bypass, drop, craft, multisell), and a
// keepalive after KeepaliveAfter. Its order is pace.Allow (a refusal counts
// as paced and runs no hook), out.Send (a failure ends the session and runs
// no hook), pace.Sent, metrics.Sent, the Appearing mark, and then the hooks
// here, so every record a hook writes follows the send. A hook sends nothing:
// it writes the record of the action its own rule marked.
//
// Each hook declares the action kinds it reads, and runs only for a frame of
// one of them; a hook for every kind says so. A feature that is off supplies
// no hook. Two orders matter (docs/brain-orders.md): "guardSent" before
// "fightSent", and every record after the send. The list below keeps the
// present brain's order of the calls in its send; where a call was an arm of
// a switch on the kind, the arm is a hook named for the record it writes.
// The hooks of the kinds a frame can carry are free of each other in the rest.
var sentNames = []string{
	// Every kind: the pvp guards' memory, then the fight counter, which
	// reads what the first kept.
	"guardSent", "fightSent",
	// Combat: ActAttack, ActCast (the cast's own marks, the buff, upkeep and
	// raise records, the interrupt), ActMove and ActSitStand.
	"attackSent", "castSent", "buffSent", "upkeepSent", "raiseSent", "interruptSent",
	"servitorSent", "moveSent",
	// Prompts and the party: ActDuelAnswer, ActDuelStart, ActRestart,
	// ActDlgAnswer, ActUserCommand, ActLeaveParty, ActAnswerParty,
	// ActAnswerClan.
	"duelAnswerSent", "challengeSent", "restartSent", "dlgAnswerSent", "escapeSent",
	"leavePartySent", "answerPartySent", "answerClanSent",
	// ActUseItem, the shots, the run toggle, the chat's reply, the queued
	// announce lines.
	"usedAtSent", "supplyTripSent", "escapeScrollSent", "cureSent",
	"shotSent", "runToggleSent", "chatSent", "announceSent",
	// The panel's reply, cleared once its frame is out (every kind), and the
	// walk's and the talk's segments.
	"orderReplySent", "navSegmentSent", "meterSegmentSent",
	// The features' own records, each taking only the action its rule marked.
	"walkSent", "roomSent", "tradeSent", "trainSent", "tripSent", "newbieSent", "signsSent",
	"shadowSent", "exchangeSent", "classSent", "olympiadSent", "siegeSent", "dyesSent", "enchSent",
	"shopSent", "marketSent", "orderSent", "whSent", "learnSent", "craftSent", "gearSent",
	"storeSent", "lootSent",
}

// sentHook is a hook a feature supplied: the kinds it reads, or every kind,
// and what it does for one.
type sentHook struct {
	kinds []botclient.ActionKind
	every bool
	run   func(a botclient.Action, now time.Time)
}

// reads reports whether the hook reads a frame of kind k.
func (h sentHook) reads(k botclient.ActionKind) bool {
	return h.every || slices.Contains(h.kinds, k)
}

// sendTable is what the features supplied for the send file. The brain's
// goroutine owns it: the features fill it in their wire calls, and send runs
// it.
type sendTable struct {
	hooks map[string]sentHook
}

// supplySent supplies the hook named name of sentNames, which reads frames of
// kinds: at least one, each once. It panics for a name not in the list, a
// second hook for a name, or kinds that are empty or repeat.
func (b *Brain) supplySent(name string, kinds []botclient.ActionKind, run func(a botclient.Action, now time.Time)) {
	b.gated("the hook " + name)
	if len(kinds) == 0 {
		panic(fmt.Sprintf("brain: the hook %q declares no kind", name))
	}
	for i, k := range kinds {
		if slices.Contains(kinds[:i], k) {
			panic(fmt.Sprintf("brain: the hook %q declares a kind twice", name))
		}
	}
	b.sends.put(name, sentHook{kinds: slices.Clone(kinds), run: run})
}

// supplySentEvery supplies the hook named name of sentNames, which reads a
// frame of every kind.
func (b *Brain) supplySentEvery(name string, run func(a botclient.Action, now time.Time)) {
	b.gated("the hook " + name)
	b.sends.put(name, sentHook{every: true, run: run})
}

func (s *sendTable) put(name string, h sentHook) {
	if !slices.Contains(sentNames, name) {
		panic(fmt.Sprintf("brain: the hook %q is not in the list", name))
	}
	if h.run == nil {
		panic(fmt.Sprintf("brain: the hook %q has no run", name))
	}
	if _, dup := s.hooks[name]; dup {
		panic(fmt.Sprintf("brain: the hook %q is supplied twice", name))
	}
	if s.hooks == nil {
		s.hooks = make(map[string]sentHook)
	}
	s.hooks[name] = h
}

// linkSend is what the constructor runs after the features wired: it
// appends the supplied hooks, in the order of sentNames, as one entry of
// sentHooks that runs each for the kinds it declared.
func (b *Brain) linkSend() {
	var list []sentHook
	for _, name := range sentNames {
		if h, ok := b.sends.hooks[name]; ok {
			list = append(list, h)
		}
	}
	if len(list) == 0 {
		return
	}
	b.sentHooks = append(b.sentHooks, func(a botclient.Action, now time.Time) {
		k := a.Kind()
		for _, h := range list {
			if h.reads(k) {
				h.run(a, now)
			}
		}
	})
}
