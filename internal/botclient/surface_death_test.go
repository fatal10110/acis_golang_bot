package botclient

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// TestLastHitReaders holds the exported readers to the fields and to ago.
func TestLastHitReaders(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	h := lastHit{id: 7, npc: 20001, at: now.Add(-9800 * time.Millisecond)}
	if h.ID() != 7 || h.NPC() != 20001 || h.Ago(now) != "9.8s" {
		t.Errorf("readers = %d %d %q, want 7 20001 9.8s", h.ID(), h.NPC(), h.Ago(now))
	}
	if got := (lastHit{}).Ago(now); got != "" {
		t.Errorf("Ago of no hit = %q, want none", got)
	}
}

// TestDotKind holds the wrapper to dotKind.
func TestDotKind(t *testing.T) {
	for _, tt := range []struct {
		skill datapack.Skill
		want  string
	}{
		{datapack.Skill{Type: "POISON"}, "POISON"},
		{datapack.Skill{Type: "DEBUFF", EffectType: "BLEED"}, "BLEED"},
		{datapack.Skill{Type: "MDAM"}, ""},
	} {
		if got := DotKind(tt.skill); got != dotKind(tt.skill) || got != tt.want {
			t.Errorf("DotKind(%+v) = %q, want %q", tt.skill, got, tt.want)
		}
	}
}
