package kit

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// BuffWeapon is kind, the worn weapon's datapack kind, when a buff of buffs is
// gated by one, else "". The kind is the caller's to read (the worn weapon's
// gear item is not part of botclient's surface), and read only when this
// returns it: pass worn as a func so that a buffs list with no gate costs no
// read.
func BuffWeapon(buffs []botclient.Buff, worn func() string) string {
	if !slices.ContainsFunc(buffs, func(bf botclient.Buff) bool { return len(bf.Weapons) > 0 }) {
		return ""
	}
	return worn()
}
