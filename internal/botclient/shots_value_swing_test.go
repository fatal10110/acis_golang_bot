package botclient

import "testing"

// TestShotValueNoSwing checks that the gear model's shot (#1004) does not
// swing a bot between two weapons as its D soulshots run low: a Destroyer
// at 44 carrying 4000 no-grade soulshots keeps the Titan Sword it wields
// while it carries any D soulshot, takes the charged Zweihander back only
// once they are gone, and switches to the Titan Sword again only with
// shotTarget of them (shotsBacked; the persona's ShotStock Min, as the
// shipped brain has no use meter to size a trip by), never on a few
// looted ones. It skips without BOT_DATAPACK_XML.
func TestShotValueNoSwing(t *testing.T) {
	stock := ShotStock{Min: 500, Max: 1000}
	probe := shippedBrain(t, classDestroyer, 44, RoleDamage, false, 0, append([]Item{wornAt(1, shippedZweihander, partLRHand)}, noGradeShots()...)...)
	probe.persona.Shop.Soulshots = stock
	target := probe.shotTarget(probe.cfg.Travel.weapons[shippedTitanSword])
	if target != stock.Min {
		t.Fatalf("D soulshot target %d, want %d", target, stock.Min)
	}
	tests := []struct {
		name       string
		worn, cand int32
		dShots     int32
		want       bool
	}{
		{name: "Titan Sword wielded, D soulshots under the target", worn: shippedTitanSword, cand: shippedZweihander, dShots: target - 1},
		{name: "Titan Sword wielded, one D soulshot left", worn: shippedTitanSword, cand: shippedZweihander, dShots: 1},
		{name: "Titan Sword wielded, no D soulshot", worn: shippedTitanSword, cand: shippedZweihander, want: true},
		{name: "Zweihander wielded, D soulshots under the target", worn: shippedZweihander, cand: shippedTitanSword, dShots: target - 1},
		{name: "Zweihander wielded, D soulshots at the target", worn: shippedZweihander, cand: shippedTitanSword, dShots: target, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			items := append([]Item{wornAt(1, tt.worn, partLRHand), carried(2, tt.cand, partLRHand)}, noGradeShots()...)
			if tt.dShots > 0 {
				items = append(items, shotStack(33, dSoulshot, tt.dShots))
			}
			b := shippedBrain(t, classDestroyer, 44, RoleDamage, false, 0, items...)
			b.persona.Shop.Soulshots = stock
			if b.valuer() == nil {
				t.Fatal("no gear model")
			}
			w := b.worn()
			if got := b.beats(tt.cand, &w); got != tt.want {
				t.Errorf("beats(%d) = %v, want %v", tt.cand, got, tt.want)
			}
		})
	}
}
