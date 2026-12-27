package main

import (
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// restShares are the shares of the bots, 0 to 1, that play with each FE2 rest
// switch on (docs/composition.md FE2; -rest-on-need-share and the rest) and
// with each demand switch on (-demand-worn-grade-share and
// -demand-near-level-share and -attack-order-share, which only the new brain
// reads). The zero value
// turns no switch on; the flags' defaults are in switches.
type restShares struct {
	onNeed, plainHit, withParty, forRebuff float64
	wornGrade, nearLevel, attackOrder      float64
}

// restSwitch is one switch of s: its name (botclient's, so the flag and the
// session meter agree), its share and the persona field it turns on.
type restSwitch struct {
	name  string
	share *float64
	def   float64 // the share with no flag
	field func(*botclient.Persona) *bool
	usage string
	// salt prefixes the draw (restDraw): a switch's group depends on it, so
	// the old four keep theirs and a later one takes a salt of its own.
	salt string
	// newOnly is set for a switch only the new brain reads: apply leaves it
	// off, and applyNewBrain turns it on for an account on the new brain.
	newOnly bool
}

// The salts of restDraw. restSaltFE2 is the old four's and never changes: a
// change moves every account to another group.
const (
	restSaltFE2    = "fe2-rest/"
	restSaltDemand = "demand/"
)

func (s *restShares) switches() []restSwitch {
	return []restSwitch{
		{
			botclient.SwitchRestOnNeed, &s.onNeed, 0, func(p *botclient.Persona) *bool { return &p.RestOnNeed },
			"a Damage bot's rest stands at the MP its next kills take", restSaltFE2, false,
		},
		{
			botclient.SwitchRestPlainHit, &s.plainHit, 0, func(p *botclient.Persona) *bool { return &p.RestPlainHit },
			"a Damage bot that wins with the plain hit takes no MP rest", restSaltFE2, false,
		},
		{
			botclient.SwitchRestWithParty, &s.withParty, 1, func(p *botclient.Persona) *bool { return &p.RestWithParty },
			"a Damage bot party's rests wait on less", restSaltFE2, false,
		},
		{
			botclient.SwitchRestForRebuff, &s.forRebuff, 0, func(p *botclient.Persona) *bool { return &p.RestForRebuff },
			"a Support bot's rest stands at the MP its next rebuff takes", restSaltFE2, false,
		},
		{
			botclient.SwitchDemandWornGrade, &s.wornGrade, 0, func(p *botclient.Persona) *bool { return &p.DemandWornGrade },
			"new brain only (refused at start when no bot plays it): a bot's demand publishes the pieces of the best grade it can wear now (#1500)", restSaltDemand, true,
		},
		{
			botclient.SwitchDemandNearLevel, &s.nearLevel, 0, func(p *botclient.Persona) *bool { return &p.DemandNearLevel },
			"new brain only (refused at start when no bot plays it): a bot's demand hunt takes the spots nearest its own level first (#1501)", restSaltDemand, true,
		},
		{
			// Drawn under the demand salt: its name keeps its group apart.
			botclient.SwitchAttackOrder, &s.attackOrder, 0, func(p *botclient.Persona) *bool { return &p.AttackOrder },
			"new brain only (refused at start when no bot plays it): a bow or dagger bot and a Tyrant lead with the attack the model says kills the monster faster (#1605)", restSaltDemand, true,
		},
	}
}

// addRestShareFlags adds one -<switch>-share flag per switch.
// rest-with-party is on for every bot by default (the owner's choice after the
// 9b4abd0 home run, #1068); the others are off.
func addRestShareFlags(fs *flag.FlagSet, s *restShares) {
	for _, w := range s.switches() {
		fs.Float64Var(w.share, w.name+"-share", w.def, "share of the bots, 0 to 1, chosen per account, that play with "+w.name+" on: "+w.usage)
	}
}

// validate reports the first share outside 0 to 1.
func (s restShares) validate() error {
	for _, w := range s.switches() {
		// Written so that NaN fails too.
		if v := *w.share; !(v >= 0 && v <= 1) {
			return fmt.Errorf("-%s-share %g: want 0 to 1", w.name, v)
		}
	}
	return nil
}

// apply turns on in p the switches of every brain account is in the share of,
// and leaves the others as they are. The new-brain-only switches stay off:
// applyNewBrain turns those on.
func (s restShares) apply(p *botclient.Persona, account string) {
	s.draw(p, account, false)
}

// applyNewBrain turns on in p the new-brain-only switches account is in the
// share of. It is called only for an account that plays the new brain, so that
// a bot of the present brain has none on and a run's `switches=` is true for
// both halves.
func (s restShares) applyNewBrain(p *botclient.Persona, account string) {
	s.draw(p, account, true)
}

func (s restShares) draw(p *botclient.Persona, account string, newOnly bool) {
	for _, w := range s.switches() {
		if w.newOnly == newOnly && restDraw(w.salt, w.name, account) < *w.share {
			*w.field(p) = true
		}
	}
}

// newOnlyOn reports the name of the first new-brain-only switch with a share
// above 0, "" with none.
func (s restShares) newOnlyOn() string {
	for _, w := range s.switches() {
		if w.newOnly && *w.share > 0 {
			return w.name
		}
	}
	return ""
}

// restDraw is account's place in [0, 1) for the switch name under salt: the same on every
// call and in every process, so a bot keeps its group across sessions and
// restarts, and independent between switches, so each can be told apart on a
// fleet that runs several. SHA-256, as account names differ only in their
// last digits, and apart from the branch draw over the same account
// (botclient.BranchChoice).
func restDraw(salt, name, account string) float64 {
	sum := sha256.Sum256([]byte(salt + name + "/" + account))
	return float64(binary.BigEndian.Uint64(sum[:8])>>11) / (1 << 53)
}
