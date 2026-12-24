package botparty

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The persona catalog's other presets (D21, cmd/bots persona.go): every preset may take part in
// bot parties by its weight (#1008).
const (
	PresetTown     = "town"
	PresetMerchant = "merchant"
	PresetCrafter  = "crafter"
	PresetWorkshop = "workshop"
	// PresetHunter is the hunting core alone (#1124): it has no party feature, so
	// no weight puts it in a bot party. The same holds for hunter-supplies and hunter-town.
	PresetHunter = "hunter"
	// PresetHunterSupplies is the hunter with the shop and the supply trip (#1160).
	PresetHunterSupplies = "hunter-supplies"
	// PresetHunterTown is the hunter with the supplies and the town errands (#1161).
	PresetHunterTown = "hunter-town"
	// PresetHunterMarket is the hunter in a party with the market and the trade (#1163): it has
	// the party feature as hunter-party has, so a weight above 0 puts it in bot parties, as a
	// damage dealer.
	PresetHunterMarket = "hunter-market"
	// PresetHunterParty is the hunter with the town errands and the party (#1162): the
	// first of the hunter's presets with the party feature, so a weight above 0 puts it in
	// bot parties, as a damage dealer.
	PresetHunterParty = "hunter-party"
)

// weightPresets are the presets a weight names, in their text form's order.
var weightPresets = []string{PresetCrafter, PresetFarmer, PresetHunter, PresetHunterMarket, PresetHunterParty, PresetHunterSupplies, PresetHunterTown, PresetMerchant, PresetPvP, PresetSupport, PresetTown, PresetWorkshop}

// Role is a candidate's role in a bot party (composition.md, "Roles"): a healer (Candidate.healer),
// else Support for one that plays it (Candidate.PlaysSupport), else Damage.
type Role string

// The roles.
const (
	RoleDamage  Role = "damage"
	RoleHealer  Role = "healer"
	RoleSupport Role = "support"
)

// weightRoles are the roles a factor names, in their text form's order.
var weightRoles = []Role{RoleDamage, RoleHealer, RoleSupport}

// Role is c's role in a bot party.
func (c *Candidate) Role() Role {
	switch {
	case c.healer():
		return RoleHealer
	case c.PlaysSupport:
		return RoleSupport
	}
	return RoleDamage
}

// WeightLimit is the most a preset's weight or a role's factor may be.
const WeightLimit = 100

// Weights rank the free candidates of a pass (#1008, composition.md "Grouping"): a candidate
// weighs its preset's weight times its role's factor. One that weighs 0 is never grouped, but a
// stranded one is carried whatever it weighs (#1045); among the others the heavier leads first and
// is taken first, after the carry rule (#946). Its text form (String, ParseWeights) is space- or
// comma-separated entries "preset=weight" and "role:role=factor", the -party-weights flag's and
// the panel setting's. A preset it does not name weighs 0; a role it does not name has the factor
// 1.
type Weights struct {
	Preset map[string]float64
	Role   map[Role]float64
}

// DefaultWeights is the design's weights: farmer, support, merchant, pvp and workshop 1, town,
// crafter and hunter 0, every role factor 1. Equal weights keep the level order of the grouping before
// weights, and so a pool of farmers and supports grouped as it was.
func DefaultWeights() Weights {
	return Weights{Preset: map[string]float64{
		PresetFarmer: 1, PresetSupport: 1, PresetMerchant: 1, PresetPvP: 1, PresetWorkshop: 1,
	}}
}

// Of is what c weighs: its preset's weight times its role's factor.
func (w Weights) Of(c *Candidate) float64 {
	f, ok := w.Role[c.Role()]
	if !ok {
		f = 1
	}
	return w.Preset[c.Preset] * f
}

// ParseWeights reads weights' text form (Weights), refusing a preset or role it does not know,
// one named twice, and a weight or factor out of 0 to WeightLimit.
func ParseWeights(s string) (Weights, error) {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	if len(fields) == 0 {
		return Weights{}, fmt.Errorf("party weights %q: want preset=weight entries, role:role=factor optional", s)
	}
	w := Weights{Preset: map[string]float64{}}
	for _, f := range fields {
		name, val, ok := strings.Cut(f, "=")
		v, err := strconv.ParseFloat(val, 64)
		if !ok || err != nil || math.IsNaN(v) || v < 0 || v > WeightLimit {
			return Weights{}, fmt.Errorf("party weights %q: entry %q: want name=N, N from 0 to %d", s, f, WeightLimit)
		}
		if r, isRole := strings.CutPrefix(name, "role:"); isRole {
			role := Role(r)
			if !slices.Contains(weightRoles, role) {
				return Weights{}, fmt.Errorf("party weights %q: role %q: want damage, healer or support", s, r)
			}
			if _, dup := w.Role[role]; dup {
				return Weights{}, fmt.Errorf("party weights %q: role %q named twice", s, r)
			}
			if w.Role == nil {
				w.Role = map[Role]float64{}
			}
			w.Role[role] = v
			continue
		}
		if !slices.Contains(weightPresets, name) {
			return Weights{}, fmt.Errorf("party weights %q: preset %q: want one of %s", s, name, strings.Join(weightPresets, ", "))
		}
		if _, dup := w.Preset[name]; dup {
			return Weights{}, fmt.Errorf("party weights %q: preset %q named twice", s, name)
		}
		w.Preset[name] = v
	}
	return w, nil
}

// String is w's text form, which ParseWeights reads back: the presets it names, then the roles,
// each in name order.
func (w Weights) String() string {
	var out []string
	for _, p := range weightPresets {
		if v, ok := w.Preset[p]; ok {
			out = append(out, p+"="+strconv.FormatFloat(v, 'f', -1, 64))
		}
	}
	for _, r := range weightRoles {
		if v, ok := w.Role[r]; ok {
			out = append(out, "role:"+string(r)+"="+strconv.FormatFloat(v, 'f', -1, 64))
		}
	}
	return strings.Join(out, " ")
}
