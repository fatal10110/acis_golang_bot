package brain

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
)

// TestKernelToggleWindow: the sit/stand toggle's settle window is the
// kernel's, whichever feature takes the toggle: in a brain whose set lacks
// combat, a sent toggle holds the next one until the server's ChangeWaitType
// of the bot, and another's answer does not end it.
func TestKernelToggleWindow(t *testing.T) {
	var cfg botclient.BrainConfig
	cfg.Persona.Features = 1 << botclient.FeatureRest
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	taker := featureEntry{place: "rest", feature: botclient.FeatureRest, wire: func(b *Brain) { b.sitStand() }}
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, []featureEntry{taker})
	r.b.Start(t0)
	b := r.b
	if _, ok := b.lists.handlers["engaged"]; ok {
		t.Fatal("the brain holds combat")
	}
	stand := b.sitStand()
	toggle := stand.Action(t0)
	if toggle.Kind() != botclient.ActSitStand {
		t.Fatalf("no toggle with nothing in flight: %v", toggle.Kind())
	}
	if ok, err := b.send(toggle, t0); !ok || err != nil {
		t.Fatalf("send toggle: %v %v", ok, err)
	}
	later := t0.Add(kit.ToggleSettle / 2)
	if got := stand.Action(later); got.Kind() == botclient.ActSitStand {
		t.Error("a second toggle goes out within the settle window")
	}
	answer := func(id int32) {
		b.lists.handlers["toggled"].fn(botclient.ChangeWaitType{ObjectID: id}, later)
	}
	answer(self + 1)
	if got := stand.Action(later); got.Kind() == botclient.ActSitStand {
		t.Error("another object's answer ended the window")
	}
	answer(self)
	if got := stand.Action(later); got.Kind() != botclient.ActSitStand {
		t.Error("the bot's own answer did not end the window")
	}
}

// TestKernelStoodAt: the kernel records when the bot stood up, as the present
// brain does for every stand-up (the loot reads it: the server defers a pickup
// click behind it), and the store's own record (walkLate.StoodAt) replaces it.
func TestKernelStoodAt(t *testing.T) {
	var cfg botclient.BrainConfig
	cfg.Persona.Features = 1 << botclient.FeatureRest
	w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
	taker := featureEntry{place: "rest", feature: botclient.FeatureRest, wire: func(b *Brain) { b.sitStand() }}
	r := &rig{clock: newFakeClock(t0), out: newRecorder()}
	r.b = newBrain(w, botclient.NewEvents(8), r.out, r.clock, cfg, []featureEntry{taker})
	r.b.Start(t0)
	b, later := r.b, t0.Add(10*time.Second)
	if !b.stoodAt().IsZero() {
		t.Fatal("the bot stood up before it was told")
	}
	toggled := b.lists.handlers["toggled"].fn
	toggled(botclient.ChangeWaitType{ObjectID: self + 1, Type: botclient.WaitStanding}, later)
	toggled(botclient.ChangeWaitType{ObjectID: self, Type: botclient.WaitSitting}, later)
	if !b.stoodAt().IsZero() {
		t.Error("another's stand-up or the bot's own sit was taken for its stand-up")
	}
	toggled(botclient.ChangeWaitType{ObjectID: self, Type: botclient.WaitStanding}, later)
	if got := b.stoodAt(); !got.Equal(later) {
		t.Errorf("stoodAt = %v, want %v", got, later)
	}
	b.walkHooks().StoodAt = func() time.Time { return t0 }
	if got := b.stoodAt(); !got.Equal(t0) {
		t.Errorf("stoodAt = %v with the store's record set, want its %v", got, t0)
	}
}
