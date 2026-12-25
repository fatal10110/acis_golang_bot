package market

import (
	"testing"
	"time"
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
	if r.m.LootWants(adenaID) || r.m.LootWants(0) {
		t.Error("the loot wants adena or item 0")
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
