package usemeter

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang/shared/skill/formulas"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/outcome"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// scrollOfEscape is the Scroll of Escape, an etc item of type SCROLL that
// grocers sell (botclient's scrollOfEscape).
const scrollOfEscape int32 = 736

// The use meter's decay and first estimate (botclient's constants).
const (
	// halfLife is how many minutes of fighting halve the weight of what the
	// meter saw before them.
	halfLife = 30.0
	// prior is how many minutes of fighting the first estimate weighs before
	// any fight; it decays with them like any other.
	prior = 5.0
	// castsPerMinute is the first estimate of a mystic's casts per minute of
	// fighting: one 4 s nuke at the base casting speed (formulas.AtkSpd) after
	// another.
	castsPerMinute = 15.0
)

// Weapon is a weapon the shots feature charges, in what the meter reads of it
// (botclient's weapon, which stays unexported): the shots it spends per attack
// or cast, how it swings, and the shot items that charge it and the one the
// bot buys. The shots feature fills one for each weapon of its list.
type Weapon struct {
	// Soulshots and Spiritshots are the shots one attack or cast charges.
	Soulshots, Spiritshots int
	// AtkSpd is the template's attack speed, 0 for none (the base speed).
	AtkSpd int
	// Swing is how it swings, Reuse what a bow waits after each shot (0 for
	// any other weapon).
	Swing botclient.SwingKind
	Reuse time.Duration
	// Shots are the shot templates that charge it (shotsFor) and Buy the one
	// the bot buys for it (buyShot), 0 for none.
	Shots []int32
	Buy   int32
}

// Hooks are what the meter reads from features above it (docs/new-brain.md
// section 5, the upward pairs of usemeter). Each is a fact of the feature that
// owns it, set by that feature's wire and read when it is called, not when the
// meter is wired: a feature above is wired after it. A nil one is that feature
// off, and its comment gives the answer then.
type Hooks struct {
	// Shots are the weapons the bot's shots are bought for: the wielded weapon
	// plus the gear errand's next one (shots' shotWeapons): none, so the
	// supplies hold no shots.
	Shots func() []Weapon
	// PrepArmed reports whether the town preparation gate holds, which buys up
	// to a target whatever is carried (supplytrip's townPrep.armed): false.
	PrepArmed func() bool
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Travel is the travel map: the weights, the shots and the merchants; nil
	// sizes nothing past the meter.
	Travel *botclient.TravelMap
	// Outcome is told the potions drunk in combat; nil is the stay record off.
	Outcome *outcome.Outcome
}

// Supply is a consumable the bot carries for a trip and its trip target. An
// extra one comes from SupplyPolicy.Extra.
type Supply struct {
	Item, Count int32
	Extra       bool
}

// Row is a purchase from a spawned merchant: Count of template Item.
type Row struct {
	Item, Count int32
}

// Meter is what the bot spends of each consumable per minute of fighting: a
// decayed average over the minutes it spent in combat. The brain goroutine owns
// it; time comes from the events' injected clock.
type Meter struct {
	w       *botclient.World
	p       *botclient.Persona
	travel  *botclient.TravelMap
	outcome *outcome.Outcome
	hooks   Hooks

	// at is the last event seen, fighting whether the bot was in combat since
	// then.
	at       time.Time
	fighting bool
	// fought are the minutes of fighting so far, minutes the same decayed, and
	// used the decayed count spent of each template.
	fought, minutes float64
	used            map[int32]float64
}

// New returns the meter of one bot.
func New(d Deps) *Meter {
	return &Meter{w: d.World, p: d.Persona, travel: d.Travel, outcome: d.Outcome}
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (m *Meter) Hooks() *Hooks {
	if m == nil {
		return nil
	}
	return &m.hooks
}

// active reports whether m has a world and a persona to meter by.
func (m *Meter) active() bool { return m != nil && m.w != nil && m.p != nil }

// Accrue adds the fighting between the last event and now: the handler of every
// event, before the world applies it.
func (m *Meter) Accrue(now time.Time) {
	if m == nil {
		return
	}
	if m.fighting && !m.at.IsZero() && now.After(m.at) {
		dt := now.Sub(m.at).Minutes()
		f := math.Exp2(-dt / halfLife)
		m.fought += dt
		m.minutes = m.minutes*f + dt
		for id, n := range m.used {
			m.used[id] = n * f
		}
	}
	m.at = now
}

// Fight sets the combat state that holds until the next event: the world
// applied the event, and the bot is in combat or not.
func (m *Meter) Fight() {
	if m.active() {
		m.fighting = m.w.Self.InCombat
	}
}

// spend counts n of template id spent.
func (m *Meter) spend(id, n int32) {
	if m.used == nil {
		m.used = make(map[int32]float64)
	}
	m.used[id] += float64(n)
}

// Spent feeds the meter with the shots and potions an InventoryUpdate in combat
// takes from the stacks the bot carries, before the world applies it, and tells
// the stay record of the potions.
func (m *Meter) Spent(u botclient.InventoryUpdate) {
	if !m.active() || !m.fighting {
		return
	}
	for _, c := range u.Changes {
		prev, had := m.w.Inventory.Items[c.Item.ObjectID]
		if !had || !m.metered(prev.TemplateID) {
			continue
		}
		switch c.State {
		case botclient.ItemModified:
			if c.Item.Count < prev.Count {
				m.spend(prev.TemplateID, prev.Count-c.Item.Count)
				m.outcome.Drank(prev.TemplateID, prev.Count-c.Item.Count)
			}
		case botclient.ItemRemoved:
			m.spend(prev.TemplateID, prev.Count)
			m.outcome.Drank(prev.TemplateID, prev.Count)
		}
	}
}

// metered reports whether the meter counts template id: a shot or a persona
// potion.
func (m *Meter) metered(id int32) bool {
	_, shot := view.ShotTable(m.travel)[id]
	return shot || slices.Contains(m.p.Potions, id)
}

// Fought is the minutes of fighting so far: 0 on a nil Meter.
func (m *Meter) Fought() float64 {
	if m == nil {
		return 0
	}
	return m.fought
}

// Minutes is the minutes of fighting the used counts are over, decayed: 0 on a
// nil Meter.
func (m *Meter) Minutes() float64 {
	if m == nil {
		return 0
	}
	return m.minutes
}

// Rate is what the bot spends per minute of fighting of templates ids
// together, est per minute standing in for the fighting not yet seen: est on a
// nil Meter, which has seen none.
func (m *Meter) Rate(ids []int32, est float64) float64 {
	if m == nil {
		return est
	}
	weight := prior * math.Exp2(-m.fought/halfLife)
	var used float64
	for _, id := range ids {
		used += m.used[id]
	}
	return (used + est*weight) / (m.minutes + weight)
}

// FirstShotRate is the first estimate of the shots weapon w spends per minute
// of fighting: its soulshots per attack at the attacks per minute its attack
// period gives (attackPeriod), or a mystic's spiritshots per cast at
// castsPerMinute. A template with no attack speed is taken at
// formulas.AttackSpeedBase. 0 on a nil Meter.
func (m *Meter) FirstShotRate(w Weapon) float64 {
	if !m.active() {
		return 0
	}
	if botclient.MysticClasses.Fits(m.w.Self.ClassID) {
		return float64(w.Spiritshots) * castsPerMinute
	}
	spd := w.AtkSpd
	if spd <= 0 {
		spd = formulas.AttackSpeedBase
	}
	return float64(w.Soulshots) * 60000 / float64(attackPeriod(w, spd))
}

// attackPeriod is the milliseconds between one attack of weapon w at attack
// speed spd and the next, which the server repeats at the end of the one before
// (attack/controller.go DoAttack): the attack time (formulas.TimeBetweenAttacks)
// for a single hit, three quarters of it for a dual (formulas.SwingTiming), and
// for a bow the attack time and the bow's reuse scaled by attack speed
// (formulas.BowReuse, finishBow).
func attackPeriod(w Weapon, spd int) int {
	millis := formulas.TimeBetweenAttacks(spd)
	switch w.Swing {
	case botclient.SwingDual:
		_, millis = formulas.SwingTiming(millis, true)
	case botclient.SwingBow:
		millis += formulas.BowReuse(int(w.Reuse.Milliseconds()), spd)
	}
	return millis
}

// ShotNeed is a trip's worth of the shots weapon w charges: 0 on a nil Meter.
func (m *Meter) ShotNeed(w Weapon) int32 {
	if !m.active() {
		return 0
	}
	return view.TripCount(m.p, m.Rate(w.Shots, m.FirstShotRate(w)))
}

// shotWeapons are the weapons the shots are bought for, none without the hook.
func (m *Meter) shotWeapons() []Weapon {
	if m.hooks.Shots == nil {
		return nil
	}
	return m.hooks.Shots()
}

// Targets are the trip targets before the weight clamp, in priority order: the
// shots of each weapon of Hooks.Shots, the HP potion (view.SupplyPotion), the
// Scrolls of Escape, the cures (view.SupplyCures), then the Extra ones by
// template id. A Restock row sets its item's to its Max, and ShotStock its Max
// for shots. Each is whole, whatever the load leaves room for. Nil on a nil
// Meter.
func (m *Meter) Targets() []Supply {
	if !m.active() {
		return nil
	}
	var out []Supply
	add := func(id, n int32, extra bool) {
		if id == 0 || slices.ContainsFunc(out, func(s Supply) bool { return s.Item == id }) {
			return
		}
		if r, ok := view.RestockOf(m.w, m.p, id); ok {
			n = r.Max
		}
		out = append(out, Supply{Item: id, Count: max(n, 0), Extra: extra})
	}
	st := view.ShotStock(m.w, m.p)
	for _, w := range m.shotWeapons() {
		n := st.Max
		if n == 0 {
			n = m.ShotNeed(w)
		}
		add(w.Buy, n, false)
	}
	if id := view.SupplyPotion(m.w, m.p, m.travel); id != 0 {
		add(id, view.TripCount(m.p, m.Rate(m.p.Potions, m.p.Supply.PotionsPerHour/60)), false)
	}
	if m.p.Supply.Escapes > 0 {
		add(scrollOfEscape, m.p.Supply.Escapes, false)
	}
	for _, id := range view.SupplyCures(m.w, m.p, m.travel) {
		add(id, m.p.PvP.CureStock, false)
	}
	if m.p.Supply.Extra != nil {
		extra := m.p.Supply.Extra(m.w)
		for _, id := range slices.Sorted(maps.Keys(extra)) {
			add(id, extra[id], true)
		}
	}
	return out
}

// Supplies are the trip targets in priority order (Targets), each clamped by
// the weight left under BuyLoad once the ones before it are carried
// (WeightCap).
func (m *Meter) Supplies() []Supply {
	out := m.Targets()
	room, capped := m.WeightCap(out)
	if !capped {
		return out
	}
	weights := m.travel.Weights()
	for i := range out {
		wt := weights[out[i].Item]
		if wt <= 0 {
			continue
		}
		out[i].Count = int32(min(int64(out[i].Count), max(room, 0)/int64(wt)))
		room -= int64(out[i].Count) * int64(wt)
	}
	return out
}

// Short is the weight of the supplies the bot still lacks: what each trip
// target (Targets, before the weight clamp) wants over what it carries. ok is
// false while the weight limit or the item weights are unknown, as for
// WeightCap.
func (m *Meter) Short() (short int64, ok bool) {
	if _, ok := m.WeightCap(nil); !ok {
		return 0, false
	}
	weights := m.travel.Weights()
	for _, s := range m.Targets() {
		short += int64(max(s.Count-view.Carried(m.w, s.Item), 0)) * int64(weights[s.Item])
	}
	return short, true
}

// WeightCap is the weight the supplies may take: BuyLoad percent of the weight
// limit, less the load of everything else carried. capped is false while the
// weight limit or the item weights are unknown.
func (m *Meter) WeightCap(supplies []Supply) (room int64, capped bool) {
	if !m.active() {
		return 0, false
	}
	s, self := &m.p.Supply, &m.w.Self
	if s.BuyLoad <= 0 || self.MaxLoad <= 0 || m.travel == nil || len(m.travel.Weights()) == 0 {
		return 0, false
	}
	weights := m.travel.Weights()
	room = int64(self.MaxLoad)*int64(s.BuyLoad)/100 - int64(self.Load)
	for _, sp := range supplies {
		room += int64(view.Carried(m.w, sp.Item)) * int64(weights[sp.Item])
	}
	return room, true
}

// TripTarget is how many of template id the bot carries for a trip (Supplies),
// 0 for one it carries none of. The clan crafter plan (M9) sizes its orders with
// it.
func (m *Meter) TripTarget(id int32) int32 {
	for _, s := range m.Supplies() {
		if s.Item == id {
			return s.Count
		}
	}
	return 0
}

// Wants are the HP potion, Scrolls of Escape and cures the shop errand buys
// (RefillRow). Shots are shots', and the Extra supplies extras', bought after
// the bot's own.
func (m *Meter) Wants() []Row {
	if !m.active() {
		return nil
	}
	var rows []Row
	potion, cures := view.SupplyPotion(m.w, m.p, m.travel), view.SupplyCures(m.w, m.p, m.travel)
	for _, s := range m.Supplies() {
		if s.Extra || s.Item != scrollOfEscape && s.Item != potion && !slices.Contains(cures, s.Item) {
			continue
		}
		if r, ok := m.RefillRow(s); ok {
			rows = append(rows, r)
		}
	}
	return rows
}

// RefillRow is the purchase of supply s from a spawned merchant: up to its trip
// target once fewer than Refill percent of it are carried. ok is false for one a
// Restock row buys instead.
func (m *Meter) RefillRow(s Supply) (Row, bool) {
	if !m.active() {
		return Row{}, false
	}
	if _, ok := view.RestockOf(m.w, m.p, s.Item); ok {
		return Row{}, false
	}
	if m.travel != nil && !m.travel.SpawnedSold()[s.Item] {
		return Row{}, false
	}
	if have := view.Carried(m.w, s.Item); m.Refills(have, s.Count) {
		return Row{Item: s.Item, Count: s.Count - have}, true
	}
	return Row{}, false
}

// Refills reports whether have carried of a trip target is low enough to buy up
// to it: under Refill percent of it, or under it at all while the town
// preparation gate holds.
func (m *Meter) Refills(have, target int32) bool {
	if !m.active() {
		return false
	}
	armed := m.hooks.PrepArmed != nil && m.hooks.PrepArmed()
	return target > have && (armed || int64(have)*100 < int64(target)*int64(m.p.Supply.Refill))
}
