package pvp

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/charmodel"
)

// mixAge is how long a player seen stays in the mix table (docs/pvp/model.md
// "Row table").
const mixAge = time.Hour

// mixTable is the mix table (docs/pvp/model.md "Row table"), what PvP value
// weighs its rows by: per player seen in a CharInfo, its class, row, name and
// when it was last seen, for mixAge. The brain goroutine owns it; it is kept only
// while PvPPolicy.GearWeight is above 0.
type mixTable struct {
	seen map[int32]mixSeen
	// now is the time of the last event the brain handled, what the table ages
	// by.
	now time.Time
	// version changes whenever the mix rows may have: a player new to the table
	// or playing another class or row or under another name, one aged out. The
	// gear model's PvP side is made again only when it moved.
	version uint64
}

// mixSeen is one player of the mix table.
type mixSeen struct {
	class int32
	row   charmodel.Row
	name  string
	at    time.Time
}

// MixRow is a class and the row it plays: one share of the mix, its reference
// opponent the class in grade-typical gear (TravelMap.RefFighter).
type MixRow struct {
	Class int32
	Row   charmodel.Row
}

// see records player e, playing row, as seen at now; a player new to the table
// first drops the ones seen longer than mixAge ago.
func (x *mixTable) see(e botclient.CharInfo, row charmodel.Row, now time.Time) {
	old, ok := x.seen[e.ObjectID]
	if !ok {
		x.prune(now)
		if x.seen == nil {
			x.seen = make(map[int32]mixSeen)
		}
	}
	if !ok || old.class != e.ClassID || old.row != row || old.name != e.Name {
		x.version++
	}
	x.seen[e.ObjectID] = mixSeen{class: e.ClassID, row: row, name: e.Name, at: now}
}

// prune drops the players seen longer than mixAge before now.
func (x *mixTable) prune(now time.Time) {
	n := len(x.seen)
	maps.DeleteFunc(x.seen, func(_ int32, s mixSeen) bool { return now.Sub(s.at) > mixAge })
	if len(x.seen) != n {
		x.version++
	}
}

// mixClock is Hooks.Event: the time of the event the world model keeps, what
// the mix table ages by, kept only while PvPPolicy.GearWeight is above 0.
func (p *Pvp) mixClock(_ botclient.Event, now time.Time) {
	if p.p.PvP.GearWeight > 0 {
		p.mix.now = now
	}
}

// mixSee is Hooks.GearSeen: player e playing row is in the mix table at now.
func (p *Pvp) mixSee(e botclient.CharInfo, row charmodel.Row, now time.Time) {
	p.mix.see(e, row, now)
}

// MixVersion is the mix table's version, which changes whenever its rows may
// have, after the players seen longer than mixAge before the last event aged
// out: the gear model's PvP side is made again only when it moved. Off: 0.
func (p *Pvp) MixVersion() uint64 {
	if p == nil {
		return 0
	}
	p.mix.prune(p.mix.now)
	return p.mix.version
}

// MixRows are the rows of the mix and how many players play each: the players
// of the mix table seen within mixAge of the last event, a bot-marked one never
// (D38); with none, one of each row of the bot's profession tier
// (charmodel.RowClasses). Off: none.
func (p *Pvp) MixRows() map[MixRow]int {
	if p == nil {
		return nil
	}
	x := &p.mix
	x.prune(x.now)
	out := make(map[MixRow]int)
	for _, s := range x.seen {
		if !p.markers.Marks(s.name) {
			out[MixRow{s.class, s.row}]++
		}
	}
	if len(out) == 0 {
		for _, id := range charmodel.RowClasses(classTier(p.w.Self.ClassID)) {
			if row, ok := charmodel.OwnRow(id); ok {
				out[MixRow{id, row}] = 1
			}
		}
	}
	return out
}

// MixShares are the shares of the mix rows, each of the players playing it,
// with its reference opponent (docs/pvp/model.md "PvP value"): the same one as
// the engage estimate's (TravelMap.RefFighter), its class template at character
// level in the grade-typical gear of its class, a bow where the row shoots
// (charmodel.Row.Shoots: a scout's bow branch, an archer row), built once per
// class and bow. A class the travel map lacks is left out. Off, or without a
// travel map: none.
func (p *Pvp) MixShares(rows map[MixRow]int, level int) []charmodel.Share {
	if p == nil || p.travel() == nil {
		return nil
	}
	m := p.travel()
	known := slices.SortedFunc(maps.Keys(rows), func(x, y MixRow) int {
		return cmp.Or(cmp.Compare(x.Class, y.Class), cmp.Compare(x.Row.ID, y.Row.ID), boolCmp(x.Row.Bow, y.Row.Bow))
	})
	classes := m.Classes()
	known = slices.DeleteFunc(known, func(r MixRow) bool { _, ok := classes[r.Class]; return !ok })
	total := 0
	for _, r := range known {
		total += rows[r]
	}
	refs := make(map[refKey]charmodel.Fighter)
	var out []charmodel.Share
	for _, r := range known {
		key := refKey{r.Class, r.Row.Shoots()}
		opp, ok := refs[key]
		if !ok {
			opp, _ = m.RefFighter(r.Class, r.Row.Shoots(), level)
			refs[key] = opp
		}
		opp.Row = r.Row
		out = append(out, charmodel.Share{Opponent: opp, Share: float64(rows[r]) / float64(total)})
	}
	return out
}

// boolCmp orders false before true.
func boolCmp(x, y bool) int {
	switch {
	case x == y:
		return 0
	case x:
		return 1
	}
	return -1
}
