package market

import (
	"maps"
	"math"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// Demand parties (DH5, docs/demand-hunts.md "Demand parties"): the organizer forms a bot party
// for a hunt order of the demand ledger (DH4) from what each bot's Status says it can do
// there, and hands its leader the hunt on its lead (Command.Hunt). The leader claims the
// hunt's spot, below its members' band if need be, in place of its band choice, and keeps it
// past the outlevelled and misfit re-picks while it leads the hunt. Nothing here sends a
// packet: the claim is the spot rule's, paced by it (spotRetry), and the Status fields are
// read every demandGap. The party is ported as it behaves today: #1172 and #1177 (the margin
// churn, the leader leaving its hunt spot) wait for the owner.

const (
	// orderKillsTop is how many of the ledger's top hunt orders a bot reports its kill time
	// against (Status.OrderKills).
	orderKillsTop = 5
	// spotRetry is how long the leader of a demand party waits to look for its hunt spot
	// again (the spots' spotRetry).
	spotRetry = time.Minute
)

// signsEvents are the Seven Signs events a spot may be switched on by
// (datapack.SevenSignsEvent).
var signsEvents = []string{"ssq_event", "ssq_seal1_twilight", "ssq_seal2_twilight"}

// partyDemand is what the bot last reported for the demand parties every demandGap
// (DemandStatus): its earnings where it farms, its kill times against its top hunt orders and
// the wanted items it holds a sale route for. The brain goroutine owns it; the Status holds
// immutable copies.
type partyDemand struct {
	next  time.Time
	earn  float64
	kills []botclient.OrderKill
	sells []int32
}

// slot is the party slot of the brain's configuration.
func (m *Market) slot() botclient.Command {
	if m.d.Cfg == nil {
		return botclient.Command{}
	}
	return view.Slot(m.d.Cfg)
}

// inBotParty and leadsBotMembers are the party's facts the hunt reads.
func (m *Market) inBotParty() bool { return view.InBotParty(m.d.World, m.slot()) }

func (m *Market) leadsBotMembers() bool {
	return view.LeadsBotMembers(m.d.World, m.slot())
}

// partyHunt is the hunt of the demand party the bot leads with a bot member in it
// (Command.Hunt on its lead), nil for none.
func (m *Market) partyHunt() *botclient.PartyHunt { return view.PartyHunt(m.d.World, m.slot()) }

// huntHolds reports whether the spot the bot holds is its party's hunt spot.
func (m *Market) huntHolds() bool {
	h, f := m.partyHunt(), m.d.Spots.Farm()
	if h == nil || !f.Held {
		return false
	}
	sp := m.d.Spots.Spot(f.Spot)
	return sp != nil && sp.Maker == h.Spot
}

// DemandStatus sets st's demand party fields at now (Status.Spoils and the rest): the cheap
// ones on every publish, the earnings, kill times and sale routes every demandGap. It is the
// status' Hooks.Demand. Off: nothing.
func (m *Market) DemandStatus(st *botclient.Status, now time.Time) {
	if !m.on() {
		return
	}
	st.Spoils = m.d.Spots.Spoils()
	self := &m.d.World.Self
	st.Attacks = !view.MateRestrained(m.d.Persona, m.slot(), &botclient.PartyMate{PartyMember: botclient.PartyMember{ClassID: self.ClassID, Level: self.Level}})
	st.SignsEvents = nil
	for _, ev := range signsEvents {
		if m.d.Signs.Farms(ev, now) {
			st.SignsEvents = append(st.SignsEvents, ev)
		}
	}
	// Found ends a demand party on the item, so its finder takes the sale trip: not for a
	// found-only material, which starts none (DemandFound).
	st.Found = nil
	for _, item := range slices.Sorted(maps.Keys(m.hunt.claims)) {
		if m.hunt.claims[item].found && !m.foundOnly(item) {
			st.Found = append(st.Found, item)
		}
	}
	d := &m.pdem
	if !now.Before(d.next) {
		d.next = now.Add(demandGap)
		d.earn, d.kills = m.earnHour(now), m.orderKills(now)
		d.sells = slices.Sorted(maps.Keys(m.DemandWants(now)))
	}
	st.EarnHour, st.OrderKills, st.Sells = d.earn, d.kills, d.sells
}

// earnHour is the adena an hour the bot earns farming the spot it holds (the spots' earn rate)
// plus the spot's hunt value there (HuntValue): a kill's DROP and CURRENCY worth again
// (HuntWeight 1), a spoiler's SPOIL value and what its wanted items pay above their sale. So a
// kill counts twice and the spoil once; kept so (docs/demand-hunts.md, "What EarnHour holds").
// Exp is not converted. 0 holding none.
// Both are taken at the stock drop rates (EarnRateStock, HuntValueStock), the unit of the hunt
// orders the organizer weighs it against, until #1556 rates them together (#1549).
func (m *Market) earnHour(now time.Time) float64 {
	f, sp := m.d.Spots.Farm(), m.d.Spots
	if m.d.Cfg == nil || m.d.Cfg.Spots == nil || !(f.Held || f.Beside) || sp.Spot(f.Spot) == nil {
		return 0
	}
	earn, _ := sp.EarnRateStock(sp.Spot(f.Spot))
	if m.travel() != nil {
		earn += sp.HuntValueStock(f.Spot, sp.HuntWants(now))
	}
	return earn
}

// locate is where the bot stands on the navigation, false off it.
func (m *Market) locate(now time.Time) (walk.NavPoint, bool) {
	if m.d.Walker == nil {
		return walk.NavPoint{}, false
	}
	return m.d.Walker.Locate(m.d.Walker.Standing(now))
}

// orderKills are the bot's solo kill times against the templates of the ledger's top
// orderKillsTop hunt orders at its level and spoil, on the spots it may farm (SpotOpen); nil
// before the ledger's first build. The orders are the ledger's shared answer (OrdersOpen):
// read, never changed.
func (m *Market) orderKills(now time.Time) []botclient.OrderKill {
	if m.d.Cfg == nil || m.d.Cfg.Spots == nil || m.registry() == nil {
		return nil
	}
	r := m.d.Cfg.Spots
	led := m.registry().Ledger()
	drive := m.drive()
	if !led.Hunting() && drive == nil {
		return nil
	}
	all := r.Spots()
	open := make([]bool, len(all))
	for i := range all {
		open[i] = m.d.Spots.SpotOpen(&all[i], now)
	}
	var out []botclient.OrderKill
	// walked is what walkSpots found of each spot asked this time.
	walked := make(map[int]bool)
	if led.Hunting() {
		here, onNav := m.locate(now)
		orders := led.OrdersOpen(all, int(m.d.World.Self.Level), m.d.Spots.Spoils(), open)
		for _, o := range orders[:min(len(orders), orderKillsTop)] {
			s := &all[o.Spots[0].Spot]
			one := datapack.Spot{Monsters: slices.DeleteFunc(slices.Clone(s.Monsters), func(mob datapack.Mob) bool { return mob.NPCID != o.NPC })}
			if t, ok := m.d.Spots.KillTime(&one); ok {
				k := botclient.OrderKill{NPC: o.NPC, Seconds: t}
				if onNav {
					k.Spots = m.walkSpots(here, o.Spots, walked)
				}
				out = append(out, k)
			}
		}
	}
	return m.driveKills(out, all, open, walked, now)
}

// walkSpots are the makers of spots the bot can walk to from here: within its spot reach in
// straight line and with their centre on walkable ground it reaches (SpotPoint), as the hunt
// spot's claim takes them. A spot behind a teleport (an island, a dungeon's floor) is none of
// them. walked holds the answer for each spot asked from here, so that a spot of several orders and
// watched monsters is asked once a publish: from ground in no abstract SCC SpotPoint keeps nothing
// (#1717).
func (m *Market) walkSpots(here walk.NavPoint, spots []botclient.OrderSpot, walked map[int]bool) []string {
	p := &m.d.Persona.Spots
	far := max(float64(p.MaxTravel), float64(p.Wander))
	var out []string
	for _, o := range spots {
		s := m.d.Spots.Spot(o.Spot)
		if s == nil || straight(here, s) > far {
			continue
		}
		ok, asked := walked[o.Spot]
		if !asked {
			_, ok = m.d.Spots.SpotPoint(o.Spot, here)
			walked[o.Spot] = ok
		}
		if ok {
			out = append(out, s.Maker)
		}
	}
	return out
}

// straight is the straight line from p to the centre of spot s, on the ground plane.
func straight(p walk.NavPoint, s *datapack.Spot) float64 {
	dx, dy := float64(p.At.X)-float64(s.Center.X), float64(p.At.Y)-float64(s.Center.Y)
	return math.Sqrt(dx*dx + dy*dy)
}

// HuntMoves reports whether the leader of a demand party looks for its hunt spot at now: it
// holds another, or none, and spotRetry passed since its last look found the spot taken or
// out of its reach. It is the spots' Hooks.HuntMoves. Off: false.
func (m *Market) HuntMoves(now time.Time) bool {
	return m.on() && m.partyHunt() != nil && !m.huntHolds() && !now.Before(m.hunt.huntAt)
}

// Why the leader of a demand party did not claim its hunt's spot (refuseHunt).
const (
	huntOffNav = "the leader is off walkable ground"
	huntNoSpot = "no spot of the maker, or avoided"
	huntClosed = "spot closed"
	huntPack   = "pack too much for the party"
	huntDeaths = "barred by the leader's deaths"
	huntFar    = "out of reach"
	huntNoWalk = "no walk there"
	huntFull   = "spot full"
	// huntRisky is the route question refusing the walk there (spots' TakeHunt).
	huntRisky = "the walk there is too risky"
	// huntMovedOff is the leader leaving the hunt spot it holds.
	huntMovedOff = "moved off it: over its stats, or past its limit"
)

// ClaimHuntSpot claims the hunt spot of the demand party the bot leads, in place of its band
// choice (docs/demand-hunts.md, "Demand parties"): the spot the order names, in reach from
// here, that the bot may farm (SpotOpen: a Seven Signs spot only for a member), whose likely
// pack its party lasts (PackFits with its crew) and that its deaths do not bar (DeathBars).
// The level window (LowerFits) and the taught packs judge the leader alone and are not asked:
// the spot may be below the band. The walk there is asked as any claim's is (spots'
// TakeHunt), and a risky or crowded one is refused, the pick falling to the leader's band.
// The whole party is claimed, past the spot's cap but within
// its limit (ClaimOverN, SpotPolicy.Overflow): many spots' caps are smaller than a demand
// party, which has no other spot to go to (the spots' overClaimed keeps it there). Its want
// claims go with it (ClaimWantsAt). False with no hunt, or the spot not claimed: the bot says
// why (refuseHunt) and looks again after spotRetry. It is the spots' Hooks.ClaimHuntSpot.
// Off: false.
func (m *Market) ClaimHuntSpot(here *walk.NavPoint, now time.Time) bool {
	if !m.on() || m.d.Cfg == nil || m.d.Cfg.Spots == nil {
		return false
	}
	h := m.partyHunt()
	if h == nil {
		return false
	}
	d := &m.hunt
	d.huntAt = now.Add(spotRetry)
	// Holding it, the bot got here on a re-pick that moves even off a hunt spot (over its
	// risk, overClaimed), and the candidate scan leaves the held spot out.
	if m.huntHolds() {
		m.refuseHunt(h, huntMovedOff)
		return false
	}
	if here == nil {
		m.refuseHunt(h, huntOffNav)
		return false
	}
	sp := m.d.Spots
	p := &m.d.Persona.Spots
	far := max(float64(p.MaxTravel), float64(p.Wander))
	// why is how far the spot got: the scan asks no filter of an avoided one.
	why := huntNoSpot
	// A hunt of the recipe drive is judged by the pack read as ReadAdded too (docs/recipe-drive.md).
	driveHunt := m.driveHunt(h)
	cands := sp.CandsWhere(*here, now, func(s *datapack.Spot, now time.Time) bool {
		if s.Maker != h.Spot {
			return false
		}
		switch {
		case !sp.SpotOpen(s, now):
			why = huntClosed
		case !sp.PackFits(s, now), driveHunt && !sp.DemandReadFits(s, now):
			why = huntPack
		case sp.DeathBars(s, now):
			why = huntDeaths
		default:
			why = huntNoWalk
			if straight(*here, s) > far {
				why = huntFar
			}
			return true
		}
		return false
	})
	if len(cands) == 0 {
		m.refuseHunt(h, why)
		return false
	}
	w := view.SpotWeight(m.d.World, m.slot())
	idx := make([]int, len(cands))
	for i, c := range cands {
		idx[i] = c.I
	}
	reg := m.d.Cfg.Spots
	i, ok := reg.ClaimN(idx, w)
	if !ok && p.Overflow {
		i, ok = reg.ClaimOverN(idx, w)
	}
	if !ok {
		m.refuseHunt(h, huntFull)
		return false
	}
	var at botclient.Point
	for _, c := range cands {
		if c.I == i {
			at = c.At
			break
		}
	}
	if !sp.TakeHunt(i, at, w) {
		m.refuseHunt(h, huntRisky)
		return false
	}
	d.refused, d.refusedWhy = nil, ""
	if m.registry() != nil {
		m.ClaimWantsAt(i, false, now)
	}
	return true
}

// refuseHunt logs why the leader of a demand party did not claim the spot of h, once for
// each hunt handed to it and each reason: it looks again every spotRetry, so at most a line
// a spotRetry while the reasons alternate.
func (m *Market) refuseHunt(h *botclient.PartyHunt, why string) {
	d := &m.hunt
	// A spot refused for its walk is avoided for a while, which the looks of that while read as
	// no spot: nothing new to say.
	if d.refused == h && (d.refusedWhy == why || d.refusedWhy == huntRisky && why == huntNoSpot) {
		return
	}
	d.refused, d.refusedWhy = h, why
	m.log().Info("party demand: hunt spot refused", "spot", h.Spot, "npc", h.NPC, "why", why)
}

// partyClaims holds, for the demand party the bot leads at its hunt spot (huntHolds), a want
// claim on each of the hunt's items under its receiver's id (DH6, HuntReceiver), taken and
// renewed every demandGap within each want's room, so the party counts against the 2 x units
// bound whoever hits; the receiver's own find turns it found. Once the hunt ends, or its
// receiver changes, the hunting ones are released: a found one stays for the receiver's sale.
func (m *Market) partyClaims(now time.Time) {
	d, r := &m.hunt, m.registry()
	var recv int32
	h := m.partyHunt()
	if h != nil && m.huntHolds() {
		recv = view.HuntReceiver(m.d.World, m.slot())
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
			m.log().Info("party demand: want claimed for the receiver", "item", item, "receiver", recv)
			m.noteScroll(item, botclient.ScrollParty, r.Ledger().HuntWorth(item), now)
		}
		d.party[item] = recv
	}
}
