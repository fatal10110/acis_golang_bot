package market

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// TestLootWantsFollowTheDemandTick holds #1555's market side: the set the loot reads is the
// board's wants the bot hunts, filled by the demand tick (not by each question), emptied by
// the bot's leaving the board (Stop), and false for any item when the market is off.
func TestLootWantsFollowTheDemandTick(t *testing.T) {
	r, _, _ := nearRig(t, false)
	if r.m.LootWants(scrollTop) {
		t.Fatal("the loot wants the scroll before any demand tick")
	}
	r.m.DemandTick(at(time.Second))
	if !r.m.LootWants(scrollTop) {
		t.Error("the loot does not want the scroll the board asks for after the tick")
	}
	r.m.Stop()
	if r.m.LootWants(scrollTop) {
		t.Error("the loot still wants the scroll after the bot left the board")
	}
	r.m.DemandTick(at(10 * time.Second))
	r.cfg.Market = nil
	if r.m.LootWants(scrollTop) {
		t.Error("the loot wants the scroll with no board")
	}
	var off *Market
	if off.LootWants(scrollTop) {
		t.Error("a nil market wants an item")
	}
}

// TestLootWantsTakeAWorkshopsPublishedWants holds the workshop branch of the set: the item a
// workshop published as a want (its project's shortfall) is one the loot takes first, after
// the demand tick that publishes it; a bot that is no workshop does not take the wants it
// holds in pubSent.
func TestLootWantsTakeAWorkshopsPublishedWants(t *testing.T) {
	r, _ := scrollRig(t, adena(1005))
	r.p.Workshop.TownMax = time.Hour
	r.m.d.Hooks.HuntShortfall = func() map[int32]bool { return map[int32]bool{skinTpl: true} }
	if r.m.LootWants(skinTpl) {
		t.Fatal("the loot wants the skin before any demand tick")
	}
	r.m.DemandTick(at(time.Second))
	if !r.m.LootWants(skinTpl) {
		t.Error("the loot does not want the item its workshop published")
	}
	if r.m.LootWants(thread) {
		t.Error("the loot wants an item nobody published")
	}

	n, _, _ := nearRig(t, false)
	var piece botclient.WantPiece
	piece.SetItem(skinTpl)
	n.m.hunt.pubSent = []botclient.WantPiece{piece}
	if n.m.workshops() {
		t.Fatal("the near rig is a workshop")
	}
	n.m.DemandTick(at(time.Second))
	if n.m.LootWants(skinTpl) {
		t.Error("a bot that is no workshop wants what pubSent holds")
	}
}
