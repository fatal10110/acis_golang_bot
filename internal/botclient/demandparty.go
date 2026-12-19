package botclient

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Demand parties (DH5, docs/demand-hunts.md "Demand parties"): the
// organizer forms a bot party for a hunt order of the demand ledger (DH4)
// from what each bot's Status says it can do there, and hands its leader
// the hunt on its lead (Command.Hunt). The leader claims the hunt's spot,
// below its members' band if need be, in place of its band choice, and
// keeps it past the outlevelled and misfit re-picks while it leads the
// hunt. Nothing here sends a packet: the claim is the spot rule's, paced by
// it (spotRetry), and the Status fields are read every demandGap.

// orderKillsTop is how many of the ledger's top hunt orders a bot reports
// its kill time against (Status.OrderKills).
const orderKillsTop = 5

// orderKillsScrolls is how many more orders a bot reports its kill time
// against, the best of those past the top that drop a C-grade recipe scroll
// the board tracks (scrollhunt.go): a C scroll's order is worth a few tens
// of adena a kill, far under the orders of the D scrolls and the materials,
// so without them no party could ever be formed for one (#901).
const orderKillsScrolls = 3

// signsEvents are the Seven Signs events a spot may be switched on by
// (datapack.SevenSignsEvent; signsFarms).
var signsEvents = []string{"ssq_event", "ssq_seal1_twilight", "ssq_seal2_twilight"}

// PartyHunt is the hunt a demand party is formed for (botparty.Hunt), on its
// lead: the order's template and its level, the spot the leader claims (a
// maker), the order's items, the members above the template's level +
// restraintGap its order marks non-hitters, and the member holding the
// items' sale route. A value the organizer never changes once handed.
type PartyHunt struct {
	NPC        int32
	Level      int32
	Spot       string
	Items      []int32
	NonHitters []string
	Receiver   string
}

// OrderKill is the bot's solo kill time, in seconds, against a hunt order's
// template (Status.OrderKills).
type OrderKill struct {
	NPC     int32
	Seconds float64
	// Spots are the makers holding the template that the bot can walk to
	// (walkSpots): a demand party it leads is formed for one of them.
	Spots []string
}

// partyDemand is what the bot last reported for the demand parties every
// demandGap (demandStatus): its earnings where it farms, its kill times
// against its top hunt orders and the wanted items it holds a sale route
// for. The brain goroutine owns it; the Status holds immutable copies.
type partyDemand struct {
	next  time.Time
	earn  float64
	kills []OrderKill
	sells []int32
}

// demandStatus sets st's demand party fields at now (Status.Spoils and the
// rest): the cheap ones on every publish, the earnings, kill times and sale
// routes every demandGap.
func (b *Brain) demandStatus(st *Status, now time.Time) {
	_, st.Spoils = b.spoilsKills()
	self := &b.world.Self
	st.Attacks = !b.mateRestrained(&PartyMate{PartyMember: PartyMember{ClassID: self.ClassID, Level: self.Level}})
	st.SignsEvents = nil
	for _, ev := range signsEvents {
		if b.signsFarms(ev, now) {
			st.SignsEvents = append(st.SignsEvents, ev)
		}
	}
	st.Found = nil
	for _, item := range slices.Sorted(maps.Keys(b.dem.claims)) {
		if b.dem.claims[item].found {
			st.Found = append(st.Found, item)
		}
	}
	d := &b.pdem
	if !now.Before(d.next) {
		d.next = now.Add(demandGap)
		d.earn, d.kills = b.earnHour(), b.orderKills(now)
		d.sells = slices.Sorted(maps.Keys(b.demandWants(now)))
	}
	st.EarnHour, st.OrderKills, st.Sells = d.earn, d.kills, d.sells
}

// earnHour is the adena an hour the bot earns farming the spot it holds
// (earnRate) plus its hunt items' worth an hour there (huntValueBy); exp
// is not converted. 0 holding none.
func (b *Brain) earnHour() float64 {
	v := &b.spot
	if b.cfg.Spots == nil || !v.farming() {
		return 0
	}
	earn, _ := b.earnRate(&b.cfg.Spots.spots[v.idx])
	if b.cfg.Travel != nil {
		earn += b.huntValueBy(v.idx, b.huntWants(), b.killTime, b.shareLevel())
	}
	return earn
}

// orderKills are the bot's solo kill times (killTime) against the templates
// of the ledger's top orderKillsTop hunt orders at its level and spoil, and
// of the best orderKillsScrolls others dropping a tracked scroll
// (scrollOrders), on the spots it may farm (spotOpen); nil before the
// ledger's first build.
func (b *Brain) orderKills(now time.Time) []OrderKill {
	r := b.cfg.Spots
	if r == nil || b.cfg.Market == nil {
		return nil
	}
	_, spoils := b.spoilsKills()
	orders := b.cfg.Market.Ledger().Orders(r.spots, int(b.world.Self.Level), spoils, func(s *datapack.Spot) bool { return b.spotOpen(s, now) })
	here, onNav := b.locate(b.standing(now))
	var out []OrderKill
	top := min(len(orders), orderKillsTop)
	for _, o := range slices.Concat(orders[:top], b.scrollOrders(orders[top:])) {
		s := &r.spots[o.Spots[0].Spot]
		one := datapack.Spot{Monsters: slices.DeleteFunc(slices.Clone(s.Monsters), func(m datapack.Mob) bool { return m.NPCID != o.NPC })}
		if t, ok := b.killTime(&one); ok {
			k := OrderKill{NPC: o.NPC, Seconds: t}
			if onNav {
				k.Spots = b.walkSpots(here, o.Spots)
			}
			out = append(out, k)
		}
	}
	return out
}

// scrollOrders are the first orderKillsScrolls of orders, worth first,
// whose template drops or spoils a scroll the market registry tracks that
// the ledger hunts (Ledger.HuntWorth).
func (b *Brain) scrollOrders(orders []HuntOrder) []HuntOrder {
	r := b.cfg.Market
	if b.cfg.Travel == nil {
		return nil
	}
	var out []HuntOrder
	for _, o := range orders {
		if len(out) == orderKillsScrolls {
			break
		}
		if slices.ContainsFunc(b.cfg.Travel.drops[o.NPC], func(d itemDrop) bool { return r.ScrollTracked(d.item) && r.ledgerWorth(d.item) > 0 }) {
			out = append(out, o)
		}
	}
	return out
}

// partyHunt is the hunt of the demand party the bot leads with a bot
// member in it (Command.Hunt on its lead), nil for none.
func (b *Brain) partyHunt() *PartyHunt {
	if b.cfg.link == nil {
		return nil
	}
	slot := &b.cfg.link.party
	if slot.Kind != CommandLead || slot.Hunt == nil || !b.leadsBotMembers() {
		return nil
	}
	return slot.Hunt
}

// huntHolds reports whether the spot the bot holds is its party's hunt
// spot: the spotRetry re-pick passes over it although it outlevels it or
// its members' band misfits it (repicks), while the hunt stands.
func (b *Brain) huntHolds() bool {
	h, v := b.partyHunt(), &b.spot
	return h != nil && v.held && b.cfg.Spots.spots[v.idx].Maker == h.Spot
}

// overClaimed reports whether the spot the bot holds takes too many claims
// to keep: past its cap, or, for its party's hunt spot, which the party
// claims past the cap (claimHuntSpot), past its limit.
func (b *Brain) overClaimed() bool {
	r, i := b.cfg.Spots, b.spot.idx
	if b.huntHolds() {
		return !r.WithinLimit(i, 0)
	}
	return r.OverCap(i)
}

// huntMoves reports whether the leader of a demand party looks for its hunt
// spot at now: it holds another, or none, and spotRetry passed since its
// last look found the spot taken or out of its reach (huntAt).
func (b *Brain) huntMoves(now time.Time) bool {
	return b.partyHunt() != nil && !b.huntHolds() && !now.Before(b.spot.huntAt)
}

// claimHuntSpot claims the hunt spot of the demand party the bot leads, in
// place of its band choice (docs/demand-hunts.md, "Demand parties"): the
// spot the order names, in reach from here, that the bot may farm
// (spotOpen: a Seven Signs spot only for a member), whose likely pack its
// party lasts (packFits with its crew) and that its deaths do not bar
// (deathBars). The level window (lowerFits) and the taught packs
// (pack.covers) judge the leader alone and are not asked: the spot may be
// below the band. The whole party is claimed, past the spot's cap but
// within its limit (claimOverN, SpotPolicy.Overflow): many spots' caps are
// smaller than a demand party, which has no other spot to go to (overClaimed
// keeps it there). Its want claims go with it (claimWantsAt). False with no
// hunt, or the spot not claimed: the bot says why (refuseHunt) and looks
// again after spotRetry.
func (b *Brain) claimHuntSpot(here *navPoint, now time.Time) bool {
	h := b.partyHunt()
	if h == nil {
		return false
	}
	v := &b.spot
	v.huntAt = now.Add(spotRetry)
	// Holding it, the bot got here on a re-pick that moves even off a hunt
	// spot (overRisk, overClaimed), and candsWhere leaves the held spot out.
	if b.huntHolds() {
		b.refuseHunt(h, huntMovedOff)
		return false
	}
	if here == nil {
		b.refuseHunt(h, huntOffNav)
		return false
	}
	p := &b.persona.Spots
	far := max(float64(p.MaxTravel), float64(p.Wander))
	// why is how far the spot got: candsWhere asks no filter of an avoided one.
	why := huntNoSpot
	cands := b.candsWhere(*here, now, func(s *datapack.Spot, now time.Time) bool {
		if s.Maker != h.Spot {
			return false
		}
		switch {
		case !b.spotOpen(s, now):
			why = huntClosed
		case !b.packFits(s, now):
			why = huntPack
		case b.deathBars(s, now):
			why = huntDeaths
		default:
			why = huntNoWalk
			if math.Sqrt(float64(horizontal2(here.at, Point{X: s.Center.X, Y: s.Center.Y}))) > far {
				why = huntFar
			}
			return true
		}
		return false
	})
	if len(cands) == 0 {
		b.refuseHunt(h, why)
		return false
	}
	w := b.spotWeight()
	idx := make([]int, len(cands))
	for i, c := range cands {
		idx[i] = c.i
	}
	i, ok := b.cfg.Spots.ClaimN(idx, w)
	if !ok && p.Overflow {
		i, ok = b.cfg.Spots.ClaimOverN(idx, w)
	}
	if !ok {
		b.refuseHunt(h, huntFull)
		return false
	}
	v.refused, v.refusedWhy = nil, ""
	b.trip.onward = 0
	b.leaveSpot()
	v.idx, v.held, v.at, v.weight = i, true, candAt(cands, i), w
	if b.cfg.Market != nil {
		b.claimWantsAt(i, false, now)
	}
	return true
}

// Why the leader of a demand party did not claim its hunt's spot
// (refuseHunt).
const (
	huntOffNav = "the leader is off walkable ground"
	huntNoSpot = "no spot of the maker, or avoided"
	huntClosed = "spot closed"
	huntPack   = "pack too much for the party"
	huntDeaths = "barred by the leader's deaths"
	huntFar    = "out of reach"
	huntNoWalk = "no walk there"
	huntFull   = "spot full"
	// huntMovedOff is the leader leaving the hunt spot it holds.
	huntMovedOff = "moved off it: over its stats, or past its limit"
)

// refuseHunt logs why the leader did not claim the spot of h, once for each
// hunt handed to it and each reason: it looks again every spotRetry, so at
// most a line a spotRetry while the reasons alternate.
func (b *Brain) refuseHunt(h *PartyHunt, why string) {
	v := &b.spot
	if v.refused == h && v.refusedWhy == why {
		return
	}
	v.refused, v.refusedWhy = h, why
	b.cfg.log.Info("party demand: hunt spot refused", "spot", h.Spot, "npc", h.NPC, "why", why)
}

// huntReceiver is the object id of the receiver the hunt of the demand
// party the bot leads names (PartyHunt.Receiver): the bot itself or a mate
// of that name, 0 for none.
func (b *Brain) huntReceiver() int32 {
	h := b.partyHunt()
	if h == nil || h.Receiver == "" {
		return 0
	}
	if h.Receiver == b.world.Self.Name {
		return b.world.Self.ObjectID
	}
	for _, id := range slices.Sorted(maps.Keys(b.world.Party.Members)) {
		if m := b.world.Party.Members[id]; m.Name == h.Receiver {
			return id
		}
	}
	return 0
}

// partyClaims holds, for the demand party the bot leads at its hunt spot
// (huntHolds), a want claim on each of the hunt's items under its
// receiver's id (DH6, huntReceiver), taken and renewed every demandGap
// within each want's room (claimWant), so the party counts against the
// 2 x units bound whoever hits; the receiver's own find turns it found.
// Once the hunt ends, or its receiver changes, the hunting ones are
// released (releaseHunt): a found one stays for the receiver's sale.
func (b *Brain) partyClaims(now time.Time) {
	d, r := &b.dem, b.cfg.Market
	var recv int32
	h := b.partyHunt()
	if h != nil && b.huntHolds() {
		recv = b.huntReceiver()
	}
	for item, who := range d.party {
		if who != recv || !slices.Contains(h.Items, item) {
			r.ReleaseHunt(who, item)
			delete(d.party, item)
		}
	}
	if recv == 0 || now.Before(d.partyAt) {
		return
	}
	d.partyAt = now.Add(demandGap)
	for _, item := range h.Items {
		if !r.ClaimWant(recv, item, false, wantClaimTTL, now) {
			delete(d.party, item)
			continue
		}
		if d.party == nil {
			d.party = make(map[int32]int32)
		}
		if _, had := d.party[item]; !had {
			b.cfg.log.Info("party demand: want claimed for the receiver", "item", item, "receiver", recv)
			b.noteScroll(item, scrollParty, r.ledgerWorth(item), now)
		}
		d.party[item] = recv
	}
}

// walkSpots are the makers of spots the bot can walk to from here: within its spot reach in straight line and with their centre on
// walkable ground it reaches (spotPoint), as claimHuntSpot takes them. A spot
// behind a teleport (an island, a dungeon's floor) is none of them.
func (b *Brain) walkSpots(here navPoint, spots []OrderSpot) []string {
	p := &b.persona.Spots
	far := max(float64(p.MaxTravel), float64(p.Wander))
	var out []string
	for _, o := range spots {
		s := &b.cfg.Spots.spots[o.Spot]
		if math.Sqrt(float64(horizontal2(here.at, Point{X: s.Center.X, Y: s.Center.Y}))) > far {
			continue
		}
		if _, ok := b.spotPoint(o.Spot, here); ok {
			out = append(out, s.Maker)
		}
	}
	return out
}
