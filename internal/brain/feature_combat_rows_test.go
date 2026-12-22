package brain

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestCombatSuppliesRows: the entry supplies the four rows of its second half
// under the present brain's names, and a persona that does not name combat
// supplies none.
func TestCombatSuppliesRows(t *testing.T) {
	a, _ := combatRig(t)
	for _, name := range []string{"critical", "heal", "outnumbered", "attacked"} {
		if _, ok := a.r.b.rules.play[name]; !ok {
			t.Errorf("row %q is not supplied", name)
		}
	}
	var cfg botclient.BrainConfig
	cfg.Persona.Features = 1 << botclient.FeatureDeath
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	var table []featureEntry
	for _, e := range features() {
		if e.place == "combat" {
			table = append(table, e)
		}
	}
	b := newBrain(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg, table)
	for _, name := range []string{"critical", "heal", "outnumbered", "attacked"} {
		if _, ok := b.rules.play[name]; ok {
			t.Errorf("row %q is supplied with the feature off", name)
		}
	}
}

// TestCombatCastRefusal: a system message that refuses the cast in flight ends
// it through the derived event and holds the skill; an unrelated one, or one
// with no cast in flight, does nothing.
func TestCombatCastRefusal(t *testing.T) {
	const mob = int32(0x20000001)
	a, c := combatRig(t)
	b := a.r.b
	msg := func(id int32) {
		t.Helper()
		a.now = a.now.Add(100 * time.Millisecond)
		if end, err := b.QueueArm([]botclient.Event{botclient.SystemMessage{ID: id}}, a.now); end || err != nil {
			t.Fatalf("the brain ended: %v", err)
		}
	}
	msg(botclientMsgMP)
	if ok, err := b.send(castOnID(1177, mob), a.now); !ok || err != nil {
		t.Fatalf("send cast: %v %v", ok, err)
	}
	msg(212)
	if !c.CastPending(a.now) {
		t.Fatal("an unrelated message ended the cast")
	}
	msg(botclientMsgMP)
	if c.CastPending(a.now) {
		t.Error("the refusal left the cast in flight")
	}
	if b.world.SkillReady(1177, a.now.Add(9*time.Second)) || !b.world.SkillReady(1177, a.now.Add(10*time.Second)) {
		t.Error("the refused skill is not held for ten seconds")
	}
}

// botclientMsgMP is SystemMessage 24, not enough MP.
const botclientMsgMP = 24

// TestCombatUsedAtSent: a UseItem sent is recorded by the kernel's sent list
// for the potions' reuse, and a frame of another kind is not.
func TestCombatUsedAtSent(t *testing.T) {
	a, c := combatRig(t)
	b := a.r.b
	var use botclient.Action
	use.SetKind(botclient.ActUseItem)
	use.SetItem(1061)
	use.SetPayload(botwire.EncodeUseItem(0x30000001))
	if _, ok := c.UsedAt(1061); ok {
		t.Fatal("recorded before the send")
	}
	if ok, err := b.send(use, a.now); !ok || err != nil {
		t.Fatalf("send: %v %v", ok, err)
	}
	if at, ok := c.UsedAt(1061); !ok || !at.Equal(a.now) {
		t.Errorf("UsedAt = %v %v, want the send time", at, ok)
	}
}
