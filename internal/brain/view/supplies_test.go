package view

import (
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func TestRecoveryScroll(t *testing.T) {
	tests := []struct {
		level int32
		want  int32
	}{
		{1, 8594},
		{19, 8594},
		{20, 8595},
		{39, 8595},
		{40, 8596},
		{51, 8596},
		{52, 8597},
		{60, 8597},
		{61, 8598},
		{75, 8598},
		{76, 8599},
		{80, 8599},
	}
	for _, tt := range tests {
		if got := RecoveryScroll(tt.level); got != tt.want {
			t.Errorf("RecoveryScroll(%d) = %d, want %d", tt.level, got, tt.want)
		}
	}
}

func TestKeepsRecovery(t *testing.T) {
	w := newWorld(t)
	w.Self.Level = 45
	p := botclient.DefaultPersona()
	for _, tt := range []struct {
		name string
		lift bool
		id   int32
		want bool
	}{
		{"the band's scroll while lifting", true, 8596, true},
		{"another band's scroll", true, 8595, false},
		{"not lifting", false, 8596, false},
	} {
		p.Recover.LiftDeathPenalty = tt.lift
		if got := KeepsRecovery(w, &p, tt.id); got != tt.want {
			t.Errorf("KeepsRecovery %s = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestShotStock checks a mystic class restocks spiritshots, any other
// soulshots.
func TestShotStock(t *testing.T) {
	p := botclient.DefaultPersona()
	p.Shop.Soulshots = botclient.ShotStock{Max: 111}
	p.Shop.Spiritshots = botclient.ShotStock{Max: 222}
	w := newWorld(t)
	for _, tt := range []struct {
		name  string
		class int32
		want  int32
	}{
		{"a human mystic", 10, 222},
		{"an orc mystic's profession", 49, 222},
		{"a human fighter", 0, 111},
	} {
		w.Self.ClassID = tt.class
		if got := ShotStock(w, &p); got.Max != tt.want {
			t.Errorf("ShotStock of %s = %+v, want max %d", tt.name, got, tt.want)
		}
	}
}

// TestRaiseScroll checks the two resurrection scrolls are held, and no other
// item is.
func TestRaiseScroll(t *testing.T) {
	for id, want := range map[int32]bool{737: true, 3936: true, 736: false, 8594: false, 0: false} {
		if got := RaiseScroll(id); got != want {
			t.Errorf("RaiseScroll(%d) = %v, want %v", id, got, want)
		}
	}
}
