package brain

import (
	"slices"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partyrooms"
)

// TestPartyRoomsEntry holds the entry to its form: the feature PartyRooms at the place partyrooms
// with the tag partyrooms; on, the row "rooms", the handler "room", the hook "roomSent" for the six
// room requests and the prompts' answer to a room invitation are supplied; off, none of them is.
func TestPartyRoomsEntry(t *testing.T) {
	var entry *featureEntry
	for _, e := range features() {
		if e.place == "partyrooms" {
			entry = &e
		}
	}
	if entry == nil || entry.feature != botclient.FeaturePartyRooms || entry.wire == nil || !slices.Equal(entry.tags, []string{"partyrooms"}) {
		t.Fatalf("the table holds %+v for partyrooms, want the PartyRooms feature with a wire and the tag partyrooms", entry)
	}
	on := placesRig(t, everyPlace(), namesAll(t)...)
	if peek[*partyrooms.Rooms](on.b, "partyrooms") == nil {
		t.Fatal("the persona names partyrooms and the brain holds none")
	}
	if _, ok := on.b.rules.play["rooms"]; !ok {
		t.Error("no row \"rooms\" is supplied")
	}
	if _, ok := on.b.lists.handlers["room"]; !ok {
		t.Error("no handler \"room\" is supplied")
	}
	hook, ok := on.b.sends.hooks["roomSent"]
	if !ok {
		t.Fatal("no send hook \"roomSent\" is supplied")
	}
	for _, k := range []botclient.ActionKind{
		botclient.ActRoomList, botclient.ActRoomJoin, botclient.ActRoomExit, botclient.ActRoomWithdraw, botclient.ActRoomRelist, botclient.ActRoomAnswer,
	} {
		if !hook.reads(k) {
			t.Errorf("the hook \"roomSent\" does not read the frame %v", k)
		}
	}
	if hook.reads(botclient.ActAnswerParty) {
		t.Error("the hook \"roomSent\" reads the answer to a party invitation")
	}

	off := placesRig(t, everyPlace(), namesAll(t, botclient.FeaturePartyRooms)...)
	if peek[*partyrooms.Rooms](off.b, "partyrooms") != nil {
		t.Error("a brain whose set lacks partyrooms holds one")
	}
	if _, ok := off.b.rules.play["rooms"]; ok {
		t.Error("the row \"rooms\" is supplied with the feature off")
	}
	if _, ok := off.b.lists.handlers["room"]; ok {
		t.Error("the handler \"room\" is supplied with the feature off")
	}
	if _, ok := off.b.sends.hooks["roomSent"]; ok {
		t.Error("the hook \"roomSent\" is supplied with the feature off")
	}
}
