package brain

import (
	"github.com/fatal10110/acis_golang_bot/internal/brain/buffs"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
)

// wirePvPBuffs is pvp's part of the buffs entry: pvp sits above buffs, so it
// sets buffs' hook of the Sighted step's out-of-combat cast (the rebuff row
// calls it after the Idle steps, before the servitor's buff), and buffs' record
// of the casts is the BuffedAt that pvp's sighted step retries by. Buffs off
// leaves both unset: no sighted cast, a step never cast before.
func wirePvPBuffs(b *Brain, p *pvp.Pvp) {
	f := peek[*buffs.Buffs](b, "buffs")
	if h := f.Hooks(); h != nil {
		h.Sighted = p.SightedBuff
	}
	if h := p.Hooks(); h != nil && f != nil {
		h.BuffedAt = f.BuffedAt
	}
}
