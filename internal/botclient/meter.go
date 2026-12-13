package botclient

import "time"

// The meter counts what a session's numbers are compared by when one brain is
// held against another (docs/composition.md, "ME5, a meter outside the
// brain"), so it reads the world model and the server's events only, never a
// brain's state. World.Apply counts, on the brain's goroutine, and Bot.play
// reports the session's figures once the brain has returned.

// SessionFigures are one session's figures.
type SessionFigures struct {
	// Played is the time in the world.
	Played time.Duration
	// Deaths are the bot's own deaths in the session: each Die that found it
	// alive. A session that was cut can hide one.
	Deaths int
	// EntryDeaths is 1 for a character that entered the world dead: the Die
	// of a death its last session did not report.
	EntryDeaths int
	// Exp is the experience at the session's end less the experience as the
	// EnterWorld burst left it: negative after deaths that cost more than
	// was gained.
	Exp int64
	// Adena is the adena earned: what the server's obtain notices name
	// (adenaNamed). The known error: adena a shop, a private store, a trade
	// or the warehouse moves sends no such notice and is not counted, so
	// loot sold later is not in it; adena another bot dropped, or the bot's
	// own picked up again, reads as earned, as do a multisell's adena, a
	// lottery or race payout and a seal stone exchange.
	Adena int64
}

// sessionMeter is the World's running count. startMeter resets it once the burst is
// applied; a World built without one counts from zero.
type sessionMeter struct {
	// entering is whether the server's enter-world sequence is still being
	// read: the Die of a character that is dead is in it
	// (network/character_flow.go: UserInfo, ItemList, ShortCutInit, Die, then
	// SkillCoolTime and a closing ActionFailed).
	entering            bool
	deaths, entryDeaths int
	// baseExp is the experience as the burst left it.
	baseExp int64
	adena   int64
}

// startMeter begins the session's count from the model as the burst left it.
func (w *World) startMeter() {
	w.meter = sessionMeter{entering: true, baseExp: w.Self.Exp}
}

// meterEvent counts ev. It reads the model as it was before ev.
func (w *World) meterEvent(ev Event) {
	m := &w.meter
	switch e := ev.(type) {
	case Die:
		if e.ObjectID != w.Self.ObjectID || w.Self.Dead {
			return
		}
		if m.entering {
			m.entryDeaths++
		} else {
			m.deaths++
		}
		m.entering = false
	case SkillCoolTime, ActionFailed:
		// Either one ends the enter-world sequence, so a frame of them the
		// reader skipped leaves no later death counted as the entry's.
		m.entering = false
	case SystemMessage:
		m.adena += adenaNamed(e)
	}
}

// Figures is what the meter counted of a session that was played for played.
func (w *World) Figures(played time.Duration) SessionFigures {
	return SessionFigures{
		Played:      played,
		Deaths:      w.meter.deaths,
		EntryDeaths: w.meter.entryDeaths,
		Exp:         w.Self.Exp - w.meter.baseExp,
		Adena:       w.meter.adena,
	}
}

// System messages that name adena the character got
// (network/inventory.go itemObtainedFrame, network/pet.go), besides
// msgEarnedS2S1S and msgEarnedItemS1.
const (
	msgPickedUpS2S1   = 29
	msgPickedUpS1     = 30
	msgEarnedS1Adena  = 52
	msgPetPickedAdena = 1023
)

// adenaNamed is the adena m says the character, or its pet, got.
func adenaNamed(m SystemMessage) int64 {
	switch m.ID {
	case msgEarnedS1Adena, msgPetPickedAdena:
		// The amount alone.
		return int64(m.Number)
	case msgPickedUpS2S1, msgEarnedS2S1S:
		// A stack: the item, then its count.
		if m.Item == adenaID {
			return int64(m.Number)
		}
	case msgPickedUpS1, msgEarnedItemS1:
		// The item alone: one of it.
		if m.Item == adenaID {
			return 1
		}
	}
	return 0
}

// logSession reports the figures of a session that ended: one line per
// session, so a run's numbers can be taken per bot (the log carries the
// account).
func (b *Bot) logSession(f SessionFigures) {
	b.log.Info("session meter",
		"played_s", int64(f.Played/time.Second),
		"deaths", f.Deaths,
		"entry_deaths", f.EntryDeaths,
		"exp", f.Exp,
		"adena", f.Adena)
}
