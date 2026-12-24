package brain

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestHeldSwing holds how the weapon held swings for a persona with no gear feature: the
// kernel gives it to the world, so a dual's swing is three quarters of the attack time, a
// bow's and a sword's the whole of it, and no weapon, no travel map or a template the map
// does not know a sword's. At attack speed 50 the attack time is 10 s.
func TestHeldSwing(t *testing.T) {
	const sword, dual, bow, unknown = int32(1), int32(2), int32(3), int32(4)
	dp := &datapack.Datapack{Spawnlist: &datapack.Spawnlist{}, Items: map[int32]datapack.Item{
		sword: {ID: sword, Type: "Weapon", BodyPart: "rhand", Kind: "SWORD"},
		dual:  {ID: dual, Type: "Weapon", BodyPart: "lrhand", Kind: "DUAL"},
		bow:   {ID: bow, Type: "Weapon", BodyPart: "lrhand", Kind: "BOW"},
	}}
	// The body part masks of a weapon of one hand and of two.
	const rhand, lrhand = int32(0x0080), int32(0x4000)
	held := func(tmpl, part int32, equipped bool) []botclient.Item {
		return []botclient.Item{{ObjectID: 10, TemplateID: tmpl, Count: 1, Equipped: equipped, BodySlot: part}}
	}
	tests := []struct {
		name  string
		items []botclient.Item
		nomap bool
		kind  botclient.SwingKind
		want  time.Duration
	}{
		{name: "no weapon", want: 10 * time.Second},
		{name: "a sword", items: held(sword, rhand, true), want: 10 * time.Second},
		{name: "a dual", items: held(dual, lrhand, true), kind: botclient.SwingDual, want: 7500 * time.Millisecond},
		{name: "a bow", items: held(bow, lrhand, true), kind: botclient.SwingBow, want: 10 * time.Second},
		{name: "a dual in the bag", items: held(dual, lrhand, false), want: 10 * time.Second},
		{name: "a template the map does not know", items: held(unknown, rhand, true), want: 10 * time.Second},
		{name: "no travel map", items: held(dual, lrhand, true), nomap: true, want: 10 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var cfg botclient.BrainConfig
			cfg.Persona = botclient.HunterPersona()
			if !tt.nomap {
				cfg.Travel = botclient.NewTravelMap(dp, botclient.DefaultSupplyConfig())
			}
			w, _ := botclient.NewWorld(botclient.Self{ObjectID: self}, t0)
			w.Self.PAtkSpd = 50
			for _, it := range tt.items {
				w.Inventory.Items = map[int32]botclient.Item{it.ObjectID: it}
			}
			b, err := New(w, botclient.NewEvents(1), newRecorder(), newFakeClock(t0), cfg)
			if err != nil {
				t.Fatal(err)
			}
			if got := b.heldSwing(); got != tt.kind {
				t.Errorf("heldSwing = %v, want %v", got, tt.kind)
			}
			if got := w.SwingLength(); got != tt.want {
				t.Errorf("SwingLength = %s, want %s", got, tt.want)
			}
		})
	}
}
