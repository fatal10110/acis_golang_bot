package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of a raiser that breaks a fight off for a fallen member and of
// the walk to a far corpse (#1277): the revival share of a 24 h home run was
// 39 %, the holds in_combat and too_far the commonest. A raiser's own life
// comes first: it breaks off only with nothing hitting it and HP at 50 % or
// over.

// Features: party.
//
// A raiser in the combat stance with nothing hitting it (the 15 s past the
// last blow, or a gap between pulls) raises the fallen member in sight at
// once: the corpse selected, then Resurrection, the stance still up.
func TestSpecRaiseBreaksOffAQuietFight(t *testing.T) {
	l := clericBehindLeader(t)
	l.feed(botclient.AutoAttackStart{ObjectID: selfID}, botclient.Die{ObjectID: leaderID}, leaderDown)
	rule, p := l.next(5 * time.Second)
	if sel, ok := p.(botwire.ClientAction); rule != "raise" || !ok || sel.ObjectID != leaderID {
		t.Fatalf("in the stance: rule %q %#v, want the leader selected", rule, p)
	}
	l.feed(botclient.MyTargetSelected{ObjectID: leaderID})
	l.want(5*time.Second, "raise", castOf(raiseSkill))
	if got := l.held(); len(got) != 1 || got[0] != "raising" {
		t.Fatalf("raise held reasons = %v, want [raising]", got)
	}
}

// Features: party.
//
// A raiser in the stance with a monster hitting it, or with HP under half,
// does not break off: the fight and the heal come first, and the record says
// in_combat.
func TestSpecRaiseDoesNotBreakOffInDanger(t *testing.T) {
	for _, tt := range []struct {
		name   string
		events []botclient.Event
	}{
		{name: "a monster hitting it", events: []botclient.Event{
			monster(0x20000001, 20001, botclient.Point{X: 40}),
			botclient.Attack{AttackerID: 0x20000001, Hits: []botclient.AttackHit{{TargetID: selfID, Damage: 5}}},
		}},
		{name: "HP under half", events: []botclient.Event{vitals(40, 100)}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			l := clericBehindLeader(t)
			l.feed(botclient.AutoAttackStart{ObjectID: selfID})
			l.feed(tt.events...)
			l.feed(botclient.Die{ObjectID: leaderID}, leaderDown)
			if got := raiseFrames(t, l.played(5*time.Second)); len(got) != 0 {
				t.Fatalf("raise frames in danger: %#v", got)
			}
			if got := l.held(); len(got) != 1 || got[0] != "in_combat" {
				t.Fatalf("raise held reasons = %v, want [in_combat]", got)
			}
		})
	}
}

// Features: party.
//
// A raiser in the stance with nothing hitting it walks back to a corpse out
// of sight, as one out of combat does.
func TestSpecRaiseWalksBackFromAQuietFight(t *testing.T) {
	l := clericBehindLeader(t)
	l.feed(botclient.AutoAttackStart{ObjectID: selfID})
	l.feed(corpseOutOfSight(botclient.Point{X: 900})...)
	rule, p := l.next(5 * time.Second)
	if _, ok := p.(botwire.ClientMoveBackwardToLocation); rule != "raise" || !ok {
		t.Fatalf("out of sight in the stance: rule %q %#v, want a walk by rule raise", rule, p)
	}
}

// Features: party.
//
// A corpse beyond the old reach of 6000 but within the walk's bound is walked
// back to, with a bound: past it the record says too_far
// (TestSpecRaiseCorpseTooFar).
func TestSpecRaiseWalksBackToAFarCorpse(t *testing.T) {
	l := clericBehindLeader(t)
	l.feed(corpseOutOfSight(botclient.Point{X: 8000})...)
	rule, p := l.next(5 * time.Second)
	walk, ok := p.(botwire.ClientMoveBackwardToLocation)
	if rule != "raise" || !ok || walk.To.X <= 0 {
		t.Fatalf("a corpse 8000 away: rule %q %#v, want a walk toward it by rule raise", rule, p)
	}
	if got := l.held(); len(got) == 0 || got[0] != "walking" {
		t.Fatalf("raise held reasons = %v, want walking first", got)
	}
}
