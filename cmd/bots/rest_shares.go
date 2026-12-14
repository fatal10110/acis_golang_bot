package main

import (
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// restShares are the shares of the bots, 0 to 1, that play with each FE2 rest
// switch on (docs/composition.md FE2; -rest-on-need-share and the rest). The
// zero value turns no switch on; the flags' defaults are in switches.
type restShares struct {
	onNeed, plainHit, withParty, forRebuff float64
}

// restSwitch is one FE2 switch of s: its name (botclient's, so the flag and
// the session meter agree), its share and the persona field it turns on.
type restSwitch struct {
	name  string
	share *float64
	def   float64 // the share with no flag
	field func(*botclient.Persona) *bool
	usage string
}

func (s *restShares) switches() []restSwitch {
	return []restSwitch{
		{
			botclient.SwitchRestOnNeed, &s.onNeed, 0, func(p *botclient.Persona) *bool { return &p.RestOnNeed },
			"a Damage bot's rest stands at the MP its next kills take",
		},
		{
			botclient.SwitchRestPlainHit, &s.plainHit, 0, func(p *botclient.Persona) *bool { return &p.RestPlainHit },
			"a Damage bot that wins with the plain hit takes no MP rest",
		},
		{
			botclient.SwitchRestWithParty, &s.withParty, 1, func(p *botclient.Persona) *bool { return &p.RestWithParty },
			"a Damage bot party's rests wait on less",
		},
		{
			botclient.SwitchRestForRebuff, &s.forRebuff, 0, func(p *botclient.Persona) *bool { return &p.RestForRebuff },
			"a Support bot's rest stands at the MP its next rebuff takes",
		},
	}
}

// addRestShareFlags adds one -<switch>-share flag per FE2 rest switch.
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

// apply turns on in p the switches account is in the share of, and leaves the
// others as they are.
func (s restShares) apply(p *botclient.Persona, account string) {
	for _, w := range s.switches() {
		if restDraw(w.name, account) < *w.share {
			*w.field(p) = true
		}
	}
}

// restDraw is account's place in [0, 1) for the switch name: the same on every
// call and in every process, so a bot keeps its group across sessions and
// restarts, and independent between switches, so each can be told apart on a
// fleet that runs several. SHA-256, as account names differ only in their
// last digits, and apart from the branch draw over the same account
// (botclient.BranchChoice).
func restDraw(name, account string) float64 {
	sum := sha256.Sum256([]byte("fe2-rest/" + name + "/" + account))
	return float64(binary.BigEndian.Uint64(sum[:8])>>11) / (1 << 53)
}
