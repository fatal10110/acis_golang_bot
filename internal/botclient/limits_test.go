package botclient

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// TestLimitsGates keeps the limits check's opcode table and Action.gate in
// step. It walks every value an action kind can take, so a kind that gets a
// gate fails here until it has a frame below and that frame's opcode is in
// frameLimits.
func TestLimitsGates(t *testing.T) {
	// The frames of each gated kind, as the brain builds them.
	frames := map[actionKind][][]byte{
		actEmote:           {emoteAction(1).payload},
		actSay:             {sayAction("x").payload},
		actTell:            {botwire.EncodeSay2Tell("n", "x")},
		actChatReply:       {botwire.EncodeSay2Tell("n", "x")},
		actAnswer:          {botwire.EncodeSay2Tell("n", "x"), sayAction("x").payload},
		actAnnounce:        {sayAction("x").payload},
		actBypass:          {botwire.EncodeRequestBypassToServer("x")},
		actSiegeList:       {botwire.EncodeRequestSiegeAttackerList(1), botwire.EncodeRequestSiegeDefenderList(1)},
		actDrop:            {botwire.EncodeRequestDropItem(1, 1, Point{})},
		actMultiSellChoose: {botwire.EncodeMultiSellChoose(1, 1, 1)},
		actCraft:           {craftAction(1).payload},
		actCrystallize:     {crystallizeAction(1).payload},
		actOrder:           {botwire.EncodeRequestRecipeShopMakeItem(1, 1)},
	}
	limits := map[gate]frameLimit{
		gateEmote: emoteLimit, gateChat: chatLimit, gateBypass: bypassLimit,
		gateDrop: dropLimit, gateCraft: craftLimit, gateMultiSell: multiSellLimit,
	}
	opcodes := map[byte]bool{}
	for k := range 1 << 8 {
		kind := actionKind(k)
		g := Action{kind: kind}.gate()
		if g == gateNone {
			if frames[kind] != nil {
				t.Errorf("action kind %d passes no gate, and has frames here", k)
			}
			continue
		}
		if len(frames[kind]) == 0 {
			t.Errorf("action kind %d passes gate %d and has no frame here: add one, and its opcode to frameLimits", k, g)
		}
		for _, f := range frames[kind] {
			opcodes[f[0]] = true
			if got, want := frameLimits[f[0]], limits[g]; got != want || want == (frameLimit{}) {
				t.Errorf("action kind %d, gate %d: the check holds opcode %#02x to %v, want %v", k, g, f[0], got, want)
			}
		}
	}
	for op, lim := range frameLimits {
		if !opcodes[op] {
			t.Errorf("opcode %#02x (%s) is gated by the check and by no action kind", op, lim.gate)
		}
	}
}
