package botregistry

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/fatal10110/acis_golang_bot/internal/botparty"
)

// The two brains a preset may be named to play in place of its own, the new one (#1165).
const (
	BrainPresent = "present"
	BrainNew     = "new"
)

// brainPresets are the persona catalog's presets (cmd/bots), the names a
// preset's brain may be given for.
var brainPresets = []string{
	botparty.PresetCrafter, botparty.PresetFarmer, botparty.PresetHunter, botparty.PresetHunterMarket,
	botparty.PresetHunterParty, botparty.PresetHunterSupplies, botparty.PresetHunterTown,
	botparty.PresetMerchant, botparty.PresetPvP, botparty.PresetSupport, botparty.PresetTown,
	botparty.PresetWorkshop,
}

// PresetBrains names the brain of the presets it holds, by preset name:
// BrainPresent or BrainNew. A preset it does not hold plays its own. Its text
// form (String, ParsePresetBrains) is space- or comma-separated
// "preset=brain" entries, the -preset-brains flag's and the preset_brains
// setting's; the empty text names none.
type PresetBrains map[string]string

// ParsePresetBrains reads PresetBrains' text form, refusing a preset or a
// brain it does not know and a preset named twice.
func ParsePresetBrains(s string) (PresetBrains, error) {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	b := PresetBrains{}
	for _, f := range fields {
		name, brain, ok := strings.Cut(f, "=")
		if !ok || (brain != BrainPresent && brain != BrainNew) {
			return nil, fmt.Errorf("preset brains %q: entry %q: want preset=%s or preset=%s", s, f, BrainPresent, BrainNew)
		}
		if !slices.Contains(brainPresets, name) {
			return nil, fmt.Errorf("preset brains %q: preset %q: want one of %s", s, name, strings.Join(brainPresets, ", "))
		}
		if _, dup := b[name]; dup {
			return nil, fmt.Errorf("preset brains %q: preset %q named twice", s, name)
		}
		b[name] = brain
	}
	return b, nil
}

// String is b's text form, which ParsePresetBrains reads back: the entries in
// preset name order, space-separated.
func (b PresetBrains) String() string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(b)) {
		out = append(out, name+"="+b[name])
	}
	return strings.Join(out, " ")
}
