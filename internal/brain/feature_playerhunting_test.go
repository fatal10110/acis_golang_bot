package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/party"
	"github.com/fatal10110/acis_golang_bot/internal/brain/playerhunting"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// TestPlayerHuntingEntry holds the entry to its form: the feature PlayerHunting at the place
// playerhunting with the tag playerhunting; on, the rows "hunt" and "challenge", the hook
// "challengeSent" for the duel challenge and the hooks it sets on pvp, orders and party are supplied;
// off, none of them is.
func TestPlayerHuntingEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "playerhunting" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeaturePlayerHunting || entry.wire == nil || !slices.Equal(entry.tags, []string{"playerhunting"}) {
		t.Fatalf("the table holds %+v for playerhunting, want the PlayerHunting feature with a wire and the tag playerhunting", entry)
	}
	on := placesRig(t, everyPlace(), namesAll(t)...)
	if peek[*playerhunting.PlayerHunting](on.b, "playerhunting") == nil {
		t.Fatal("the persona names playerhunting and the brain holds none")
	}
	for _, name := range []string{"hunt", "challenge"} {
		if _, ok := on.b.rules.play[name]; !ok {
			t.Errorf("no row %q is supplied", name)
		}
	}
	hook, ok := on.b.sends.hooks["challengeSent"]
	if !ok || !hook.reads(botclient.ActDuelStart) || hook.reads(botclient.ActDuelAnswer) {
		t.Errorf("the hook \"challengeSent\" is %+v, want one reading the duel challenge alone", hook)
	}
	if _, ok := on.b.sends.hooks["duelAnswerSent"]; !ok {
		t.Error("pvp's hook \"duelAnswerSent\" is not supplied")
	}
	ph := peek[*pvp.Pvp](on.b, "pvp").Hooks()
	if ph.DuelRefused == nil || ph.UnableToDuel == nil || ph.WhisperDropped == nil {
		t.Errorf("pvp's DuelRefused, UnableToDuel and WhisperDropped are not all set: %v %v %v", ph.DuelRefused != nil, ph.UnableToDuel != nil, ph.WhisperDropped != nil)
	}
	if peek[*orders.Orders](on.b, "orders").Hooks().HeardDuel == nil {
		t.Error("orders' HeardDuel is not set")
	}
	if peek[*party.Party](on.b, "party").Hooks().Hunted == nil {
		t.Error("party's Hunted is not set")
	}

	off := placesRig(t, everyPlace(), namesAll(t, botclient.FeaturePlayerHunting)...)
	if peek[*playerhunting.PlayerHunting](off.b, "playerhunting") != nil {
		t.Error("a brain whose set lacks playerhunting holds one")
	}
	for _, name := range []string{"hunt", "challenge"} {
		if _, ok := off.b.rules.play[name]; ok {
			t.Errorf("the row %q is supplied with the feature off", name)
		}
	}
	if _, ok := off.b.sends.hooks["challengeSent"]; ok {
		t.Error("the hook \"challengeSent\" is supplied with the feature off")
	}
	ph = peek[*pvp.Pvp](off.b, "pvp").Hooks()
	if ph.DuelRefused != nil || ph.UnableToDuel != nil || ph.WhisperDropped != nil {
		t.Error("pvp's finding hooks are set with the feature off")
	}
	if peek[*orders.Orders](off.b, "orders").Hooks().HeardDuel != nil || peek[*party.Party](off.b, "party").Hooks().Hunted != nil {
		t.Error("orders' HeardDuel or party's Hunted is set with the feature off")
	}
}
