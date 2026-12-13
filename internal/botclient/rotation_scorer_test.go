package botclient

import (
	"cmp"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The rotation scorer (docs/composition.md "RS1", #1117): every row's
// attack order against a greedy play of the same steps, written to
// rotationScoresFile. It reports; it changes no row.
//
//	BOT_DATAPACK_XML=... go test ./internal/botclient -run TestRotationScores -update-rotation-scores
var updateRotationScores = flag.Bool("update-rotation-scores", false, "rewrite testdata/rotation_scores.md from BOT_DATAPACK_XML")

const rotationScoresFile = "testdata/rotation_scores.md"

// scoreMargin is how much faster than the row the greedy play has to kill
// for a row to be a difference.
const scoreMargin = 0.10

// scoreVerdict classifies a difference: kind is "model gap" (the row is
// right), "row wrong" (why names its issue) or "taste".
type scoreVerdict struct{ kind, why string }

// scoreVerdicts classifies every difference of the table, by its row's
// name (scoreRow.name), " with shots" added for one of the shot plays.
var scoreVerdicts = map[string]scoreVerdict{
	"HM (10) with shots": {"model gap", iceBoltSlow},
	"EM (25) with shots": {"model gap", iceBoltSlow},
	"DM (38) with shots": {"model gap", iceBoltSlow},
	"EW (26) with shots": {"taste", "Solar Spark and Aqua Swirl deal the same damage a cast second; " +
		"casting Aqua Swirl first starts its 6 s reuse sooner, so it comes round again before Ice Bolt " +
		"is needed. The row opens on its largest nuke, the pull (docs/strategy.md)"},
	"SK (33) with shots": {"model gap", "cool time (#1210): the physical skills greedy moves ahead of Life Leech " +
		"carry long ones; with the datapack's cool times added to both plays the gap is 3 %"},
}

const iceBoltSlow = "Ice Bolt, the row's first nuke, also slows the monster (runSpd x0.7); the plays do " +
	"not run the monster's side, so the slow is worth nothing to them (docs/composition.md, RS1), " +
	"and Wind Strike deals more a cast second"

// scoreRow is one row the scorer plays: a class at the end level of its
// band, with a bow or without.
type scoreRow struct {
	name       string
	class      int32
	start, end int32
	bow        bool
	build      Build
}

// scoreRows are the Damage rows of every class with one (shippedRows'
// classes and levels). A row with both bow and dagger steps is played once
// with each weapon, any other with the weapon of its archetype
// (charmodel.Row.Shoots).
func scoreRows(classes map[int32]datapack.Class) []scoreRow {
	ids := make([]int32, 0, len(classes))
	for id := range classes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var out []scoreRow
	for _, id := range ids {
		start, end, ok := rowSpan(id)
		if !ok || start == 40 && !slices.Contains(secondRows(), id) {
			continue
		}
		bd := CompileBuild(classes[id].Race, id, end, RoleDamage, BranchChoice{})
		row, ok := charmodel.ClassRow(id, false)
		if !ok {
			continue
		}
		gated := func(kind string) bool {
			return slices.ContainsFunc(bd.Kit.Rotation, func(s Step) bool { return slices.Contains(s.Weapons, kind) })
		}
		bows := []bool{row.Shoots()}
		if gated("BOW") && gated("DAGGER") {
			bows = []bool{false, true}
		}
		for _, bow := range bows {
			r, _ := charmodel.ClassRow(id, bow)
			name := fmt.Sprintf("%s (%d)", r.ID, id)
			if len(bows) > 1 {
				name += map[bool]string{false: " dagger", true: " bow"}[bow]
			}
			out = append(out, scoreRow{name: name, class: id, start: start, end: end, bow: bow, build: bd})
		}
	}
	return out
}

// unscoredGates names the gates of s the plays do not model: any but the
// weapon, MP, charges and the target's HP. A step on the leader's target
// (TargetLeaderTarget) is none: a solo bot casts it on its own target
// (Brain.leaderTarget).
func unscoredGates(s Step) []string {
	var out []string
	for _, g := range []struct {
		name string
		set  bool
	}{
		{"SelfHPBelow", s.SelfHPBelow > 0},
		{"SelfHPAbove", s.SelfHPAbove > 0},
		{"Within", s.Within > 0},
		{"Beyond", s.Beyond > 0},
		{"Attackers", s.Attackers > 0},
		{"Idle", s.Idle},
		{"Opener", s.Opener},
		{"Spoil", s.Spoil},
		{"Once", s.Once},
		{"Undead", s.Undead},
		{"Debuff", s.Debuff},
		{"Vs", len(s.Vs) > 0},
		{"PvP", s.PvP},
		{"Interrupt", s.Interrupt},
		{"Hold", s.Hold},
		{"Break", s.Break},
		{"Peel", s.Peel},
		{"Sighted", s.Sighted},
		{"other attacker", s.Target == TargetOtherAttacker},
	} {
		if g.set {
			out = append(out, g.name)
		}
	}
	return out
}

// scoreSkill is skill id at the highest level class's tree grants by level.
func scoreSkill(dp *datapack.Datapack, class, id, level int32) (datapack.Skill, bool) {
	best := 0
	for _, g := range dp.Classes[class].Skills {
		if g.ID == id && g.MinLevel <= int(level) {
			best = max(best, g.Level)
		}
	}
	s, ok := dp.Skills[datapack.SkillRef{ID: id, Level: int32(best)}]
	return s, ok && best > 0
}

// attacks reports whether a cast of s damages the monster it is cast on, of
// the skill types charmodel values by their power or by a DamOverTime
// effect.
func attacks(s datapack.Skill) bool {
	if s.Target == "SELF" {
		return false
	}
	_, _, dot, _ := spanOf(s)
	return dot || s.Power > 0 && slices.Contains([]string{"PDAM", "MDAM", "BLOW", "DRAIN", "CHARGEDAM", "FATAL"}, s.Type)
}

// charging reports whether a cast of s adds a charge.
func charging(s datapack.Skill) bool { return s.NumCharges > 0 && s.MaxCharges > 0 }

// startCharges are the charges a fight of r starts with: the most a
// charging step it casts out of combat (Step.Idle) holds, 0 with none.
func startCharges(dp *datapack.Datapack, r scoreRow) int {
	n := 0
	for _, st := range r.build.Kit.Rotation {
		if s, ok := scoreSkill(dp, r.class, st.Skill, r.end); ok && st.Idle && charging(s) {
			n = max(n, s.MaxCharges)
		}
	}
	return n
}

// scoreMoves are the moves both plays have: r's steps the plays can model,
// in the order fight tries them (Step.rank, then the list), for a bot
// wearing weapon (and a shield). left names every other step with why; a
// skill with a scored step is not listed.
func scoreMoves(dp *datapack.Datapack, r scoreRow, weapon string, shield bool) (moves []charmodel.Move, left []string) {
	steps := slices.Clone(r.build.Kit.Rotation)
	slices.SortStableFunc(steps, func(a, b Step) int { return cmp.Compare(a.rank(), b.rank()) })
	why := make(map[string]bool)
	scored := make(map[int32]bool)
	var skipped []struct {
		id     int32
		reason string
	}
	for _, st := range steps {
		s, ok := scoreSkill(dp, r.class, st.Skill, r.end)
		reason := ""
		switch gates := unscoredGates(st); {
		case !ok:
			reason = "not granted"
		case !attacks(s) && !charging(s), st.Target == TargetSelf && !charging(s):
			reason = "not an attack"
		case len(gates) > 0:
			reason = "gate " + strings.Join(gates, "+")
		case len(st.Weapons) > 0 && !slices.ContainsFunc(st.Weapons, func(k string) bool {
			return k == "SHIELD" && shield || k != "SHIELD" && k == weapon
		}):
			reason = "weapon " + strings.Join(st.Weapons, "/")
		}
		if reason != "" {
			skipped = append(skipped, struct {
				id     int32
				reason string
			}{st.Skill, reason})
			continue
		}
		scored[st.Skill] = true
		moves = append(moves, charmodel.Move{
			ID: st.Skill, Skill: s,
			MinTargetHP: st.MinTargetHP, MPAbove: st.MPAbove, MPBelow: st.MPBelow,
			Charges: st.Charges, ChargeToMax: st.ChargeToMax,
		})
	}
	for _, sk := range skipped {
		text := fmt.Sprintf("%s (%s)", skillLabel(dp, sk.id), sk.reason)
		if !scored[sk.id] && !why[text] {
			why[text] = true
			left = append(left, text)
		}
	}
	return moves, left
}

// skillLabel is skill id's datapack name.
func skillLabel(dp *datapack.Datapack, id int32) string {
	if s, ok := dp.Skills[datapack.SkillRef{ID: id, Level: 1}]; ok && s.Name != "" {
		return s.Name
	}
	return fmt.Sprint(id)
}

// unlisted names the attacks r's build learns by its level and has no step
// for: the greedy play does not cast them either.
func unlisted(dp *datapack.Datapack, r scoreRow) []string {
	var out []string
	for _, id := range r.build.Kit.Skills {
		s, ok := scoreSkill(dp, r.class, id, r.end)
		if ok && attacks(s) && !slices.ContainsFunc(r.build.Kit.Rotation, func(st Step) bool { return st.Skill == id }) {
			out = append(out, skillLabel(dp, id))
		}
	}
	return out
}

// scoreMonster is a monster of the mix a level is played against, weighted
// by how many of it the spots that fit the level declare.
type scoreMonster struct {
	f charmodel.Fighter
	n float64
}

// bossHP times the mix's median max HP is above any farm monster: the
// spawnlist has single monsters of hundreds of times it, which no bot farms
// and whose one fight would outweigh the rest of the mix.
const bossHP = 100

// scoreMonsters are the monsters of every spot the default spot policy
// fits to level, those over bossHP left out.
func scoreMonsters(spots []datapack.Spot, level int) []scoreMonster {
	policy := defaultSpotPolicy()
	count := make(map[int32]float64)
	mobs := make(map[int32]datapack.Mob)
	for i := range spots {
		if !policy.fits(&spots[i], level) {
			continue
		}
		for _, m := range spots[i].Monsters {
			if m.Count > 0 && m.Combat.HP > 0 && m.Combat.PDef > 0 {
				count[m.NPCID] += float64(m.Count)
				mobs[m.NPCID] = m
			}
		}
	}
	ids := make([]int32, 0, len(mobs))
	for id := range mobs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]scoreMonster, 0, len(ids))
	for _, id := range ids {
		m := mobs[id]
		out = append(out, scoreMonster{n: count[id], f: charmodel.Fighter{
			Profile: charmodel.Monster(datapack.NPC{Level: m.Level, Combat: m.Combat}),
			Level:   m.Level, CON: m.Combat.CON, MEN: m.Combat.MEN,
		}})
	}
	hp := make([]float64, len(out))
	for i, m := range out {
		hp[i] = m.f.Profile.MaxHP
	}
	slices.Sort(hp)
	return slices.DeleteFunc(out, func(m scoreMonster) bool { return m.f.Profile.MaxHP > bossHP*hp[len(hp)/2] })
}

// referenceWeapon is the weapon r's reference fighter wears and whether it
// wears a shield, and whether that weapon is a player's one: the price
// median of a grade's weapons of a type can land on a monster's weapon the
// datapack grades and prices like a player's (under a third of the P.Atk of
// the type's best at that grade).
func referenceWeapon(m *TravelMap, r scoreRow) (weapon datapack.Item, shield, usable bool) {
	grade := expertiseGrade(int(r.end))
	worn, _ := m.refGear(refGearClass(r.class, r.bow), grade)
	for _, it := range worn {
		switch {
		case it.Type == "Weapon":
			weapon = it
		case it.BodyPart == "lhand":
			shield = true
		}
	}
	best := 0.0
	for _, g := range m.gear {
		if g.grade == grade && g.kind == m.gear[weapon.ID].kind && slotOf(g.part) == slotWeapon {
			best = max(best, g.tmpl.Stats.PAtk)
		}
	}
	return weapon, shield, 3*weapon.Stats.PAtk >= best
}

// score is a play's mean kill time and MP over the mix; unkilled counts
// the monsters of the mix it did not kill, left out of the means.
type score struct {
	seconds, mp float64
	unkilled    float64
}

func scorePlay(f charmodel.Fighter, mix []scoreMonster, moves []charmodel.Move, charges int, order charmodel.Order) score {
	var s score
	var n float64
	for _, m := range mix {
		p := charmodel.StepFight(f, m.f, moves, charges, order)
		if !p.Killed {
			s.unkilled += m.n
			continue
		}
		s.seconds += m.n * p.Time.Seconds()
		s.mp += m.n * p.MP
		n += m.n
	}
	if n > 0 {
		s.seconds, s.mp = s.seconds/n, s.mp/n
	}
	return s
}

// scoreTable is the whole table file for dp, and the names of its
// differences.
func scoreTable(dp *datapack.Datapack, m *TravelMap) (string, []string, error) {
	spots := dp.Spots()
	var rows, diffs, unscored strings.Builder
	var differ []string
	for _, r := range scoreRows(dp.Classes) {
		f, ok := m.refFighter(r.class, r.bow, int(r.end))
		if !ok {
			return "", nil, fmt.Errorf("%s: no class template", r.name)
		}
		weapon, shield, usable := referenceWeapon(m, r)
		band := fmt.Sprintf("%d-%d", r.start, r.end)
		worn := "none"
		if weapon.Kind != "" {
			worn = fmt.Sprintf("%s %s (P.Atk %.0f)", weapon.Kind, weapon.Name, weapon.Stats.PAtk)
		}
		// A build names a magic weapon "<kind>/MAGIC", as the gear does.
		if wields := r.build.Kit.Gear.Weapons; len(wields) > 0 && weapon.Kind != "" && !slices.Contains(wields, m.gear[weapon.ID].kind) {
			worn += "; the row wields " + strings.Join(wields, ", ")
		}
		if !usable {
			fmt.Fprintf(&unscored, "| %s | %s | %s |\n", r.name, band, worn)
			continue
		}
		moves, left := scoreMoves(dp, r, weapon.Kind, shield)
		mix := scoreMonsters(spots, int(r.end))
		if len(mix) == 0 {
			return "", nil, fmt.Errorf("%s: no monster fits level %d", r.name, r.end)
		}
		charges := startCharges(dp, r)
		budget := f.Profile.MaxMP * float64(100-r.build.Thresholds.MPReserve) / 100
		var plays []string
		var order []string
		for _, mv := range moves {
			order = append(order, skillLabel(dp, mv.ID))
		}
		for _, v := range []struct {
			shots string
			shot  charmodel.Shot
		}{{"", charmodel.NoShot}, {" with shots", charmodel.Soulshot}} {
			f.Shot = v.shot
			row := scorePlay(f, mix, moves, charges, charmodel.InOrder)
			greedy := scorePlay(f, mix, moves, charges, charmodel.Greedy)
			if row.unkilled > 0 || greedy.unkilled > 0 {
				return "", nil, fmt.Errorf("%s%s: monsters not killed: row %v, greedy %v", r.name, v.shots, row.unkilled, greedy.unkilled)
			}
			faster := 1 - greedy.seconds/row.seconds
			plays = append(plays,
				fmt.Sprintf("%.1f", row.seconds), fmt.Sprintf("%.0f", row.mp),
				fmt.Sprintf("%.1f", greedy.seconds), fmt.Sprintf("%.0f", greedy.mp),
				fmt.Sprintf("%.0f %%", 100*faster))
			if faster > scoreMargin && greedy.mp <= budget {
				name := r.name + v.shots
				differ = append(differ, name)
				verdict := scoreVerdicts[name]
				fmt.Fprintf(&diffs, "| %s | %s | %.1f s, %.0f MP | %.1f s, %.0f MP | %.0f %% | %s | %s |\n",
					name, band, row.seconds, row.mp, greedy.seconds, greedy.mp, 100*faster,
					cmp.Or(verdict.kind, "UNCLASSIFIED"), verdict.why)
			}
		}
		cells := []string{r.name, band, worn, fmt.Sprint(charges), fmt.Sprintf("%.0f", budget)}
		cells = append(cells, plays...)
		cells = append(cells,
			cmp.Or(strings.Join(order, ", "), "plain hits only"),
			cmp.Or(strings.Join(left, ", "), "-"),
			cmp.Or(strings.Join(unlisted(dp, r), ", "), "-"),
		)
		fmt.Fprintf(&rows, "| %s |\n", strings.Join(cells, " | "))
	}
	return fmt.Sprintf(scoreHeader, int(100*scoreMargin), cmp.Or(diffs.String(), "| none | - | - | - | - | - | - |\n"), rows.String(), unscored.String()), differ, nil
}

const scoreHeader = `# Rotation scores (RS1, #1117)

Generated by ` + "`TestRotationScores`" + `; do not edit. Regenerate on a machine with the datapack,
after a row, a skill or the fight model changes (CI has no datapack and does not check this file):

    BOT_DATAPACK_XML=<datapack>/data/xml go test ./internal/botclient -run TestRotationScores -update-rotation-scores

## What is played

- The Damage row of each class at the last level of its band, in the reference gear of the PvP
  value (no weapon and no armor below level 20), with no passive skills or buffs, full MP, and
  charges only where the row charges up out of combat: then the most that step holds.
- Each row twice: with no shot, as the reference fighter is, and with shots ("with shots": a
  soulshot on every physical hit, a spiritshot on every magic cast), as a bot fights.
- One monster at a time: the monsters of every spot the default spot policy fits to the level,
  weighted by how many the spots declare. Times and MP are means over that mix. A monster of over
  100 times the mix's median HP is left out.
- Row: the row's steps in the order the bot tries them. Greedy: the same steps, the one with the most
  expected damage a second of cast first, charging only when no step deals damage.
- Both model the weapon, MP, charges and the target's HP. A step with any other gate is in neither
  and is listed. Both land plain hits while no step may go; neither has the finisher pass.
- Not modeled: cool time (the datapack model carries no coolTime), MP regeneration and MP consume
  stats, item reagents (assumed carried), movement, the monster's own attacks, debuffs, stuns.
- A difference is a row the greedy play beats by more than %d %% on kill time while spending no more
  than the MP above the row's reserve. "faster" below 0 is a row that beats the greedy play: taking
  the most damage a cast second is a heuristic, not the best order.

## Differences

| row | levels | row order | greedy | greedy faster | verdict | why |
|---|---|---|---|---|---|---|
%s
## Rows

| row | levels | weapon | start charges | MP budget | row s | row MP | greedy s | greedy MP | faster | shots: row s | shots: row MP | shots: greedy s | shots: greedy MP | shots: faster | scored steps, in row order | left out | learned attacks with no step |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
%s
## Not scored

The reference weapon of these rows is a monster's weapon the price median picked (under a third of
the P.Atk of its type's best at the grade), so no kill time of theirs means anything.

| row | levels | reference weapon |
|---|---|---|
%s`

// TestRotationScores regenerates the table and checks the file is current
// and every difference classified. It skips without BOT_DATAPACK_XML.
func TestRotationScores(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := datapack.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, differ, err := scoreTable(dp, NewTravelMap(dp, DefaultSupplyConfig()))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.FromSlash(rotationScoresFile)
	if *updateRotationScores {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range differ {
		if scoreVerdicts[name].kind == "" {
			t.Errorf("difference %q has no verdict (scoreVerdicts)", name)
		}
	}
	for name, v := range scoreVerdicts {
		if !slices.Contains(differ, name) {
			t.Errorf("verdict %q (%s) is of no difference", name, v.kind)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil || string(want) != got {
		t.Errorf("%s is stale (err %v): run with -update-rotation-scores", path, err)
	}
}
