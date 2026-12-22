package botclient

import "testing"

// TestParseTell holds the exported parse to parseCommand and keeps the
// sender and the name of the line.
func TestParseTell(t *testing.T) {
	tests := []struct {
		text string
		kind WhisperKind
		spot string
		ok   bool
	}{
		{"follow", WhisperFollow, "", true},
		{" GO  Wolves ", WhisperGo, "Wolves", true},
		{"invite me", WhisperInviteMe, "", true},
		{"logout", WhisperLogout, "", true},
		{"craft sword 2", WhisperCraft, "", true},
		{"hello there", 0, "", false},
		{"", 0, "", false},
	}
	for _, tt := range tests {
		got, ok := ParseTell(7, "Gm", tt.text)
		if ok != tt.ok || (ok && (got.Cmd().Kind() != tt.kind || got.Cmd().Spot() != tt.spot || got.Sender() != 7 || got.Name() != "Gm")) {
			t.Errorf("ParseTell(%q) = %+v, %t; want kind %v spot %q ok %t", tt.text, got, ok, tt.kind, tt.spot, tt.ok)
		}
	}
}

// TestStand holds the link's standing order to what Stand wrote.
func TestStand(t *testing.T) {
	var l botLink
	c := Command{Kind: CommandFollow, Arg: "Alden"}
	l.Stand(c, 9)
	if got := l.Order(); got.Cmd() != c || got.ID() != 9 {
		t.Errorf("standing order = %+v %d, want %+v 9", got.Cmd(), got.ID(), c)
	}
}

// TestOrderFrames holds the two frames to their builders.
func TestOrderFrames(t *testing.T) {
	if got, want := TellAction("Gm", "x"), tellAction("Gm", "x"); got.Kind() != ActTell || got.Gate() != want.Gate() {
		t.Errorf("TellAction = %v gate %v", got.Kind(), got.Gate())
	}
	at := Point{X: 5, Y: 6, Z: 7}
	if got := MoveAction(at, at); got.Kind() != ActMove {
		t.Errorf("MoveAction kind = %v", got.Kind())
	}
}
