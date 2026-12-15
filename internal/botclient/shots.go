package botclient

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// shotItem is a player's shot template: its kind, crystal grade, and
// whether it is a beginner's shot, which no merchant buys back.
type shotItem struct {
	kind     datapack.EtcKind
	grade    int32
	beginner bool
}

// builtinShots are the soulshots, spiritshots and blessed spiritshots of
// every grade, the beginners' ones included (aCis_datapack/data/xml/items):
// the shot table of a bot without a datapack.
var builtinShots = map[int32]shotItem{
	5789: {datapack.EtcSoulshot, 0, true}, soulshotNoGrade: {datapack.EtcSoulshot, 0, false},
	1463: {datapack.EtcSoulshot, 1, false}, 1464: {datapack.EtcSoulshot, 2, false},
	1465: {datapack.EtcSoulshot, 3, false}, 1466: {datapack.EtcSoulshot, 4, false},
	1467: {datapack.EtcSoulshot, 5, false},
	5790: {datapack.EtcSpiritshot, 0, true}, spiritshotNoGrade: {datapack.EtcSpiritshot, 0, false},
	2510: {datapack.EtcSpiritshot, 1, false}, 2511: {datapack.EtcSpiritshot, 2, false},
	2512: {datapack.EtcSpiritshot, 3, false}, 2513: {datapack.EtcSpiritshot, 4, false},
	2514: {datapack.EtcSpiritshot, 5, false},
	3947: {datapack.EtcBlessedSpiritshot, 0, false}, 3948: {datapack.EtcBlessedSpiritshot, 1, false},
	3949: {datapack.EtcBlessedSpiritshot, 2, false}, 3950: {datapack.EtcBlessedSpiritshot, 3, false},
	3951: {datapack.EtcBlessedSpiritshot, 4, false}, 3952: {datapack.EtcBlessedSpiritshot, 5, false},
}

// weapon is what a weapon template charges: its crystal grade and how many
// soulshots and spiritshots an attack or cast spends, 0 for none. The
// server charges only a shot of the weapon's grade, and only into a weapon
// with room for its kind; blessed and plain spiritshots share the
// spiritshot room (character_attack_shots.go ChargeSoulshot,
// ChargeSpiritshot).
//
// atkSpd is the template's attack speed, the use meter's first estimate
// (firstShotRate), swing how it swings (swingTime) and reuse what a bow waits
// after each shot (Item.Reuse; 0 for any other weapon).
type weapon struct {
	grade                  int32
	soulshots, spiritshots int
	atkSpd                 int
	swing                  swingKind
	reuse                  time.Duration
}

// indexWeapons indexes every weapon template of items by what it charges.
func indexWeapons(items map[int32]datapack.Item) map[int32]weapon {
	out := make(map[int32]weapon)
	for id, it := range items {
		if it.Type == "Weapon" {
			out[id] = weapon{grade: int32(it.Grade), soulshots: it.Soulshots, spiritshots: it.Spiritshots, atkSpd: int(it.Stats.PAtkSpd), swing: swingKindOf(it), reuse: it.Reuse}
		}
	}
	return out
}

// spawnedSold is the set of items the lists of the spawned NPCs of shops
// sell. The travel map indexes the lists of NPCs without a spawn too, and
// one of them, the Sales Cat's, is the only one selling D-grade shots.
func spawnedSold(shops map[int32][]shopList, spawns map[int32][]Point) map[int32]bool {
	out := make(map[int32]bool)
	for npc, lists := range shops {
		if len(spawns[npc]) == 0 {
			continue
		}
		for _, l := range lists {
			for _, p := range l.products {
				out[p.ItemID] = true
			}
		}
	}
	return out
}

// shotSource is where the bot gets more of a shot template than it
// carries: the merchants of the travel map, the clan crafters of a clan
// member (clanShots), and the sell stores of the market (marketShots).
type shotSource interface {
	sellsShot(id int32) bool
}

// sellsShot reports whether a spawned merchant sells shot template id.
func (m *TravelMap) sellsShot(id int32) bool { return m.spawnedSold[id] }

// marketShots is the market as a shot source (#879): a shot a sell store
// lists within the bot's price cap, by its market price (marketPrice): the
// listing cache of the stores the bot read in sight and of the market
// board's sell listings in every registry town, a listing gone held for
// MarketPolicy.ListingTTL. It is the reach the gear plan prices store-only
// gear by, and the market errand buys the shot there (marketWants, through
// supplies). No spawned merchant sells D-grade or better shots: the
// workshops' crafts are their source (docs/crafter-market.md section 4).
type marketShots struct {
	prices map[int32]int64
	table  map[int32]shotItem
}

func (m marketShots) sellsShot(id int32) bool {
	s, ok := m.table[id]
	return ok && !s.beginner && m.prices[id] > 0
}

// shotSources are the bot's shot sources: the travel map's merchants,
// then, for a clan member, the grades its clan's crafters make now, then
// the market's sell stores once a listing is known.
func (b *Brain) shotSources() []shotSource {
	if b.cfg.Travel == nil {
		return nil
	}
	out := []shotSource{b.cfg.Travel}
	if g := b.memberShotGrades(); len(g) > 0 {
		out = append(out, clanShots{grades: g, table: b.shotTable()})
	}
	if p := b.listings.prices; len(p) > 0 {
		out = append(out, marketShots{prices: p, table: b.shotTable()})
	}
	return out
}

// sourced reports whether a shot source has shot template id.
func (b *Brain) sourced(id int32) bool {
	return slices.ContainsFunc(b.shotSources(), func(s shotSource) bool { return s.sellsShot(id) })
}

// shotTable is the travel map's shot templates; builtinShots without one.
func (b *Brain) shotTable() map[int32]shotItem {
	if b.cfg.Travel != nil && len(b.cfg.Travel.shots) > 0 {
		return b.cfg.Travel.shots
	}
	return builtinShots
}

// weaponOf is what weapon template id charges. Without a weapon index (no
// datapack) it is taken as a no-grade weapon with room for both kinds:
// shots of a grade the bot cannot look up are never wanted.
func (b *Brain) weaponOf(id int32) weapon {
	if b.cfg.Travel == nil || len(b.cfg.Travel.weapons) == 0 {
		return weapon{soulshots: 1, spiritshots: 1}
	}
	return b.cfg.Travel.weapons[id]
}

// shotKindsOf are the shot kinds the bot's class shoots, the preferred
// first: blessed then plain spiritshots for a mystic, soulshots otherwise.
func (b *Brain) shotKindsOf() []datapack.EtcKind {
	if slices.Contains(mysticClasses, b.world.Self.ClassID) {
		return []datapack.EtcKind{datapack.EtcBlessedSpiritshot, datapack.EtcSpiritshot}
	}
	return []datapack.EtcKind{datapack.EtcSoulshot}
}

// shotsFor are the shot templates weapon w charges for the bot's class:
// of its kinds and w's grade, when w has room for them; the beginners'
// first, then by kind preference, then by id. None for a weapon without
// room.
func (b *Brain) shotsFor(w weapon) []int32 {
	kinds := b.shotKindsOf()
	room := w.soulshots
	if kinds[0] != datapack.EtcSoulshot {
		room = w.spiritshots
	}
	if room <= 0 {
		return nil
	}
	table := b.shotTable()
	var ids []int32
	for id, s := range table {
		if s.grade == w.grade && slices.Contains(kinds, s.kind) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(x, y int32) int {
		a, c := table[x], table[y]
		return cmp.Or(-cmpBool(a.beginner, c.beginner), cmp.Compare(slices.Index(kinds, a.kind), slices.Index(kinds, c.kind)), cmp.Compare(x, y))
	})
	return ids
}

// shotStock is the restock of the bot's class's shot kind
// (ShopPolicy.Soulshots or Spiritshots).
func (b *Brain) shotStock() ShotStock {
	if slices.Contains(mysticClasses, b.world.Self.ClassID) {
		return b.persona.Shop.Spiritshots
	}
	return b.persona.Shop.Soulshots
}

// shotTarget is how many shots weapon w charges the bot carries before
// they alone back it (shotsBacked): the Min of a ShotStock the persona
// sets, else the Max of a Restock row for the shot it buys (buyShot) or a
// trip's worth of them (shotNeed), clamped by the weight left under
// SupplyPolicy.BuyLoad as if they came first (supplies).
func (b *Brain) shotTarget(w weapon) int32 {
	if st := b.shotStock(); st.Max > 0 {
		return st.Min
	}
	var n int32
	if r, ok := b.restockOf(b.buyShot(w)); ok {
		n = r.Max
	} else {
		n = b.shotNeed(w)
	}
	ids := b.shotsFor(w)
	sup := make([]supply, len(ids))
	for i, id := range ids {
		sup[i] = supply{item: id}
	}
	room, capped := b.weightCap(sup)
	if !capped {
		return n
	}
	var wt int32
	for _, id := range ids {
		wt = max(wt, b.cfg.Travel.weights[id])
	}
	if wt <= 0 {
		return n
	}
	return int32(min(int64(n), max(room, 0)/int64(wt)))
}

// carriedShots is how many shots weapon w charges the bot carries.
func (b *Brain) carriedShots(w weapon) int32 {
	var n int32
	for _, id := range b.shotsFor(w) {
		n += b.carried(id)
	}
	return n
}

// shotsBacked reports whether the bot can keep weapon w charged: a shot
// source has a shot w charges, or, when carried is set, the bot carries
// enough of them. Enough is shotTarget to switch to shots the wielded
// weapon does not fire, so a few looted shots do not back a weapon, and any
// for a weapon firing the wielded weapon's shots, so the bot fires the
// stack it switched for to the last shot before it switches back, and a
// better weapon firing the same shots still beats the wielded one.
func (b *Brain) shotsBacked(w weapon, carried bool) bool {
	ids := b.shotsFor(w)
	if slices.ContainsFunc(ids, b.sourced) {
		return true
	}
	have := b.carriedShots(w)
	if !carried || have == 0 {
		return false
	}
	if have >= b.shotTarget(w) {
		return true
	}
	ww, ok := b.wornWeapon()
	return ok && slices.Equal(b.shotsFor(ww), ids)
}

// shotIn is the shot the gear model v charges the weapon of arrangement w
// with (GearPolicy.ShotFactor): none with the factor at 1 or less, for a
// weapon the bot cannot keep charged (shotsBacked, the shots it carries
// counting when carried is set), or for one whose shots do nothing for
// what the model values the bot by (gearRole): a soulshot charges a
// physical attack, a spiritshot a magic one or a heal, and nothing a
// tank's survival (shotValues weighs a tank's weapons, so a PvP fighter
// charged too would count the shot twice). Else a soulshot, or
// for a mystic a blessed spiritshot when one of the weapon's is sourced or,
// with carried, carried, and a plain spiritshot (charmodel.Soulshot)
// otherwise.
func (b *Brain) shotIn(v *gearModel, w *worn, carried bool) charmodel.Shot {
	id := w[slotWeapon].TemplateID
	if id == 0 || v.tank || b.persona.Gear.ShotFactor <= 1 || b.cfg.Travel == nil {
		return charmodel.NoShot
	}
	wp, ok := b.cfg.Travel.weapons[id]
	if !ok || !b.shotsBacked(wp, carried) {
		return charmodel.NoShot
	}
	magic := v.role.Kind == charmodel.Support || v.role.Attack.Magic
	if spirit := b.shotKindsOf()[0] != datapack.EtcSoulshot; spirit != magic {
		return charmodel.NoShot
	}
	if !magic {
		return charmodel.Soulshot
	}
	table := b.shotTable()
	for _, s := range b.shotsFor(wp) {
		if table[s].kind == datapack.EtcBlessedSpiritshot && (b.sourced(s) || carried && b.carried(s) > 0) {
			return charmodel.BlessedSpiritshot
		}
	}
	return charmodel.Soulshot
}

// shotValues are the values beats compares for weapon template id against
// the wielded cur, gain and value, where the scores cannot see a shot:
// without the gear model (valuer nil), whose StatWeights scores know no
// shots, and for a tank, whose model values how long it lasts alone
// (gearRole), its damage unseen. The weapon's score (gs for id, cs for
// cur) of the one of the two the bot can keep charged (shotsBacked,
// carried shots counting when carried is set) is multiplied by the shot
// factor (GearPolicy.ShotFactor) when the other is not. Between two it can
// keep charged, or two it cannot, the values stay as they are, so the
// factor never shifts a choice shots do not tell apart, such as a
// two-handed weapon against a one-handed one and its shield. For any other
// role the model's scores already value each weapon charged with its shot
// (pieceScore, shotIn), and the values stay as they are.
func (b *Brain) shotValues(id, cur int32, gs, cs, gain, value float64, carried bool) (float64, float64) {
	f := b.persona.Gear.ShotFactor
	if v := b.valuer(); f <= 1 || v != nil && !v.tank {
		return gain, value
	}
	backed := func(id int32) bool {
		w, ok := b.cfg.Travel.weapons[id]
		return ok && b.shotsBacked(w, carried)
	}
	switch gb, cb := backed(id), backed(cur); {
	case gb && !cb:
		gain += gs * (f - 1)
	case cb && !gb:
		value += cs * (f - 1)
	}
	return gain, value
}

// wornWeapon is the weapon the bot wields; ok false when it wields none.
// It reads the raw equipment (rawWorn), never worn: the weapon slot is no
// pair, and worn scores the earring and ring pairs (paired, pieceScore),
// whose weapon charge reads wornWeapon (shotIn, shotsBacked), so worn here
// recursed without end (#1078).
func (b *Brain) wornWeapon() (weapon, bool) {
	it := b.rawWorn()[slotWeapon]
	if it.ObjectID == 0 {
		return weapon{}, false
	}
	return b.weaponOf(it.TemplateID), true
}

// shotWeapons are the weapons whose shots the bot uses or will: the one it
// wields and the one the gear errand wears next (nextWeapon).
func (b *Brain) shotWeapons() []weapon {
	var out []weapon
	if w, ok := b.wornWeapon(); ok {
		out = append(out, w)
	}
	if it := b.nextWeapon(); it.ObjectID != 0 {
		out = append(out, b.weaponOf(it.TemplateID))
	}
	return out
}

// useShot is the shot template whose auto use the wielded weapon wants:
// the first carried of shotsFor's, so beginners' shots go first; 0 for
// none.
func (b *Brain) useShot() int32 {
	w, ok := b.wornWeapon()
	if !ok {
		return 0
	}
	for _, id := range b.shotsFor(w) {
		if b.carried(id) > 0 {
			return id
		}
	}
	return 0
}

// buyShot is the shot template the shop errand buys for weapon w: the
// first of shotsFor's a shot source has, beginners' shots aside, so a
// mystic buys blessed spiritshots where it can and plain ones otherwise.
// Without a travel map it is the plain one, as merchants in sight sell.
func (b *Brain) buyShot(w weapon) int32 {
	table := b.shotTable()
	var last int32
	for _, id := range b.shotsFor(w) {
		if table[id].beginner {
			continue
		}
		if b.sourced(id) {
			return id
		}
		last = id
	}
	if b.cfg.Travel == nil {
		return last
	}
	return 0
}

// shotWants are the shots the shop errand buys: per weapon of
// shotWeapons, its buyShot up to the stock's Max once fewer than Min of the
// shots it charges are carried, when the persona sets a ShotStock
// (ShopPolicy.Soulshots or Spiritshots); else up to their trip target
// (supplies) once fewer than SupplyPolicy.Refill percent of it are
// carried, unless a Restock row buys them.
func (b *Brain) shotWants() []buyRow {
	st := b.shotStock()
	var rows []buyRow
	var sup []supply
	for _, w := range b.shotWeapons() {
		id := b.buyShot(w)
		if id == 0 || slices.ContainsFunc(rows, func(r buyRow) bool { return r.Item == id }) {
			continue
		}
		have := b.carriedShots(w)
		if st.Max > 0 {
			if have < st.Min && st.Max > have {
				rows = append(rows, buyRow{Item: id, Count: st.Max - have})
			}
			continue
		}
		if _, ok := b.restockOf(id); ok {
			continue
		}
		if sup == nil {
			sup = b.supplies()
		}
		i := slices.IndexFunc(sup, func(s supply) bool { return s.item == id })
		if i >= 0 && b.refills(have, sup[i].count) {
			rows = append(rows, buyRow{Item: id, Count: sup[i].count - have})
		}
	}
	return rows
}

// usableShot reports whether shot template id is one the wielded weapon
// or the one worn next charges.
func (b *Brain) usableShot(id int32) bool {
	return slices.ContainsFunc(b.shotWeapons(), func(w weapon) bool { return slices.Contains(b.shotsFor(w), id) })
}

// keepsShot reports whether the bot keeps shot template id rather than
// sell it: a beginner's shot, which no merchant buys, one a weapon of
// shotWeapons charges, or one a weapon kept to fall back to does
// (fallsBack). Every other shot is junk.
func (b *Brain) keepsShot(id int32) bool {
	if b.shotTable()[id].beginner || b.usableShot(id) {
		return true
	}
	w := b.worn()
	for _, it := range b.world.Inventory.Items {
		if b.fallsBack(it, &w) && slices.Contains(b.shotsFor(b.weaponOf(it.TemplateID)), id) {
			return true
		}
	}
	return false
}

// carriedOnly reports whether the wielded weapon in w is charged only by
// the shots the bot carries: no shot source has its shots.
func (b *Brain) carriedOnly(w *worn) bool {
	cur := w[slotWeapon]
	if cur.ObjectID == 0 || b.cfg.Travel == nil {
		return false
	}
	wp, ok := b.cfg.Travel.weapons[cur.TemplateID]
	return ok && b.shotsBacked(wp, true) && !b.shotsBacked(wp, false)
}

// fallsBack reports whether carried item it is a weapon the gear errand
// would wear over w once the carried shots the wielded weapon relies on
// run out (carriedOnly), or once the worn shadow weapon expires (the one it
// replaced, keptWeapon): it is kept, not junk, so the bot switches back.
func (b *Brain) fallsBack(it Item, w *worn) bool {
	g, ok := b.gearItem(it.TemplateID)
	if !ok || slotOf(g.part) != slotWeapon || it.Equipped || it.Augmentation != 0 || !b.persona.Gear.Equip || b.hold(it).NoWear {
		return false
	}
	if b.isShadow(w[slotWeapon].TemplateID) {
		return it.ObjectID == b.keptWeapon(w).ObjectID
	}
	if !b.carriedOnly(w) {
		return false
	}
	return b.beatsBy(it, w, false)
}

// shotAsk is an auto-use request the bot sent for a shot template: when,
// and whether it asked the template on.
type shotAsk struct {
	at time.Time
	on bool
}

// ruleShots turns auto use on for the shot template the wielded weapon
// wants (useShot), and off for any other the server has on: the server
// keeps a mismatched template on and stays silent on its failed charges
// (network/item_shot_use.go replyShotRejection). A template the server
// disabled (its stock ran out) stays off until a new stack arrives, one
// the bot disabled is turned on again when wanted. One toggle per template
// goes out per change of what the bot wants, repeated only when the server
// left it unanswered for shotRetry (handleAutoSoulShot,
// network/inventory.go); the frame pacer bounds the rest.
func (b *Brain) ruleShots(now time.Time) (Action, bool) {
	if !b.persona.AutoShots {
		return Action{}, false
	}
	inv := &b.world.Inventory
	// Only a repeat of the last request for a template, the same way,
	// waits for shotRetry.
	ready := func(id int32, on bool) bool {
		a, asked := b.shotAsked[id]
		return !asked || a.on != on || now.Sub(a.at) >= shotRetry
	}
	use := b.useShot()
	if on, known := inv.AutoShots[use]; use != 0 && (!known || !on && b.shotOff[use]) && ready(use, true) {
		return autoShotAction(use, true), true
	}
	for _, id := range slices.Sorted(maps.Keys(inv.AutoShots)) {
		if inv.AutoShots[id] && id != use && ready(id, false) {
			return autoShotAction(id, false), true
		}
	}
	return Action{}, false
}
