package shots

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/usemeter"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Action is botclient's.
type Action = botclient.Action

// Weapon is what a weapon template charges: its crystal grade and how many
// soulshots and spiritshots an attack or cast spends, 0 for none. The server
// charges only a shot of the weapon's grade, and only into a weapon with room
// for its kind; blessed and plain spiritshots share the spiritshot room
// (character_attack_shots.go ChargeSoulshot, ChargeSpiritshot).
//
// AtkSpd is the template's attack speed, the use meter's first estimate, Swing
// how it swings and Reuse what a bow waits after each shot (0 for any other
// weapon). It is the value the present code calls weapon, copied from the travel
// map through its accessors.
type Weapon struct {
	Grade                  int32
	Soulshots, Spiritshots int
	AtkSpd                 int
	Swing                  botclient.SwingKind
	Reuse                  time.Duration
}

// Hooks are what shots reads from features above it (docs/new-brain.md section
// 5, the upward pairs of shots). Each is a fact of the feature that owns it, set
// by that feature's wire and read when it is called, not when shots is wired: a
// feature above is wired after it. A nil one is that feature off, and its comment
// gives the answer then.
type Hooks struct {
	// NextWeapon is the weapon the gear errand wears next (the shop's, D71 row
	// 20): the best carried weapon that beats the wielded one. A zero Item for
	// none, so the shots are bought for the wielded weapon only.
	NextWeapon func() botclient.Item
	// MarketPrices are the prices of the shots the sell stores of the market
	// list within the bot's cap (the market's listing cache, a price above 0
	// being a listing): none, so the market is no shot source.
	MarketPrices func() map[int32]int64
	// FallsBack reports whether carried item it is a weapon the gear errand
	// would wear over the wielded one once the carried shots it relies on run
	// out, or once the worn shadow weapon expires: it is kept, not junk (gear's
	// fallsBack). false: no weapon is kept to fall back to.
	FallsBack func(it botclient.Item) bool
}

// Deps is what New takes.
type Deps struct {
	World   *botclient.World
	Persona *botclient.Persona
	// Cfg is the brain's configuration: the travel map (the shot templates, the
	// weapons, the merchants) and the clan's craft board. Nil, or without a
	// travel map, is a bot without a datapack: the plain shots of the merchants
	// in sight.
	Cfg *botclient.BrainConfig
	// Meter sizes a trip's shots and the weight they may take; nil is the meter
	// off, no trip target.
	Meter *usemeter.Meter
}

// ask is an auto-use request the bot sent for a shot template: when, and
// whether it asked the template on.
type ask struct {
	at time.Time
	on bool
}

// Shots is the shots feature of one bot: the requests it sent and the templates
// it turned off itself. The brain's goroutine owns it.
type Shots struct {
	w      *botclient.World
	p      *botclient.Persona
	cfg    *botclient.BrainConfig
	travel *botclient.TravelMap
	meter  *usemeter.Meter
	hooks  Hooks

	// asked is the last auto-use request of each shot template. off are the
	// templates the bot itself turned auto use off (or the stadium stripped): a
	// marked template is asked on again when it is wanted, and the mark lasts
	// until the server reports it enabled (Enabled; the present brain's shotOff).
	asked map[int32]ask
	off   map[int32]bool
}

// New is the shots of the bot in d.World.
func New(d Deps) *Shots {
	s := &Shots{w: d.World, p: d.Persona, cfg: d.Cfg, meter: d.Meter, asked: make(map[int32]ask), off: make(map[int32]bool)}
	if d.Cfg != nil {
		s.travel = d.Cfg.Travel
	}
	return s
}

// Hooks are the hooks of the value, which the features above set in their own
// wire calls; nil on a nil receiver, the feature off, where there is nothing to
// set.
func (s *Shots) Hooks() *Hooks {
	if s == nil {
		return nil
	}
	return &s.hooks
}

// active reports whether s has a world and a persona to read.
func (s *Shots) active() bool { return s != nil && s.w != nil && s.p != nil }

// Sent is the hook "shotSent" of the sent list, for an ActAutoShot or an
// ActAutoShotOff: it records the request for shotRetry, and a request off
// remembers the template as one the bot turned off. Off: nothing.
func (s *Shots) Sent(a Action, now time.Time) {
	if !s.active() {
		return
	}
	switch a.Kind() {
	case botclient.ActAutoShot:
		s.asked[a.Item()] = ask{at: now, on: true}
	case botclient.ActAutoShotOff:
		s.asked[a.Item()] = ask{at: now}
		s.off[a.Item()] = true
	}
}

// Enabled is the handler "shotEnabled" of an ExAutoSoulShot: the server enabled
// the template, so it is no longer one the bot turned off. Off: nothing.
func (s *Shots) Enabled(e botclient.ExAutoSoulShot) {
	if s != nil && e.Enabled {
		delete(s.off, e.TemplateID)
	}
}

// Disabled marks shot template id as one the bot has off, which the stadium's
// strip of the shots does (olympiad): the rule asks a marked template on again
// when the bot wants it, and the mark lasts until the server reports it enabled
// (Enabled). Off: nothing.
func (s *Shots) Disabled(id int32) {
	if s != nil {
		s.off[id] = true
	}
}

// Rule turns auto use on for the shot template the wielded weapon wants (Use),
// and off for any other the server has on: the server keeps a mismatched
// template on and stays silent on its failed charges (network/item_shot_use.go
// replyShotRejection). A template the server disabled (its stock ran out) stays
// off until a new stack arrives, one the bot disabled is turned on again when
// wanted. One toggle per template goes out per change of what the bot wants,
// repeated only when the server left it unanswered for view.ShotRetry
// (handleAutoSoulShot, network/inventory.go); the frame pacer bounds the rest.
// Off, or with Persona.AutoShots unset: no match.
func (s *Shots) Rule(now time.Time) (Action, bool) {
	if !s.active() || !s.p.AutoShots {
		return Action{}, false
	}
	inv := &s.w.Inventory
	// Only a repeat of the last request for a template, the same way, waits.
	ready := func(id int32, on bool) bool {
		a, asked := s.asked[id]
		return !asked || a.on != on || now.Sub(a.at) >= view.ShotRetry
	}
	use := s.Use()
	if on, known := inv.AutoShots[use]; use != 0 && (!known || !on && s.off[use]) && ready(use, true) {
		return view.AutoShotAction(use, true), true
	}
	for _, id := range slices.Sorted(maps.Keys(inv.AutoShots)) {
		if inv.AutoShots[id] && id != use && ready(id, false) {
			return view.AutoShotAction(id, false), true
		}
	}
	return Action{}, false
}

// Table is the shot templates the bot knows: the travel map's, else the
// builtin ones. Off: none.
func (s *Shots) Table() map[int32]botclient.ShotItem {
	if !s.active() {
		return nil
	}
	return view.ShotTable(s.travel)
}

// WeaponOf is what weapon template id charges. Without a weapon index (no
// datapack) it is taken as a no-grade weapon with room for both kinds: shots of
// a grade the bot cannot look up are never wanted. Off: a weapon charging
// nothing.
func (s *Shots) WeaponOf(id int32) Weapon {
	if !s.active() {
		return Weapon{}
	}
	if s.travel == nil || len(s.travel.Weapons()) == 0 {
		return Weapon{Soulshots: 1, Spiritshots: 1}
	}
	t := s.travel.Weapons()[id]
	return Weapon{Grade: t.Grade(), Soulshots: t.Soulshots(), Spiritshots: t.Spiritshots(), AtkSpd: t.AtkSpd(), Swing: t.Swing(), Reuse: t.Reuse()}
}

// Kinds are the shot kinds the bot's class shoots, the preferred first: blessed
// then plain spiritshots for a mystic, soulshots otherwise. Off: none.
func (s *Shots) Kinds() []datapack.EtcKind {
	if !s.active() {
		return nil
	}
	if botclient.MysticClasses.Fits(s.w.Self.ClassID) {
		return []datapack.EtcKind{datapack.EtcBlessedSpiritshot, datapack.EtcSpiritshot}
	}
	return []datapack.EtcKind{datapack.EtcSoulshot}
}

// ShotsFor are the shot templates weapon w charges for the bot's class: of its
// kinds and w's grade, when w has room for them; the beginners' first, then by
// kind preference, then by id. None for a weapon without room. Off: none.
func (s *Shots) ShotsFor(w Weapon) []int32 {
	kinds := s.Kinds()
	if len(kinds) == 0 {
		return nil
	}
	room := w.Soulshots
	if kinds[0] != datapack.EtcSoulshot {
		room = w.Spiritshots
	}
	if room <= 0 {
		return nil
	}
	table := s.Table()
	var ids []int32
	for id, it := range table {
		if int32(it.Grade()) == w.Grade && slices.Contains(kinds, it.Kind()) {
			ids = append(ids, id)
		}
	}
	rank := func(beginner bool) int {
		if beginner {
			return 0
		}
		return 1
	}
	slices.SortFunc(ids, func(x, y int32) int {
		a, c := table[x], table[y]
		return cmp.Or(cmp.Compare(rank(a.Beginner()), rank(c.Beginner())), cmp.Compare(slices.Index(kinds, a.Kind()), slices.Index(kinds, c.Kind())), cmp.Compare(x, y))
	})
	return ids
}

// Fires reports whether weapon w fires the shots the wielded weapon does, so the
// same stock charges either. Off, or with nothing wielded: false.
func (s *Shots) Fires(w Weapon) bool {
	ww, ok := s.Worn()
	return ok && slices.Equal(s.ShotsFor(ww), s.ShotsFor(w))
}

// Worn is the weapon the bot wields; ok false when it wields none. It reads the
// raw equipment, as the gear model does, never the scored one. Off: none.
func (s *Shots) Worn() (Weapon, bool) {
	if !s.active() {
		return Weapon{}, false
	}
	var w botclient.Worn
	for _, it := range s.w.Inventory.Items {
		w.PutEquipped(it)
	}
	it := w.Weapon()
	if it.ObjectID == 0 {
		return Weapon{}, false
	}
	return s.WeaponOf(it.TemplateID), true
}

// Weapons are the weapons whose shots the bot uses or will: the one it wields
// and the one the gear errand wears next (Hooks.NextWeapon). Off: none.
func (s *Shots) Weapons() []Weapon {
	var out []Weapon
	if w, ok := s.Worn(); ok {
		out = append(out, w)
	}
	if s.active() && s.hooks.NextWeapon != nil {
		if it := s.hooks.NextWeapon(); it.ObjectID != 0 {
			out = append(out, s.WeaponOf(it.TemplateID))
		}
	}
	return out
}

// Meter is Weapons as the use meter reads them, each with the shots that charge
// it and the one the bot buys: the value of usemeter.Hooks.Shots. Off: none.
func (s *Shots) Meter() []usemeter.Weapon {
	var out []usemeter.Weapon
	for _, w := range s.Weapons() {
		out = append(out, s.meterWeapon(w, s.BuyShot(w)))
	}
	return out
}

// meterWeapon is w as the meter reads it, buying shot template buy.
func (s *Shots) meterWeapon(w Weapon, buy int32) usemeter.Weapon {
	return usemeter.Weapon{
		Soulshots: w.Soulshots, Spiritshots: w.Spiritshots, AtkSpd: w.AtkSpd, Swing: w.Swing, Reuse: w.Reuse,
		Shots: s.ShotsFor(w), Buy: buy,
	}
}

// Sourced reports whether a shot source has shot template id: a spawned
// merchant of the travel map, the clan crafters of a clan member (a grade some
// crafter makes now), or the sell stores of the market once a listing is known
// (Hooks.MarketPrices), neither of the last two for a beginner's shot. Without a
// travel map there is no source. Off: false.
func (s *Shots) Sourced(id int32) bool {
	if !s.active() || s.travel == nil {
		return false
	}
	if s.travel.SpawnedSold()[id] {
		return true
	}
	it, known := s.Table()[id]
	if !known || it.Beginner() {
		return false
	}
	if slices.Contains(view.MemberShotGrades(s.w, s.p, s.cfg), int(it.Grade())) {
		return true
	}
	return s.hooks.MarketPrices != nil && s.hooks.MarketPrices()[id] > 0
}

// Carried is how many shots weapon w charges the bot carries. Off: 0.
func (s *Shots) Carried(w Weapon) int32 {
	if !s.active() {
		return 0
	}
	var n int32
	for _, id := range s.ShotsFor(w) {
		n += view.Carried(s.w, id)
	}
	return n
}

// Target is how many shots weapon w charges the bot carries before they alone
// back it (Backed): the Min of a ShotStock the persona sets, else the Max of a
// Restock row for the shot it buys (BuyShot) or a trip's worth of them (the
// meter's ShotNeed), clamped by the weight left under SupplyPolicy.BuyLoad as if
// they came first (the meter's WeightCap). Off: 0.
func (s *Shots) Target(w Weapon) int32 {
	if !s.active() {
		return 0
	}
	if st := view.ShotStock(s.w, s.p); st.Max > 0 {
		return st.Min
	}
	var n int32
	if r, ok := view.RestockOf(s.w, s.p, s.BuyShot(w)); ok {
		n = r.Max
	} else {
		n = s.meter.ShotNeed(s.meterWeapon(w, 0))
	}
	return s.fit(s.ShotsFor(w), n)
}

// fit is n shots of the templates ids, at most as many as the weight left under
// SupplyPolicy.BuyLoad holds as if they came first (the meter's WeightCap).
func (s *Shots) fit(ids []int32, n int32) int32 {
	sup := make([]usemeter.Supply, len(ids))
	for i, id := range ids {
		sup[i] = usemeter.Supply{Item: id}
	}
	room, capped := s.meter.WeightCap(sup)
	if !capped {
		return n
	}
	var wt int32
	for _, id := range ids {
		wt = max(wt, s.travel.Weights()[id])
	}
	if wt <= 0 {
		return n
	}
	return int32(min(int64(n), max(room, 0)/int64(wt)))
}

// Backed reports whether the bot can keep weapon w charged: a shot source has a
// shot w charges, or, when carried is set, the bot carries enough of them.
// Enough is Target to switch to shots the wielded weapon does not fire, so a few
// looted shots do not back a weapon, and any for a weapon firing the wielded
// weapon's shots, so the bot fires the stack it switched for to the last shot
// before it switches back, and a better weapon firing the same shots still beats
// the wielded one. Off: false.
func (s *Shots) Backed(w Weapon, carried bool) bool {
	if !s.active() {
		return false
	}
	ids := s.ShotsFor(w)
	if slices.ContainsFunc(ids, s.Sourced) {
		return true
	}
	have := s.Carried(w)
	if !carried || have == 0 {
		return false
	}
	if have >= s.Target(w) {
		return true
	}
	return s.Fires(w)
}

// CarriedOnly reports whether the weapon of template id is charged only by the
// shots the bot carries: no shot source has its shots. A bot without a travel
// map, or a weapon the travel map does not index, is never carried only. Off:
// false.
func (s *Shots) CarriedOnly(id int32) bool {
	if !s.active() || id == 0 || s.travel == nil {
		return false
	}
	if _, ok := s.travel.Weapons()[id]; !ok {
		return false
	}
	w := s.WeaponOf(id)
	return s.Backed(w, true) && !s.Backed(w, false)
}

// Use is the shot template whose auto use the wielded weapon wants: the first
// carried of ShotsFor's, so beginners' shots go first; 0 for none. Off: 0.
func (s *Shots) Use() int32 {
	w, ok := s.Worn()
	if !ok {
		return 0
	}
	for _, id := range s.ShotsFor(w) {
		if view.Carried(s.w, id) > 0 {
			return id
		}
	}
	return 0
}

// BuyShot is the shot template the shop errand buys for weapon w: the first of
// ShotsFor's a shot source has, beginners' shots aside, so a mystic buys blessed
// spiritshots where it can and plain ones otherwise. Without a travel map it is
// the plain one, as merchants in sight sell. Off: 0.
func (s *Shots) BuyShot(w Weapon) int32 {
	if !s.active() {
		return 0
	}
	table := s.Table()
	var last int32
	for _, id := range s.ShotsFor(w) {
		if table[id].Beginner() {
			continue
		}
		if s.Sourced(id) {
			return id
		}
		last = id
	}
	if s.travel == nil {
		return last
	}
	return 0
}

// Wants are the shots the shop errand buys: per weapon of Weapons, its BuyShot up
// to the stock's Max once fewer than Min of the shots it charges are carried,
// when the persona sets a ShotStock (ShopPolicy.Soulshots or Spiritshots); else
// up to their trip target (the meter's Supplies) once fewer than
// SupplyPolicy.Refill percent of it are carried, unless a Restock row buys them.
// Off: none.
func (s *Shots) Wants() []usemeter.Row {
	if !s.active() {
		return nil
	}
	st := view.ShotStock(s.w, s.p)
	var rows []usemeter.Row
	var sup []usemeter.Supply
	for _, w := range s.Weapons() {
		id := s.BuyShot(w)
		if id == 0 || slices.ContainsFunc(rows, func(r usemeter.Row) bool { return r.Item == id }) {
			continue
		}
		have := s.Carried(w)
		if st.Max > 0 {
			if have < st.Min && st.Max > have {
				rows = append(rows, usemeter.Row{Item: id, Count: st.Max - have})
			}
			continue
		}
		if _, ok := view.RestockOf(s.w, s.p, id); ok {
			continue
		}
		if sup == nil {
			sup = s.meter.Supplies()
		}
		i := slices.IndexFunc(sup, func(t usemeter.Supply) bool { return t.Item == id })
		if i >= 0 && s.meter.Refills(have, sup[i].Count) {
			rows = append(rows, usemeter.Row{Item: id, Count: sup[i].Count - have})
		}
	}
	return rows
}

// Usable reports whether shot template id is one the wielded weapon or the one
// worn next charges. Off: false.
func (s *Shots) Usable(id int32) bool {
	return slices.ContainsFunc(s.Weapons(), func(w Weapon) bool { return slices.Contains(s.ShotsFor(w), id) })
}

// Keeps reports whether the bot keeps shot template id rather than sell it: a
// beginner's shot, which no merchant buys, one a weapon of Weapons charges, or
// one a weapon kept to fall back to does (Hooks.FallsBack). Every other shot is
// junk. Off: false.
func (s *Shots) Keeps(id int32) bool {
	if !s.active() {
		return false
	}
	if s.Table()[id].Beginner() || s.Usable(id) {
		return true
	}
	if s.hooks.FallsBack == nil {
		return false
	}
	for _, it := range s.w.Inventory.Items {
		if s.hooks.FallsBack(it) && slices.Contains(s.ShotsFor(s.WeaponOf(it.TemplateID)), id) {
			return true
		}
	}
	return false
}
