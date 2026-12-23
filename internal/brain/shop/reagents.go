package shop

import (
	"slices"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/needs"
)

// ReagentNeed is the restock of one reagent: how many the bot keeps of it at
// least and at most (ShopPolicy.ReagentCastsMin, ReagentCastsMax), summed over
// the kit's skills that consume it.
type ReagentNeed struct {
	Item     int32
	Min, Max int32
}

// reagentOf is the reagent of a cast of skill at the level the bot knows it; the
// zero value for a skill it does not know.
func (s *Shop) reagentOf(skill int32) botclient.Reagent {
	k, ok := s.d.World.Skills[skill]
	if !ok {
		return botclient.Reagent{}
	}
	return s.d.Travel.ReagentOf(skill, k.Level)
}

// ReagentNeeds are the reagents of the kit's skills the bot knows (its
// rotation, buffs, heals, toggles, Relax and flee skill), in kit order, each
// sized ReagentCastsMin and ReagentCastsMax casts per skill at the level the bot
// knows it, summed per item: a bishop's Major Heal (1 Spirit Ore) and Major
// Group Heal (4) make 500 at ReagentCastsMax 100. A summon skill of the kit's
// Summons counts one full life (the servitor's Life: the cast and every upkeep
// checkpoint) as one cast (docs/servitors.md section 4); no spawned merchant
// sells its crystals, so ReagentWants buys none and the count only keeps them
// from the junk sale (UsesReagent). A skill listed twice counts once. Off: none.
func (s *Shop) ReagentNeeds() []ReagentNeed {
	if !s.on() || s.d.Travel == nil {
		return nil
	}
	kit := s.build().Kit
	var skills []int32
	for _, st := range kit.Rotation {
		skills = append(skills, st.Skill)
	}
	for _, bf := range kit.Buffs {
		skills = append(skills, bf.Skill)
	}
	for _, h := range kit.Heals {
		skills = append(skills, h.Skill)
	}
	for _, t := range kit.Toggles {
		skills = append(skills, t.Skill)
	}
	skills = append(skills, kit.Relax, kit.Flee)
	p := &s.d.Persona.Shop
	seen := make(map[int32]bool, len(skills))
	var out []ReagentNeed
	add := func(item, count int32) {
		i := slices.IndexFunc(out, func(n ReagentNeed) bool { return n.Item == item })
		if i < 0 {
			out = append(out, ReagentNeed{Item: item})
			i = len(out) - 1
		}
		out[i].Min += p.ReagentCastsMin * count
		out[i].Max += p.ReagentCastsMax * count
	}
	for _, id := range skills {
		if seen[id] {
			continue
		}
		seen[id] = true
		if r := s.reagentOf(id); r.Count() > 0 {
			add(r.Item(), r.Count())
		}
	}
	for _, id := range slices.Concat(kit.Summons, kit.Corpse.Summons) {
		if seen[id] {
			continue
		}
		seen[id] = true
		for _, r := range s.d.Servitor.Life(id) {
			add(r.Item, r.Count)
		}
	}
	return out
}

// ReagentWants are the reagents the shop errand buys (ShopPolicy
// ReagentCastsMin, ReagentCastsMax): each the list of a spawned merchant sells,
// up to its max once fewer than its min are carried. A reagent no spawned
// merchant sells (Crystal D, only the unspawned Sales Cat's) is not bought here:
// the gate keeps its skills silent, and the market errand buys a cubic summon's
// from the stores (CubicWants). Off: none.
func (s *Shop) ReagentWants() []needs.Row {
	var out []needs.Row
	for _, n := range s.ReagentNeeds() {
		if have := s.carried(n.Item); have < n.Min && n.Max > have && s.d.Travel.SpawnedSold()[n.Item] {
			out = append(out, needs.Row{Item: n.Item, Count: n.Max - have})
		}
	}
	return out
}

// CubicWants are the reagents of the kit's cubic summons (Buff.Cubic, Crystal:
// D) no spawned merchant sells, which the market errand buys from players' sell
// stores in the supplies tier: each up to its ReagentCastsMax sum once fewer than
// its ReagentCastsMin sum are carried, as ReagentWants sizes a merchant's. A bot
// that finds none skips its cubics. Off: none.
func (s *Shop) CubicWants() []needs.Row {
	if !s.on() || s.d.Travel == nil {
		return nil
	}
	var items []int32
	for _, bf := range s.build().Kit.Buffs {
		if r := s.reagentOf(bf.Skill); bf.Cubic != 0 && r.Count() > 0 {
			items = append(items, r.Item())
		}
	}
	if len(items) == 0 {
		return nil
	}
	var out []needs.Row
	for _, n := range s.ReagentNeeds() {
		if have := s.carried(n.Item); slices.Contains(items, n.Item) && have < n.Min && n.Max > have && !s.d.Travel.SpawnedSold()[n.Item] {
			out = append(out, needs.Row{Item: n.Item, Count: n.Max - have})
		}
	}
	return out
}

// ReagentShort reports whether the bot carries some, but fewer than the
// ReagentCastsMin sum, of a reagent of its kit a spawned merchant sells: a supply
// trip's cause, as its shots running out are. One it carries none of does not
// count, as with shots: a bot that could not buy it farms without its skills.
// Off: false.
func (s *Shop) ReagentShort() bool {
	for _, n := range s.ReagentNeeds() {
		if have := s.carried(n.Item); have > 0 && have < n.Min && s.d.Travel.SpawnedSold()[n.Item] {
			return true
		}
	}
	return false
}

// UsesReagent reports whether item is the reagent of a skill of the kit
// (ReagentNeeds), which the bot never sells as junk. Off: false.
func (s *Shop) UsesReagent(item int32) bool {
	return slices.ContainsFunc(s.ReagentNeeds(), func(n ReagentNeed) bool { return n.Item == item })
}
