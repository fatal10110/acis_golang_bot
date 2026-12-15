package charmodel

import (
	"slices"

	"github.com/fatal10110/acis_golang/shared/skill/stat"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// weaponVulnStats are the weapon kinds (weapon_type) a target has a
// vulnerability stat of, with that stat (model/actor/creature/formula.go
// WeaponVulnerability): no other kind, fists included, meets one.
var weaponVulnStats = [...]struct {
	kind string
	stat stat.Stat
}{
	{"SWORD", stat.SwordWpnVuln},
	{"BLUNT", stat.BluntWpnVuln},
	{"DAGGER", stat.DaggerWpnVuln},
	{"BOW", stat.BowWpnVuln},
	{"POLE", stat.PoleWpnVuln},
	{"DUAL", stat.DualWpnVuln},
	{"DUALFIST", stat.DualFistWpnVuln},
	{"BIGSWORD", stat.BigSwordWpnVuln},
	{"BIGBLUNT", stat.BigBluntWpnVuln},
}

// WeaponVulns are the multipliers on the physical damage a side takes by
// the weapon kind of who deals it (Of). The zero value takes each as it
// is.
type WeaponVulns struct {
	// less1 are the multipliers less 1, so that the zero value is all 1
	// and a multiplier of 0 is told from none.
	less1 [len(weaponVulnStats)]float64
}

// Of is the multiplier against an attacker of weapon kind kind, 1 for a
// kind no stat covers.
func (v WeaponVulns) Of(kind string) float64 {
	for i, s := range weaponVulnStats {
		if s.kind == kind {
			return 1 + v.less1[i]
		}
	}
	return 1
}

// weaponVulns are the vulnerabilities of a side whose stat s calc
// finalizes from 1.
func weaponVulns(calc func(s stat.Stat) float64) WeaponVulns {
	var v WeaponVulns
	for i, s := range weaponVulnStats {
		v.less1[i] = calc(s.stat) - 1
	}
	return v
}

// isWeaponVuln reports whether name is a weapon vulnerability stat.
func isWeaponVuln(name string) bool {
	for _, s := range weaponVulnStats {
		if s.stat.Name() == name {
			return true
		}
	}
	return false
}

// WeaponKind is the kind (weapon_type) of the weapon among worn, "" for
// none: the server takes an empty hand for fists, which no vulnerability
// covers (player/character_attack.go AttackType).
func WeaponKind(worn []datapack.Item) string {
	if i := slices.IndexFunc(worn, isWeapon); i >= 0 {
		return worn[i].Kind
	}
	return ""
}
