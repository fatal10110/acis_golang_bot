package view

import (
	"math/rand/v2"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Between is a uniform random duration in lo-hi, both ends included; lo when
// hi is not above it. It draws from rng once whatever the bounds, so the draws
// that follow do not depend on them. The brain's random source is the brain
// goroutine's: rng is the caller's, and the draw is the only thing this
// changes. It replaces Brain.between.
func Between(rng *rand.Rand, lo, hi time.Duration) time.Duration {
	return lo + time.Duration(rng.Int64N(int64(max(hi-lo, 0))+1))
}

// ReactDelay is a uniform delay in the configuration's ReactMin-ReactMax: the
// bot's reaction time. It replaces Brain.reactDelay.
func ReactDelay(rng *rand.Rand, cfg *botclient.BrainConfig) time.Duration {
	return Between(rng, cfg.ReactMin, cfg.ReactMax)
}

// ChatDelay is a uniform delay in ChatPolicy's DelayMin-DelayMax. It replaces
// Brain.chatDelay.
func ChatDelay(rng *rand.Rand, p *botclient.Persona) time.Duration {
	c := &p.Chat
	return Between(rng, c.DelayMin, c.DelayMax)
}

// Spell is a random spell between lo and hi: lo, with no draw, when hi is not
// above it. It replaces Brain.spell.
func Spell(rng *rand.Rand, lo, hi time.Duration) time.Duration {
	if hi <= lo {
		return lo
	}
	return lo + time.Duration(rng.Int64N(int64(hi-lo)))
}
