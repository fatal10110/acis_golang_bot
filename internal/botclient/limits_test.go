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
	frames := map[ActionKind][][]byte{
		ActEmote:           {emoteAction(1).payload},
		ActSay:             {sayAction("x").payload},
		ActTell:            {botwire.EncodeSay2Tell("n", "x")},
		ActChatReply:       {botwire.EncodeSay2Tell("n", "x")},
		ActAnswer:          {botwire.EncodeSay2Tell("n", "x"), sayAction("x").payload},
		ActAnnounce:        {sayAction("x").payload},
		ActBypass:          {botwire.EncodeRequestBypassToServer("x")},
		ActSiegeList:       {botwire.EncodeRequestSiegeAttackerList(1), botwire.EncodeRequestSiegeDefenderList(1)},
		ActDrop:            {botwire.EncodeRequestDropItem(1, 1, Point{})},
		ActMultiSellChoose: {botwire.EncodeMultiSellChoose(1, 1, 1)},
		ActCraft:           {craftAction(1).payload},
		ActCrystallize:     {crystallizeAction(1).payload},
		ActOrder:           {botwire.EncodeRequestRecipeShopMakeItem(1, 1)},
	}
	limits := map[gate]frameLimit{
		gateEmote: emoteLimit, GateChat: chatLimit, gateBypass: bypassLimit,
		GateDrop: dropLimit, gateCraft: craftLimit, gateMultiSell: multiSellLimit,
	}
	opcodes := map[byte]bool{}
	for k := range 1 << 8 {
		kind := ActionKind(k)
		g := Action{kind: kind}.Gate()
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
