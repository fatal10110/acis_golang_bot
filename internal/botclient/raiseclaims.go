package botclient

import (
	"maps"
	"sync"
	"time"
)

// raiseClaimFor is how long a bot's claim on a corpse outlives the last
// decision that renewed it (RaiseClaims.claim). The raiser renews it at
// every decision while it walks to the corpse and casts, so it covers the
// longest raise, a scroll's static 15 s hitTime (skills 2014 and 2049,
// data/xml/skills/2000-2099.xml); past the cast it gives the dead player
// that long to answer the offer before another bot of the process may try.
const raiseClaimFor = 30 * time.Second

// RaiseClaims are the corpses the bots of a process are raising, so no two
// of them raise one corpse (#943); every bot of the process shares one. The
// server keeps one offer open per dead player and refuses a second
// (player/character_revive_request.go ReviveRequest, ReviveAlreadyProposed)
// only after the second caster paid its cast, MP and reuse. Bots of other
// processes are left to that refusal (raiseProposed). mu owns claims.
type RaiseClaims struct {
	mu     sync.Mutex
	claims map[int32]groundClaim
}

// NewRaiseClaims returns an empty claim table.
func NewRaiseClaims() *RaiseClaims {
	return &RaiseClaims{claims: make(map[int32]groundClaim)}
}

// Claim gives corpse id to bot until raiseClaimFor after now, renewing a
// claim bot holds, and reports whether bot holds it: false while another
// bot's claim on it runs. Lapsed claims are dropped here, which bounds the
// table by the corpses the bots are raising. A nil table gives every claim.
func (c *RaiseClaims) Claim(id, bot int32, now time.Time) bool {
	if c == nil {
		return true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	maps.DeleteFunc(c.claims, func(_ int32, g groundClaim) bool { return !now.Before(g.until) })
	if g, ok := c.claims[id]; ok && g.bot != bot {
		return false
	}
	c.claims[id] = groundClaim{bot: bot, until: now.Add(raiseClaimFor)}
	return true
}

// Release drops bot's claim on corpse id, as when its walk to the corpse led
// nowhere, so another bot may claim it at once; a claim of another bot stays.
func (c *RaiseClaims) Release(id, bot int32) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if g, ok := c.claims[id]; ok && g.bot == bot {
		delete(c.claims, id)
	}
}
