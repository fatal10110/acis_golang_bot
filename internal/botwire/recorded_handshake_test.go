package botwire

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/fatal10110/acis_golang/shared/model/location"
	gameserver "github.com/fatal10110/acis_golang/shared/network/serverpackets"
	"github.com/fatal10110/acis_golang/shared/opcode"
)

// recorded is the -record capture of the frame with opcode op.
func recorded(t *testing.T, op byte) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "recorded", fmt.Sprintf("%02x.bin", op)))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) == 0 || raw[0] != op {
		t.Fatalf("fixture name does not match its opcode")
	}
	return raw
}

// TestRecordedHandshake replays the handshake's captures, which the reader
// does not decode: each decodes with the shared decoder, which consumes
// exactly len(payload), to the values stated here.
func TestRecordedHandshake(t *testing.T) {
	// The account of the capture had no character yet.
	raw := recorded(t, opcode.GameServerCharSelectInfo)
	if list, err := gameserver.DecodeCharSelectInfo(raw); err != nil || len(list.Characters) != 0 {
		t.Errorf("CharSelectInfo = %+v, %v; want no character", list, err)
	}
	if slots, err := DecodeCharSelectInfo(raw); err != nil || len(slots) != 0 {
		t.Errorf("slots = %+v, %v; want none", slots, err)
	}

	if err := DecodeCharCreateOk(recorded(t, opcode.GameServerCharCreateOk)); err != nil {
		t.Errorf("CharCreateOk: %v", err)
	}

	raw = recorded(t, opcode.GameServerCharSelected)
	want := gameserver.CharSelected{
		Name: "NaegemaeBot", ObjectID: 268512473,
		Race: 2, ClassID: 38,
		At:    location.Location{X: 28377, Y: 10916, Z: -4224},
		CurHP: 95, CurMP: 58, Level: 1,
		INT: 44, STR: 23, CON: 24, MEN: 37, DEX: 23, WIT: 19,
		GameTime: 362,
	}
	if got, err := gameserver.DecodeCharSelected(raw); err != nil || got != want {
		t.Errorf("CharSelected = %+v, %v; want %+v", got, err, want)
	}
	if got, err := DecodeCharSelected(raw); err != nil || got != (Selected{Name: want.Name, GameMinute: want.GameTime}) {
		t.Errorf("Selected = %+v, %v; want %q at minute %d", got, err, want.Name, want.GameTime)
	}
}
