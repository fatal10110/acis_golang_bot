package botclient

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	dataxml "github.com/fatal10110/acis_golang/shared/data/xml"
	sdkplayer "github.com/fatal10110/acis_golang/shared/model/actor/player"
	"github.com/fatal10110/acis_golang/shared/model/item"
	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang/shared/skill/creaturestat"
	"github.com/fatal10110/acis_golang/shared/skill/modbuild"
	"github.com/fatal10110/acis_golang/shared/skill/stat"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The MP budget (docs/composition.md FE2 "What a shorter rest does not do",
// #1103): for every class row at its band's end level, the MP an hour its
// fights, rebuffs and heals cost against what it regenerates, written
// between the markers of mpBudgetFile. It reports; it edits no rule.
//
// Regeneration and MP consume rates are the server's own (the shared
// module's stat pipeline over its class, skill and item data); a fight is
// the bot's model (charmodel.PackFight). The assumptions are the constants
// below and the file's "How a row is priced".
//
//	BOT_DATAPACK_XML=... go test ./internal/botclient -run TestMPBudget -update-mp-budget
var updateMPBudget = flag.Bool("update-mp-budget", false, "rewrite the tables of docs/mp-budget.md from BOT_DATAPACK_XML")

const (
	mpBudgetFile  = "../../docs/mp-budget.md"
	mpBudgetBegin = "<!-- mp-budget:begin -->\n"
	mpBudgetEnd   = "<!-- mp-budget:end -->\n"

	// The server's regeneration (the file records where each was read).
	budgetTick       = 3.0 // seconds a regeneration tick
	budgetSitDelay   = 2.5 // seconds a sit-down, and a stand-up, holds
	budgetSeatedMul  = 1.5
	budgetStandMul   = 1.1
	budgetRunningMul = 0.7

	// budgetGap is the assumed seconds between two kills, spent running;
	// the tables give the share at the two others too.
	budgetGap = 10.0
	// budgetCover and budgetBand are FE2's proposed persona defaults
	// (docs/composition.md "The levels").
	budgetCover = 2.0
	budgetBand  = 10.0
	// budgetMembers are the other members of a full party.
	budgetMembers = 8
)

var budgetGaps = [3]float64{5, budgetGap, 20}

// budgetData are the datapack as the bot reads it and as the server's shared
// loaders read it.
type budgetData struct {
	spots     []datapack.Spot
	travel    *TravelMap
	templates *sdkplayer.TemplateTable
	skills    *modelskill.Table
	items     *item.Table
	// gradeCap, when set, is the highest grade of gear a row wears, whatever
	// its level (D-grade armor is what most bots wear, #1501).
	gradeCap int32
}

func loadBudgetData(t *testing.T, dir string) budgetData {
	t.Helper()
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	spots, err := shippedSpots()
	if err != nil {
		t.Fatal(err)
	}
	d := budgetData{spots: spots, travel: NewTravelMap(dp, DefaultSupplyConfig())}
	if d.templates, err = dataxml.LoadPlayerTemplates(filepath.Join(dir, "classes")); err != nil {
		t.Fatal(err)
	}
	if d.skills, err = dataxml.LoadSkillDefinitions(filepath.Join(dir, "skills")); err != nil {
		t.Fatal(err)
	}
	if d.items, err = dataxml.LoadItemTemplates(filepath.Join(dir, "items")); err != nil {
		t.Fatal(err)
	}
	return d
}

// budgetRow is one row the budget prices: a build of a class at a level,
// and the roles that play it.
type budgetRow struct {
	name  string
	class int32
	level int32
	roles []Role
	bd    Build
}

// roleNames are the roles as a table cell.
func roleNames(roles []Role) string {
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = r.String()
	}
	return strings.Join(names, ", ")
}

// budgetBuilds are class id's rows at level: one for each kit and thresholds
// its Damage, Support and Crafter roles compile to, with the roles that
// share it.
func budgetBuilds(classes map[int32]datapack.Class, id, level int32) []budgetRow {
	row, ok := charmodel.ClassRow(id, false)
	if !ok {
		return nil
	}
	var out []budgetRow
	for _, role := range []Role{RoleDamage, RoleSupport, RoleCrafter} {
		bd := CompileBuild(classes[id].Race, id, level, role, BranchChoice{})
		if i := slices.IndexFunc(out, func(x budgetRow) bool {
			return x.bd.Thresholds == bd.Thresholds && reflect.DeepEqual(x.bd.Kit, bd.Kit)
		}); i >= 0 {
			out[i].roles = append(out[i].roles, role)
			continue
		}
		out = append(out, budgetRow{name: fmt.Sprintf("%s (%d)", row.ID, id), class: id, level: level, roles: []Role{role}, bd: bd})
	}
	return out
}

// budgetRows are every class row at its band's end level (shippedRows'
// classes).
func budgetRows(classes map[int32]datapack.Class) []budgetRow {
	ids := make([]int32, 0, len(classes))
	for id := range classes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var out []budgetRow
	for _, id := range ids {
		start, end, ok := rowSpan(id)
		if !ok || start == 40 && !slices.Contains(secondRows(), id) {
			continue
		}
		out = append(out, budgetBuilds(classes, id, end)...)
	}
	return out
}

// budgetRegen is what a character regenerates, a second, in each posture.
type budgetRegen struct{ seated, standing, running float64 }

// budgetChar is a row's reference character: the brain that knows its
// skills, its profile and its regeneration.
type budgetChar struct {
	brain  *Brain
	self   charmodel.Profile
	mp, hp budgetRegen
	// weapon is the kind of the weapon it wears, which gates steps and
	// toggles.
	weapon string
	// consume is def's scaled cost of base MP, by the server's consume rate.
	consume func(def *modelskill.Definition, base int) int
}

// allows reports whether the worn weapon is one of kinds, or kinds names
// none.
func (c budgetChar) allows(kinds []string) bool {
	return len(kinds) == 0 || slices.Contains(kinds, c.weapon)
}

// budgetKnown is the level of every skill the row's bot knows: the skills
// the server grants it for free (AutoLearnSkills off) and the ones its kit
// learns at a trainer; with all, every skill of its class tree.
func (d budgetData) budgetKnown(r budgetRow, all bool) map[int32]int {
	known := make(map[int32]int)
	for _, g := range d.template(r.class).AutoGetSkillGrants(int(r.level), sdkplayer.SkillLevels{}) {
		known[int32(g.SkillID)] = g.Level
	}
	learn := r.bd.Kit.Skills
	if all {
		for _, g := range d.travel.classes[r.class].Skills {
			learn = append(slices.Clip(learn), g.ID)
		}
	}
	for _, id := range learn {
		if lv := grantedLevel(d.travel.classes[r.class], id, int(r.level)); lv > 0 {
			known[id] = max(known[id], lv)
		}
	}
	return known
}

func (d budgetData) template(class int32) *sdkplayer.Template {
	tmpl, ok := d.templates.Get(int(class))
	if !ok {
		panic(fmt.Sprintf("no template of class %d", class))
	}
	return tmpl
}

// budgetPiece is the middle-priced gear of grade in slot whose template
// passes use, 0 for none.
func (d budgetData) budgetPiece(grade int32, slot gearSlot, use func(kind string, it datapack.Item) bool) int32 {
	var ids []int32
	for id, g := range d.travel.gear {
		if g.grade == grade && slotOf(g.part) == slot && use(g.kind, g.tmpl) {
			ids = append(ids, id)
		}
	}
	return median(ids, d.travel.piecePrice)
}

// budgetWeapon is the middle-priced weapon of kind at grade of a player's
// one, for the no-grade rows refGear does not dress: of at least a third of
// the best P. Atk of its kind and grade, so that a monster's weapon the
// datapack prices like a player's is left out.
func (d budgetData) budgetWeapon(grade int32, kind string) int32 {
	best := 0.0
	for _, g := range d.travel.gear {
		if g.grade == grade && g.kind == kind && slotOf(g.part) == slotWeapon {
			best = max(best, g.tmpl.Stats.PAtk)
		}
	}
	return d.budgetPiece(grade, slotWeapon, func(k string, it datapack.Item) bool { return k == kind && 3*it.Stats.PAtk >= best })
}

// budgetGear is what the row's character wears: the grade-typical loadout of
// its build (refGear); below grade D, which refGear leaves bare, the
// middle-priced no-grade weapon (budgetWeapon), chest and legs of its armor
// kind, helmet, gloves, boots and jewelry.
func (d budgetData) budgetGear(r budgetRow) ([]datapack.Item, []datapack.StatFunc) {
	m := d.travel
	row, _ := charmodel.ClassRow(r.class, false)
	gc := refGearClass(r.class, row.Shoots())
	grade := expertiseGrade(int(r.level))
	if d.gradeCap > 0 {
		grade = min(grade, d.gradeCap)
	}
	if grade > 0 {
		return m.refGear(gc, grade)
	}
	weapon := d.budgetWeapon(grade, gc.Weapons[0])
	any := func(string, datapack.Item) bool { return true }
	armor := func(kind string, it datapack.Item) bool {
		return kind == gc.Armor && it.BodyPart == "chest" || kind == gc.Armor && it.BodyPart == "legs"
	}
	ids := []int32{weapon, d.budgetPiece(0, slotNeck, any)}
	for _, slot := range setSlots {
		switch slot {
		case slotBody, slotLegs:
			ids = append(ids, d.budgetPiece(0, slot, armor))
		default:
			ids = append(ids, d.budgetPiece(0, slot, any))
		}
	}
	ear, finger := d.budgetPiece(0, slotEar, any), d.budgetPiece(0, slotFinger, any)
	var items []datapack.Item
	for _, id := range append(ids, ear, ear, finger, finger) {
		if id != 0 {
			items = append(items, m.gear[id].tmpl)
		}
	}
	return items, nil
}

// budgetCharacter builds the row's character, its self-buffs up.
func (d budgetData) budgetCharacter(t *testing.T, r budgetRow, all bool) budgetChar {
	t.Helper()
	m := *d.travel
	b := newGearBrain(t, 0)
	b.cfg.Travel = &m
	b.persona.Gear.Classes = nil
	b.persona.Role = r.roles[0]
	b.world.Self.ClassID, b.world.Self.Level = r.class, r.level

	known := d.budgetKnown(r, all)
	ids := make([]int32, 0, len(known))
	for id := range known {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var list []KnownSkill
	var defs []*modelskill.Definition
	for _, id := range ids {
		sk := m.skills[datapack.SkillRef{ID: id, Level: int32(known[id])}]
		list = append(list, KnownSkill{ID: id, Level: int32(known[id]), Passive: sk.OperateType == "PASSIVE"})
		if def, ok := d.skills.Get(modelskill.ID(id), known[id]); ok {
			defs = append(defs, def)
		}
	}
	b.world.Apply(SkillList{Skills: list}, t0)
	for _, id := range r.bd.Kit.Summons {
		if lv := known[id]; lv > 0 {
			b.summonReady = datapack.SkillRef{ID: id, Level: int32(lv)}
			break
		}
	}

	worn, funcs := d.budgetGear(r)
	// The set skills' and the self-buffs' functions.
	extra := slices.Clone(funcs)
	for _, bf := range r.bd.Kit.Buffs {
		if len(bf.Members) > 0 && !slices.Contains(bf.Members, r.class) {
			continue
		}
		for _, e := range m.skills[datapack.SkillRef{ID: bf.Skill, Level: int32(known[bf.Skill])}].Effects {
			extra = append(extra, e.Funcs...)
		}
	}
	for i, f := range extra {
		op, err := modelskill.ParseFuncOp(f.Op)
		if err != nil || f.OtherCond || len(f.Using) > 0 || f.Stat != "regMp" && f.Stat != "regHp" {
			continue
		}
		defs = append(defs, &modelskill.Definition{
			ID: modelskill.ID(1<<20 + i), Level: 1, Activation: modelskill.ActivationPassive,
			Funcs: []modelskill.FuncTemplate{{Op: op, Stat: f.Stat, Value: f.Value}},
		})
	}

	self := charmodel.Model(charmodel.Build{
		Class: m.classes[r.class], Level: int(r.level), Mage: charmodel.MageClass(m.classes, r.class),
		Worn: worn, Expertise: int(expertiseGrade(int(r.level))), Funcs: slices.Concat(b.passiveFuncs(), extra),
	})

	tmpl := d.template(r.class)
	var wornItems []creaturestat.PlayerWornItem
	for _, it := range worn {
		tpl, ok := d.items.Get(it.ID)
		if !ok {
			t.Fatalf("no item template %d", it.ID)
		}
		wornItems = append(wornItems, creaturestat.PlayerWornItem{Item: modbuild.ItemOwner{Inst: &item.Instance{}, Tmpl: tpl}})
	}
	// regen is the MP and HP the server regenerates a second in situation s,
	// seated or not, times posture.
	regen := func(s creaturestat.PlayerSituation, posture float64) (mp, hp float64, pl creaturestat.Plain[creaturestat.PlayerFacts]) {
		s.HPRatio, s.MPRatio = 1, 0.5
		pl, _, err := creaturestat.NewPlainPlayer(creaturestat.PlayerInput{
			Template: creaturestat.PlayerTemplate{
				STR: tmpl.STR, CON: tmpl.CON, DEX: tmpl.DEX, INT: tmpl.INT, WIT: tmpl.WIT, MEN: tmpl.MEN,
				PAtk: tmpl.PAtk, PDef: tmpl.PDef, MAtk: tmpl.MAtk, MDef: tmpl.MDef,
				HPRegen: tmpl.HPRegenTable, MPRegen: tmpl.MPRegenTable,
			},
			Level: int(r.level), MageClass: charmodel.MageClass(m.classes, r.class),
			Worn: wornItems, Skills: defs, Situation: &s,
		})
		if err != nil {
			t.Fatalf("%s: %v", r.name, err)
		}
		tick := func(rate float64) float64 { return math.Max(1, rate*posture) / budgetTick }
		return tick(creaturestat.PlayerMPRegen(pl.Chain, pl.Facts, 1)), tick(creaturestat.PlayerHPRegen(pl.Chain, pl.Facts, 1)), pl
	}
	c := budgetChar{brain: b, self: self}
	for _, it := range worn {
		if it.Type == "Weapon" {
			c.weapon = it.Kind
		}
	}
	var pl creaturestat.Plain[creaturestat.PlayerFacts]
	c.mp.seated, c.hp.seated, _ = regen(creaturestat.PlayerSituation{Sitting: true}, budgetSeatedMul)
	c.mp.standing, c.hp.standing, pl = regen(creaturestat.PlayerSituation{}, budgetStandMul)
	c.mp.running, c.hp.running, _ = regen(creaturestat.PlayerSituation{
		Situation: creaturestat.Situation{Moving: true, Running: true},
	}, budgetRunningMul)
	c.consume = func(def *modelskill.Definition, base int) int {
		s := stat.PhysicalMpConsumeRate
		switch {
		case def.Dance:
			s = stat.DanceMpConsumeRate
		case def.Magic:
			s = stat.MagicalMpConsumeRate
		}
		return int(creaturestat.Calc(pl.Chain, s, pl.Facts, float64(base), nil, nil))
	}
	return c
}

// budgetFight is the median fight of a row over the spots it holds: its kill
// seconds and what one kill costs it.
type budgetFight struct{ kill, mp, hpLost float64 }

func medianFight(fs []charmodel.Fight) budgetFight {
	mid := func(of func(charmodel.Fight) float64) float64 {
		v := make([]float64, len(fs))
		for i, f := range fs {
			v[i] = of(f)
		}
		slices.Sort(v)
		if len(v) == 0 {
			return 0
		}
		return v[len(v)/2]
	}
	return budgetFight{
		kill:   mid(func(f charmodel.Fight) float64 { return f.Kill }),
		mp:     mid(func(f charmodel.Fight) float64 { return f.MP }),
		hpLost: mid(func(f charmodel.Fight) float64 { return f.HPLost }),
	}
}

// budgetSpots says which spots a row is priced on.
type budgetSpots int

const (
	// spotsFit are the spots that fit the level and that the row passes its
	// margin on.
	spotsFit budgetSpots = iota
	// spotsLower are the highest spots under the level window it passes on
	// (claimLower), where it passes none that fits.
	spotsLower
	// spotsNone are every fitting spot: the row passes none.
	spotsNone
)

// mark is what a row's name carries for its spots.
func (s budgetSpots) mark() string { return [...]string{"", " ‡", " †"}[s] }

// budgetFights are the row's fights with its kill step and with the plain
// hit alone over the spots it holds (where), and the share of those it
// passes with the plain hit too.
func (d budgetData) budgetFights(t *testing.T, r budgetRow, c budgetChar) (step, plain budgetFight, plainShare float64, where budgetSpots) {
	t.Helper()
	b := c.brain
	// The kill step is the first the worn weapon allows.
	bd := r.bd
	bd.Kit.Rotation = slices.DeleteFunc(slices.Clone(bd.Kit.Rotation), func(s Step) bool { return !c.allows(s.Weapons) })
	attack, _, priced := b.spotAttack(&bd)
	var servitor *charmodel.Profile
	if sv, ok := b.servitorModel(); ok {
		servitor = &sv
	}
	margin := b.spotMargin(&r.bd)
	policy := defaultSpotPolicy()
	passes := func(f charmodel.Fight) bool { return margin <= 0 || f.Die >= margin*f.Kill }
	input := func(s *datapack.Spot, a charmodel.Attack) charmodel.FightInput {
		return charmodel.FightInput{
			Self: c.self, Step: a, Unpriced: !priced, Targets: s.Mobs, Threats: s.Mobs,
			Margin: max(margin, 1), Fights: spotPack(s), Servitor: servitor,
		}
	}
	var fitting []charmodel.Fight
	var held, lower []*datapack.Spot
	for i := range d.spots {
		s := &d.spots[i]
		fits := policy.Fits(s, int(r.level))
		under := s.MaxLevel < int(r.level)-policy.Above
		if s.Event != "" || !fits && !under {
			continue
		}
		f, ok := charmodel.PackFight(input(s, attack))
		if !ok {
			continue
		}
		if fits {
			fitting = append(fitting, f)
		}
		switch {
		case !passes(f):
		case fits:
			held = append(held, s)
		default:
			lower = append(lower, s)
		}
	}
	where = spotsFit
	if len(held) == 0 {
		where = spotsLower
		best := 0
		for _, s := range lower {
			best = max(best, s.MaxLevel)
		}
		for _, s := range lower {
			if s.MaxLevel >= best-2 {
				held = append(held, s)
			}
		}
	}
	if len(held) == 0 {
		if len(fitting) == 0 {
			t.Fatalf("%s: no spot fits level %d", r.name, r.level)
		}
		return medianFight(fitting), budgetFight{}, 0, spotsNone
	}
	var withStep, noStep []charmodel.Fight
	for _, s := range held {
		f, _ := charmodel.PackFight(input(s, attack))
		withStep = append(withStep, f)
		if p, ok := charmodel.PackFight(input(s, charmodel.Attack{})); ok && passes(p) {
			noStep = append(noStep, p)
		}
	}
	return medianFight(withStep), medianFight(noStep), float64(len(noStep)) / float64(len(held)), where
}

// budgetBuff is a buff (or summon) the row keeps up: cost MP every period
// seconds.
type budgetBuff struct{ cost, period float64 }

// budgetRate is the MP a second keeping buffs up takes.
func budgetRate(buffs []budgetBuff) (mp float64) {
	for _, b := range buffs {
		mp += b.cost / b.period
	}
	return mp
}

// budgetUpkeep is what a row's MP goes on beside its attacks.
type budgetUpkeep struct {
	// buffs are the row's buffs on itself and its summon; member those cast
	// again on each other party member.
	buffs, member []budgetBuff
	// healMP is the MP one HP healed costs, 0 for a row without a heal.
	healMP float64
	// drain is the MP a second the combat toggles take while on, toggleOn
	// the MP turning them on takes, and above the MP percent under which the
	// draining ones are off.
	drain, toggleOn, above float64
	// relaxOn is the MP Relax takes on an MP rest, relaxDrain the MP a
	// second it takes while seated.
	relaxOn, relaxDrain float64
}

// cost is the MP one cast of the skill takes, a dance or song with dances
// others already up.
func (d budgetData) cost(t *testing.T, c budgetChar, id int32, dances int) (cost float64, lv int) {
	t.Helper()
	k, ok := c.brain.world.Skills[id]
	if !ok {
		return 0, 0
	}
	def, ok := d.skills.Get(modelskill.ID(id), int(k.Level))
	if !ok {
		t.Fatalf("no definition of skill %d level %d", id, k.Level)
	}
	mp := def.MPConsume
	if def.Dance {
		mp += dances * def.Extra().NextDanceCost
	}
	return float64(c.consume(def, def.MPInitialConsume) + c.consume(def, mp)), int(k.Level)
}

// drainOf is the MP a second a skill's over-time effects take while they last.
func drainOf(s datapack.Skill) float64 {
	var mp float64
	for _, e := range s.Effects {
		if e.Time > 0 && slices.Contains([]string{"ManaDamOverTime", "Relax", "ChameleonRest"}, e.Name) {
			mp += e.Value / float64(e.Time)
		}
	}
	return mp
}

// budgetUpkeep is the row's upkeep, its buffs recast recast before they end,
// its songs and dances songRecast before.
func (d budgetData) budgetUpkeep(t *testing.T, r budgetRow, c budgetChar, recast, songRecast time.Duration) budgetUpkeep {
	t.Helper()
	var u budgetUpkeep
	m := c.brain.cfg.Travel
	sk := func(id int32, lv int) datapack.Skill { return m.skills[datapack.SkillRef{ID: id, Level: int32(lv)}] }
	// Every dance and song the row keeps up is up at each recast, but the one
	// recast where it has ended.
	dances := 0
	for _, bf := range r.bd.Kit.Buffs {
		if k, ok := c.brain.world.Skills[bf.Skill]; ok {
			if def, ok := d.skills.Get(modelskill.ID(bf.Skill), int(k.Level)); ok && def.Dance {
				dances++
			}
		}
	}
	if songRecast == 0 {
		dances = max(0, dances-1)
	}
	// kept is skill id cast every time its effect (or summon) is about to
	// run out; ok is false for one the row does not know.
	kept := func(id int32) (budgetBuff, bool) {
		cost, lv := d.cost(t, c, id, dances)
		if lv == 0 || cost == 0 {
			return budgetBuff{}, false
		}
		margin := recast
		if def, ok := d.skills.Get(modelskill.ID(id), lv); ok && def.Dance {
			margin = songRecast
		}
		s := sk(id, lv)
		last := s.SummonLifetime.Seconds()
		var buff float64
		for _, e := range s.Effects {
			if e.Name != "SummonCubic" {
				buff = max(buff, float64(e.Time*max(e.Count, 1)))
			}
		}
		if buff > 0 {
			last = buff
			if rebuff := margin.Seconds(); last > rebuff {
				last -= rebuff
			}
		}
		if last <= 0 {
			t.Fatalf("%s: skill %d has no duration", r.name, id)
		}
		return budgetBuff{cost: cost, period: last}, true
	}
	for _, bf := range r.bd.Kit.Buffs {
		k, ok := c.brain.world.Skills[bf.Skill]
		if !ok {
			continue
		}
		buff, ok := kept(bf.Skill)
		if !ok {
			continue
		}
		if len(bf.Members) == 0 || slices.Contains(bf.Members, r.class) {
			u.buffs = append(u.buffs, buff)
		}
		if !bf.Self && !bf.Party && bf.Cubic == 0 && !casterCentered(sk(bf.Skill, int(k.Level)).Target) {
			u.member = append(u.member, buff)
		}
	}
	if ref := c.brain.summonReady; ref != (datapack.SkillRef{}) {
		if buff, ok := kept(ref.ID); ok {
			u.buffs = append(u.buffs, buff)
		}
	}
	for _, h := range r.bd.Kit.Heals {
		k, ok := c.brain.world.Skills[h.Skill]
		if !ok || h.MP || h.Members > 0 {
			continue
		}
		heal, ok := healOf(sk(h.Skill, int(k.Level)))
		if !ok {
			continue
		}
		cost, _ := d.cost(t, c, h.Skill, 0)
		if hp := charmodel.HealAmount(c.self, heal); hp > 0 {
			u.healMP = cost / hp
		}
		break
	}
	// over is the MP a second a toggle's over-time effect takes.
	over := func(id int32, lv int) float64 { return drainOf(sk(id, lv)) }
	for _, tg := range r.bd.Kit.Toggles {
		// A toggle the row's regeneration does not cover is not turned on
		// (toggleCoverFrom, #1240).
		if cost, lv := d.cost(t, c, tg.Skill, 0); lv > 0 && !tg.Servitor && c.allows(tg.Weapons) && coveredIn(shippedToggleCover, r.class, tg.Skill, r.level) {
			u.toggleOn += cost
			if drain := over(tg.Skill, lv); drain > 0 {
				u.drain += drain
				u.above = max(u.above, float64(tg.MPAbove))
			}
		}
	}
	// ruleRest casts Relax only with MP at SitMP or over, so an MP rest uses
	// it only where MPReserve is the higher sit level.
	p := r.bd.Thresholds
	if cost, lv := d.cost(t, c, r.bd.Kit.Relax, 0); lv > 0 && p.MPReserve > p.SitMP {
		u.relaxOn = cost
		// Relax ends at full HP (its first tick on an MP rest); Chameleon
		// Rest does not.
		if r.bd.Kit.Relax == skillChameleonRest {
			u.relaxDrain = over(r.bd.Kit.Relax, lv)
		}
	}
	return u
}

// budgetLevels are the MP percents a row's MP rest starts and ends at today,
// and the stand percent FE2 proposes (docs/composition.md "The levels").
func budgetLevels(r budgetRow, c budgetChar, killMP float64) (sit, stand, proposed float64) {
	p := r.bd.Thresholds
	sit = float64(p.SitMP)
	if slices.ContainsFunc(r.bd.Kit.Rotation, func(s Step) bool {
		k, ok := c.brain.world.Skills[s.Skill]
		return ok && !k.Passive
	}) {
		sit = float64(max(p.SitMP, p.MPReserve))
	}
	stand = max(float64(p.StandMP), sit)
	need := float64(p.MPReserve) + killMP*budgetCover/c.self.MaxMP*100
	return sit, stand, min(stand, max(sit+budgetBand, need))
}

// budget is one row's MP flows: amounts in MP, rates in MP a second, times
// in seconds.
type budget struct {
	regen budgetRegen
	// above and below are the MP a rest is to bring back over and under the
	// level the draining toggles are on from.
	above, below    float64
	kill, gap       float64
	perKill         float64 // MP a kill takes: attacks and heals
	buffs           []budgetBuff
	drain           float64
	toggleOn        float64
	relaxOn, relaxD float64
}

// seated is how long one rest sits: the refill, less what sitting down and
// standing up regenerate at the standing rate.
func (x budget) seated() float64 {
	hold := 2 * budgetSitDelay
	return max(0, x.above+x.below+x.relaxOn-hold*x.regen.standing) / (x.regen.seated - x.relaxD)
}

// rest is the share of the time the row spends resting for MP, the toggles'
// hold included, and the rests an hour. Over one cycle the MP spent while
// up, from the stand level down to the sit level, is what the rest brings
// back. Rest outranks rebuff in the rules (rules.go), so a resting bot casts
// no buff: over one cycle a buff's time runs while the bot is up and for at
// most one period of the rest, after which it is simply due.
func (x budget) rest() (share, perHour float64) {
	cycle := x.kill + x.gap
	active := (x.kill*x.regen.standing + x.gap*x.regen.running) / cycle
	loss := x.perKill/cycle + budgetRate(x.buffs) - active
	// Where regeneration covers the spend with the toggles off, the MP never
	// falls to the sit level.
	if loss+x.drain <= 0 || x.below > 0 && loss <= 0 {
		return 0, 0
	}
	resting := 2*budgetSitDelay + x.seated()
	// The buffs that came due in the rest go out on standing, with the
	// toggles.
	spent := x.toggleOn
	for _, b := range x.buffs {
		spent += b.cost * min(resting, b.period) / b.period
	}
	work := 0.0
	if x.above > 0 {
		work = max(0, x.above-spent) / (loss + x.drain)
	}
	if x.below > 0 {
		work += max(0, x.below-max(0, spent-x.above)) / loss
	}
	total := work + resting
	return resting / total, 3600 / total
}

// budgetResult is one row priced.
type budgetResult struct {
	row        budgetRow
	char       budgetChar
	fight      budgetFight
	plain      budgetFight
	plainShare float64
	where      budgetSpots
	up         budgetUpkeep
	// sit, stand and proposed are percents of max MP.
	sit, stand, proposed float64
}

// price prices row r; with all, the character knows every skill of its
// class tree.
func (d budgetData) price(t *testing.T, r budgetRow, all bool) budgetResult {
	t.Helper()
	res := budgetResult{row: r, char: d.budgetCharacter(t, r, all)}
	res.fight, res.plain, res.plainShare, res.where = d.budgetFights(t, r, res.char)
	res.up = d.budgetUpkeep(t, r, res.char, res.char.brain.persona.RebuffBefore, res.char.brain.persona.SongRebuffBefore)
	res.sit, res.stand, res.proposed = budgetLevels(r, res.char, res.fight.mp)
	return res
}

// healPerKill is the MP the heals of the HP one kill of f costs take, past
// what the row regenerates standing and running meanwhile.
func (res budgetResult) healPerKill(f budgetFight, gap float64) float64 {
	c := res.char
	return res.up.healMP * max(0, f.hpLost-f.kill*c.hp.standing-gap*c.hp.running)
}

// flows is the row's budget with fight f, gap seconds between kills, stand
// percent stand and members other party members.
func (res budgetResult) flows(f budgetFight, gap, stand float64, members int) budget {
	u := res.up
	mp := res.char.self.MaxMP / 100
	above := max(0, stand-max(res.sit, u.above)) * mp
	return budget{
		regen: res.char.mp,
		above: above, below: (stand-res.sit)*mp - above,
		kill: f.kill, gap: gap,
		perKill: f.mp + res.healPerKill(f, gap),
		drain:   u.drain, buffs: u.kept(members),
		toggleOn: u.toggleOn, relaxOn: u.relaxOn, relaxD: u.relaxDrain,
	}
}

// kept are the buffs a row keeps up with members other party members.
func (u budgetUpkeep) kept(members int) []budgetBuff {
	out := slices.Clone(u.buffs)
	for _, b := range u.member {
		out = append(out, budgetBuff{cost: float64(members) * b.cost, period: b.period})
	}
	return out
}

// share is the row's rest share today with a gap of budgetGap seconds, with
// members other party members.
func (res budgetResult) share(members int) float64 {
	s, _ := res.flows(res.fight, budgetGap, res.stand, members).rest()
	return s
}

// plainShareToday is the row's rest share with the plain hit for every kill.
func (res budgetResult) plainRest(members int) float64 {
	s, _ := res.flows(res.plainFight(), budgetGap, res.stand, members).rest()
	return s
}

// untoggled is the row with no combat toggle on.
func (res budgetResult) untoggled() budgetResult {
	res.up.drain, res.up.toggleOn, res.up.above = 0, 0, 0
	return res
}

// plainFight is the row's fight with the plain hit: it costs no attack MP.
func (res budgetResult) plainFight() budgetFight {
	f := res.plain
	f.mp = 0
	return f
}

// plainWins reports whether FE2's plain hit is open to the row's role: a
// Damage one whose kit may hit under the reserve, alone, and that passes its
// margin with no kill step on most of the spots it holds.
func (res budgetResult) plainWins(role Role) bool {
	return role == RoleDamage && res.row.bd.Kit.Melee.Allows(true, true) && res.plainShare >= 0.5
}

// lever names what FE2 has for the row in role (docs/composition.md FE2).
func (res budgetResult) lever(role Role) string {
	switch {
	case res.share(budgetMembers) == 0:
		return "none (no MP rest)"
	case res.plainWins(role) && res.plainRest(0) < res.share(0):
		return "plain hit"
	case role == RoleDamage:
		return "party rule"
	case role == RoleSupport && (len(res.up.member) > 0 || res.row.class == 21 || res.row.class == 34):
		return "party rule (buffer)"
	default:
		return "none (keeps its levels)"
	}
}

// levers names the lever of each of the row's roles, the roles that share
// one together.
func (res budgetResult) levers() string {
	var names []string
	var roles [][]Role
	for _, role := range res.row.roles {
		l := res.lever(role)
		if i := slices.Index(names, l); i >= 0 {
			roles[i] = append(roles[i], role)
			continue
		}
		names, roles = append(names, l), append(roles, []Role{role})
	}
	if len(names) == 1 {
		return names[0]
	}
	for i := range names {
		names[i] = roleNames(roles[i]) + ": " + names[i]
	}
	return strings.Join(names, "; ")
}

func budgetPct(x float64) string { return fmt.Sprintf("%.0f %%", 100*x) }

// budgetTables are the generated part of mpBudgetFile.
func budgetTables(t *testing.T, d budgetData) string {
	t.Helper()
	var out strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&out, format+"\n", args...) }

	levels := []int{1, 11, 21, 31, 41, 51, 61, 71}
	for _, res := range []struct {
		name  string
		table func(*sdkplayer.Template) []float64
	}{
		{"MP", func(tmpl *sdkplayer.Template) []float64 { return tmpl.MPRegenTable }},
		{"HP", func(tmpl *sdkplayer.Template) []float64 { return tmpl.HPRegenTable }},
	} {
		line("")
		line("## Base %s regeneration by level", res.name)
		line("")
		line("A class template's `%sRegenTable`, a tick before MEN or CON, level, skills and posture, for the base classes:", strings.ToLower(res.name))
		line("")
		head := "| Class |"
		rule := "| --- |"
		for _, lv := range levels {
			head += fmt.Sprintf(" %d |", lv)
			rule += " ---: |"
		}
		line("%s\n%s", head, rule)
		for _, class := range []int32{0, 10, 18, 25, 31, 38, 44, 49, 53} {
			tmpl := d.template(class)
			table := res.table(tmpl)
			row := fmt.Sprintf("| %d (CON %d, MEN %d) |", class, tmpl.CON, tmpl.MEN)
			for _, lv := range levels {
				v := "-"
				if lv-1 < len(table) {
					v = fmt.Sprintf("%g", table[lv-1])
				}
				row += " " + v + " |"
			}
			line("%s", row)
		}
	}

	rows := budgetRows(d.travel.classes)
	results := make([]budgetResult, len(rows))
	every := make([]budgetResult, len(rows))
	for i, r := range rows {
		results[i] = d.price(t, r, false)
		every[i] = d.price(t, r, true)
	}
	for _, band := range []struct {
		name string
		end  int32
	}{{"Levels 1-19 (at 19)", 19}, {"Levels 20-39 (at 39)", 39}, {"Levels 40-75 (at 75)", 75}} {
		line("")
		line("## %s", band.name)
		line("")
		line("MP an hour while up and farming (no rest counted), a solo bot:")
		line("")
		line("| Row | Roles | Max MP | Regen standing | Regen seated | Kill s | Kills | Rebuffs | + each member | Heals | Toggles |")
		line("| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
		for _, res := range results {
			if res.row.level != band.end {
				continue
			}
			c, f := res.char, res.fight
			kills := 3600 / (f.kill + budgetGap)
			line("| %s%s | %s | %.0f | %.0f | %.0f | %.1f | %.0f | %.0f | %.0f | %.0f | %.0f |",
				res.row.name, res.where.mark(), roleNames(res.row.roles), c.self.MaxMP, 3600*c.mp.standing, 3600*c.mp.seated, f.kill,
				kills*f.mp, 3600*budgetRate(res.up.buffs), 3600*budgetRate(res.up.member), kills*res.healPerKill(f, budgetGap),
				3600*res.up.drain)
		}
		line("")
		line("The MP rest and FE2's lever:")
		line("")
		line("| Row | Roles | Sit/stand %% (FE2 stand) | Rest today (gap 5-20 s) | Rest at FE2 stand | Rests an hour today → FE2 | Refill s today → FE2 | Plain hit: spots, rest | Full party | Toggles off | Every passive | Lever |")
		line("| --- | --- | --- | --- | ---: | --- | --- | --- | ---: | ---: | ---: | --- |")
		for i, res := range results {
			if res.row.level != band.end {
				continue
			}
			today := res.flows(res.fight, budgetGap, res.stand, 0)
			fe2 := res.flows(res.fight, budgetGap, res.proposed, 0)
			share, perHour := today.rest()
			fe2Share, fe2PerHour := fe2.rest()
			lo, _ := res.flows(res.fight, budgetGaps[0], res.stand, 0).rest()
			hi, _ := res.flows(res.fight, budgetGaps[2], res.stand, 0).rest()
			plain := "none pass"
			if res.plainShare > 0 {
				plain = fmt.Sprintf("%s, %s", budgetPct(res.plainShare), budgetPct(res.plainRest(0)))
				if !res.row.bd.Kit.Melee.Allows(true, true) {
					plain += " (kit holds)"
				}
			}
			line("| %s%s | %s | %.0f/%.0f (%.0f) | %s (%s-%s) | %s | %.1f → %.1f | %.0f → %.0f | %s | %s | %s | %s | %s |",
				res.row.name, res.where.mark(), roleNames(res.row.roles), res.sit, res.stand, res.proposed,
				budgetPct(share), budgetPct(min(lo, hi)), budgetPct(max(lo, hi)), budgetPct(fe2Share),
				perHour, fe2PerHour, today.seated(), fe2.seated(), plain,
				budgetPct(res.share(budgetMembers)), budgetPct(res.untoggled().share(0)), budgetPct(every[i].share(0)), res.levers())
		}
	}

	line("")
	line("## The two classes that rest most (#1068)")
	line("")
	line("Swordsinger (21) rested 52 %% and Orc Shaman (50) 50 %% of polled time. Each is priced at levels across its band. \"No attack MP\" is the floor of FE2's levers: the plain hit for every kill, the rebuffs, heals and toggles left. \"Recast at expiry\" is no FE2 lever: it keeps the buff until it ends in place of recasting it %.0f s before (a song or dance, %.0f s).", DefaultPersona().RebuffBefore.Seconds(), DefaultPersona().SongRebuffBefore.Seconds())
	line("")
	line("| Row | Roles | Level | Party | Rebuffs an hour | Regen seated | Rest today | No attack MP | and no toggles | and recast at expiry |")
	line("| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |")
	for _, class := range []int32{21, 50} {
		start, end, _ := rowSpan(class)
		for _, level := range []int32{start, (start + end) / 2, end} {
			for _, at := range budgetBuilds(d.travel.classes, class, level) {
				res := d.price(t, at, false)
				expiry := res
				expiry.up = d.budgetUpkeep(t, at, res.char, 0, 0)
				for _, members := range []int{0, budgetMembers} {
					noAttack := func(x budgetResult) float64 {
						f := x.fight
						if x.plainShare > 0 {
							f = x.plain
						}
						f.mp = 0
						s, _ := x.flows(f, budgetGap, x.stand, members).rest()
						return s
					}
					up := budgetRate(res.up.kept(members))
					line("| %s%s | %s | %d | %d | %.0f | %.0f | %s | %s | %s | %s |", res.row.name, res.where.mark(), roleNames(res.row.roles), level, members+1,
						3600*up, 3600*res.char.mp.seated, budgetPct(res.share(members)), budgetPct(noAttack(res)),
						budgetPct(noAttack(res.untoggled())), budgetPct(noAttack(expiry.untoggled())))
				}
			}
		}
	}
	return out.String()
}

// TestMPBudget keeps the tables of docs/mp-budget.md (FE2a, #1103).
func TestMPBudget(t *testing.T) {
	dir := os.Getenv("BOT_DATAPACK_XML")
	if dir == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	doc, err := os.ReadFile(mpBudgetFile)
	if err != nil {
		t.Fatal(err)
	}
	head, rest, ok := strings.Cut(string(doc), mpBudgetBegin)
	_, tail, ended := strings.Cut(rest, mpBudgetEnd)
	if !ok || !ended {
		t.Fatalf("%s: no %q ... %q markers", mpBudgetFile, mpBudgetBegin, mpBudgetEnd)
	}
	got := head + mpBudgetBegin + budgetTables(t, loadBudgetData(t, dir)) + mpBudgetEnd + tail
	if *updateMPBudget {
		if err := os.WriteFile(mpBudgetFile, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if got != string(doc) {
		t.Errorf("%s is stale: run with -update-mp-budget", mpBudgetFile)
	}
}

// TestMPBudgetBalance checks the rest share's arithmetic, which needs no
// datapack: what a row spends standing is what it brings back seated.
func TestMPBudgetBalance(t *testing.T) {
	flat := budgetRegen{seated: 3, standing: 2, running: 1}
	tests := []struct {
		name  string
		x     budget
		share float64
		rests float64
	}{
		{"regeneration covers the spend", budget{regen: flat, above: 300, kill: 10, gap: 10, perKill: 20}, 0, 0},
		// Spending 3.5 and regenerating 1.5 standing: 150 s of work on 300
		// MP, then 5 s of toggles (10 MP) and 290/3 s seated.
		{"a deficit", budget{regen: flat, above: 300, kill: 10, gap: 10, perKill: 70}, (5 + 290.0/3) / (150 + 5 + 290.0/3), 3600 / (150 + 5 + 290.0/3)},
		// A rest of 305/3 s is past the buff's 50 s period: it goes out once on
		// standing (150 MP), and the other 150 MP last 100 s at 3 - 1.5.
		{
			"a buff that lapses in the rest",
			budget{regen: flat, above: 300, kill: 10, gap: 10, buffs: []budgetBuff{{cost: 150, period: 50}}},
			(5 + 290.0/3) / (100 + 5 + 290.0/3), 3600 / (100 + 5 + 290.0/3),
		},
		{"buffs that take the whole refill", budget{regen: flat, above: 300, kill: 10, gap: 10, buffs: []budgetBuff{{cost: 400, period: 50}}}, 1, 3600 / (5 + 290.0/3)},
		// The toggles drain 4 over 200 MP of the refill, which takes 100/3 s
		// at a spend of 6; the 100 MP under them takes 50 s at 2.
		{
			"toggles off under their level",
			budget{regen: flat, above: 200, below: 100, kill: 10, gap: 10, perKill: 70, drain: 4},
			(5 + 290.0/3) / (100.0/3 + 50 + 5 + 290.0/3), 3600 / (100.0/3 + 50 + 5 + 290.0/3),
		},
		{"regeneration holds the MP over the sit level", budget{regen: flat, above: 200, below: 100, kill: 10, gap: 10, perKill: 20, drain: 4}, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			share, rests := tt.x.rest()
			if math.Abs(share-tt.share) > 1e-9 || math.Abs(rests-tt.rests) > 1e-9 {
				t.Errorf("rest = %v, %v, want %v, %v", share, rests, tt.share, tt.rests)
			}
		})
	}
}

// TestMPBudgetLevers checks, without the datapack, that a row names the
// lever of every role its build stands for.
func TestMPBudgetLevers(t *testing.T) {
	roles := []Role{RoleDamage, RoleSupport, RoleCrafter}
	tests := []struct {
		name   string
		member []budgetBuff
		want   string
	}{
		{"no buff on a member", nil, "damage: party rule; support, crafter: none (keeps its levels)"},
		{
			"a buff on a member",
			[]budgetBuff{{cost: 10, period: 1200}},
			"damage: party rule; support: party rule (buffer); crafter: none (keeps its levels)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := budgetResult{
				row:   budgetRow{roles: roles},
				char:  budgetChar{self: charmodel.Profile{MaxMP: 1000}, mp: budgetRegen{seated: 3, standing: 2, running: 1}},
				fight: budgetFight{kill: 10, mp: 100},
				up:    budgetUpkeep{member: tt.member},
				sit:   20, stand: 80,
			}
			if got := res.levers(); got != tt.want {
				t.Errorf("levers = %q, want %q", got, tt.want)
			}
		})
	}
	// Every role of a class is on exactly one of its builds.
	var got []Role
	for _, row := range budgetBuilds(nil, 15, 19) {
		got = append(got, row.roles...)
	}
	slices.Sort(got)
	slices.Sort(roles)
	if !slices.Equal(got, roles) {
		t.Errorf("roles of the builds = %v, want %v", got, roles)
	}
}
