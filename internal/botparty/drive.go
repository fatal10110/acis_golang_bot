package botparty

import (
	"cmp"
	"math"
	"slices"
	"time"
)

// The recipe drive (#1552, docs/recipe-drive.md): a chosen number of bots hunts, party by party, the
// recipe scrolls fewer than DriveKnowers workshops know, at the source that gives the group the most
// finds an hour. The planner is pure: the organizer hands it the recipes with their sources each pass
// (botregistry), it forms and tends the parties, and its state is State's, kept by the organizer's
// goroutine.

// Why a drive party ended (Party.Why; the organizer logs "party demand: <why>").
const (
	WhyDriveDone    = "drive recipe known by two workshops"
	WhyDriveCovered = "drive scrolls covered"
	WhyDriveOff     = "recipe drive off"
)

// DriveKnowers is how many workshops must know a recipe for the drive to be done with it.
const DriveKnowers = 2

// DriveBotsLimit is the most bots -recipe-drive may name.
const DriveBotsLimit = 1000

// Drive is the organizer's recipe drive policy: at most Bots bots at once in drive parties, 0 forms
// none and ends the live ones. A drive party is bounded as a demand party is (D59): Demand.Hold, then
// Demand.Cooldown for its members and its source.
type Drive struct {
	Bots int
}

// DriveSource is a monster that drops, or whose spoil holds, a recipe's scroll.
type DriveSource struct {
	NPC   int32
	Level int32
	// Spoil is set for a SPOIL source: it counts only for a group with a spoiler.
	Spoil bool
	// Finds is the scrolls a kill gives at the server's rates before the level rule and the spot's
	// share of the spawns (ScrollSource.Chance / 100 times the rolls of its kind): over 1 where the
	// rate rolls a drop more than once.
	Finds float64
	// Spots are the spots holding the monster, as a HuntOrder's.
	Spots []OrderSpot
}

// DriveRecipe is a recipe the drive may hunt: its scroll, the workshops that know the recipe, the
// scrolls already covered (held or stored by a bot, or found and on their way to a workshop) and the
// sources the scroll has. The caller hands only recipes some workshop may still ask for, the order
// it wants them tried in.
//
// With Part set it is the hunt of the part of a recipe a workshop already knows (#1575): Scroll then
// is the part's item, Recipe the recipe it is a material of, Units the parts the workshops that ask
// want, Covered the parts of them held by a bot or on their way to a workshop (one a bot that found
// parts and holds none yet) and Sources the monsters that drop or spoil it (#1587). A part party is
// one at a source, as many as the units still short and the sources allow: a find ends the party
// that made it (huntFound), and the want of the workshop that asks decides whether another follows.
type DriveRecipe struct {
	Scroll, Recipe int32
	Knowers        int
	Covered        int
	Units          int
	Part           bool
	Sources        []DriveSource
}

// Need is the scrolls the drive still has to find: what DriveKnowers asks beyond the knowers and the
// covered scrolls. A part is the units the workshops want less the parts covered, whatever the
// knowers: it is wanted for a recipe they know.
func (r *DriveRecipe) Need() int {
	if r.Part {
		return r.Units - r.Covered
	}
	return DriveKnowers - r.Knowers - r.Covered
}

// DriveKey is a source of a recipe, a scroll and a monster: the key of State.DriveCool.
type DriveKey struct{ Scroll, NPC int32 }

// DropShare is the share of its drops a monster of level mob gives an attacker of level top: the
// server cuts them 18 % a level past 5 levels over the monster, to 10 % (item.LevelPenaltyMultiplier
// with UseDeepBlueDropRules on, by the highest attacker's level, hostile.go HighestAttackerLevel).
func DropShare(top, mob int32) float64 {
	gap := top - mob - HitGap
	if gap <= 0 {
		return 1
	}
	return max(0.1, 1-0.18*float64(gap))
}

// spoilLands is the chance a Spoil cast by a bot of level killer lands on a monster of level mob when
// the cast's own level is not known (botclient spoilLands, magic level 0: the bot's own): the resist is
// 1 % up to the level and grows 16.6 % a level past it, to 99 %.
func spoilLands(killer, mob int32) float64 {
	resist := 100.0
	if d := mob - killer; d > 0 {
		resist = math.Pow(1.166, float64(d)) * 100
	}
	return 1 - min(resist, 9900)/10000
}

// driveRate is the scrolls an hour a group cs finds at src's spot s: its attackers' kills an hour
// (3600 over each one's kill time against src) times the spot's share, the source's finds a kill and
// the level rule at the group's top attacker; a SPOIL source only by the group's best spoiler's
// chance. 0 for none.
func driveRate(src *DriveSource, s OrderSpot, cs []*Candidate) float64 {
	var kills float64
	var top, spoiler int32
	for _, c := range cs {
		if !c.Attacks {
			continue
		}
		top = max(top, c.Level)
		if t := c.orderKill(src.NPC); t > 0 {
			kills += 3600 / t
		}
		if c.Spoils {
			spoiler = max(spoiler, c.Level)
		}
	}
	rate := kills * s.Share * src.Finds * DropShare(top, src.Level)
	if src.Spoil {
		if spoiler == 0 {
			return 0
		}
		rate *= spoilLands(spoiler, src.Level)
	}
	return rate
}

// driveOrder is the HuntOrder the shared hunt helpers (hitter, receives, huntSpot, receiver) read a
// drive hunt of src for scroll through.
func driveOrder(scroll int32, src *DriveSource, need int) HuntOrder {
	return HuntOrder{NPC: src.NPC, Level: src.Level, Items: []int32{scroll}, Units: int64(need), Spots: src.Spots}
}

// driveCooling reports a source cooling after a party of the drive ended on it.
func (pl *planner) driveCooling(k DriveKey) bool {
	t, ok := pl.st.DriveCool[k]
	return ok && pl.now.Before(t)
}

// driveRecipe is the recipe of scroll this pass, nil for none.
func (pl *planner) driveRecipe(scroll int32) *DriveRecipe {
	for i := range pl.recipes {
		if pl.recipes[i].Scroll == scroll {
			return &pl.recipes[i]
		}
	}
	return nil
}

// driveBots is how many bots stand in live drive parties.
func (pl *planner) driveBots() int {
	var n int
	for i := range pl.st.Parties {
		if pt := &pl.st.Parties[i]; pt.State != Broken && pt.Drive {
			n += 1 + len(pt.Members)
		}
	}
	return n
}

// tendDrive ends a live drive party: the drive off, its recipe known by two workshops (WhyDriveDone)
// or covered (WhyDriveCovered), or past Demand.Hold, the members and the source then cooling for
// Demand.Cooldown (D59). A find ends it earlier (huntFound) and no spot too (tend).
func (pl *planner) tendDrive(pt *Party) {
	r := pl.driveRecipe(pt.Hunt.Items[0])
	switch {
	case pl.p.Drive.Bots <= 0:
		pl.breakParty(pt, WhyDriveOff)
	case r == nil || !r.Part && r.Knowers >= DriveKnowers:
		// A part's entry is gone once no workshop asks for it any more (the organizer hands none).
		pl.breakParty(pt, WhyDriveDone)
	case r.Need() <= 0:
		pl.breakParty(pt, WhyDriveCovered)
	case pl.since(pt.FormedAt, pl.p.Demand.Hold):
		until := pl.now.Add(pl.p.Demand.Cooldown)
		pl.st.DriveCool[DriveKey{r.Scroll, pt.Hunt.NPC}] = until
		for _, a := range pt.accounts() {
			pl.st.DemandCool[a] = until
		}
		pl.breakParty(pt, WhyDemandHold)
	default:
		pt.Units = int64(r.Need())
	}
}

// drive forms one drive party a pass, while the bots Drive.Bots allows are not all in drive parties:
// for the first recipe, in the order handed, that fewer live drive parties hunt than it needs scrolls
// (a recipe short of two has two parties, each at a source of its own) and has a source a group of
// free bots finds scrolls at (formDrive).
func (pl *planner) drive() {
	d := pl.p.Drive
	left := d.Bots - pl.driveBots()
	if d.Bots <= 0 || len(pl.recipes) == 0 || pl.st.AutoOff || left < 2 {
		return
	}
	held := make(map[int32]int)
	hunted := make(map[DriveKey]bool)
	// A part a demand party hunts is held: one party hunts it (#1575), whichever planner formed it.
	demanded := make(map[int32]bool)
	for i := range pl.st.Parties {
		pt := &pl.st.Parties[i]
		switch {
		case pt.State == Broken || pt.Hunt == nil:
		case pt.Drive:
			held[pt.Hunt.Items[0]]++
			hunted[DriveKey{pt.Hunt.Items[0], pt.Hunt.NPC}] = true
		default:
			for _, it := range pt.Hunt.Items {
				demanded[it] = true
			}
		}
	}
	free := slices.DeleteFunc(pl.free(), func(c *Candidate) bool { return !c.DriveBrain || c.Stranded || pl.demandCooling(c.Account) })
	for i := range pl.recipes {
		r := &pl.recipes[i]
		if held[r.Scroll] >= r.Need() || r.Part && demanded[r.Scroll] {
			continue
		}
		if pl.formDrive(r, free, min(left, pl.size()), hunted) {
			return
		}
	}
}

// driveGroup is a group formed for a source: its members, the leader first, the spot and its rate.
type driveGroup struct {
	src  *DriveSource
	cs   []*Candidate
	spot OrderSpot
	recv string
	rate float64
	// earn is the members' EarnHour sum: what the drive costs them an hour.
	earn float64
}

// beats reports g a better group than o: more scrolls an hour, and where the rates are alike (the
// level rule floors at 10 %, so every hitter 15 levels over the monster finds the same) the one that
// loses the least, the cheaper to the adena its members earn an hour, then the leader by account.
func (g *driveGroup) beats(o *driveGroup) bool {
	if d := g.rate - o.rate; math.Abs(d) > 1e-9*max(g.rate, o.rate) {
		return d > 0
	}
	return cmp.Or(cmp.Compare(g.earn, o.earn), cmp.Compare(g.cs[0].Account, o.cs[0].Account)) < 0
}

// formDrive forms the best party of free for r, at most size bots: over r's sources not cooling and
// not hunted by a live party of the recipe (hunted), and the leaders tried, the group with the most
// scrolls an hour; false for none.
func (pl *planner) formDrive(r *DriveRecipe, free []*Candidate, size int, hunted map[DriveKey]bool) bool {
	var best *driveGroup
	for i := range r.Sources {
		src := &r.Sources[i]
		if k := (DriveKey{r.Scroll, src.NPC}); hunted[k] || pl.driveCooling(k) {
			continue
		}
		o := driveOrder(r.Scroll, src, r.Need())
		hitters := driveHitters(&o, src, free)
		for _, d := range free {
			if g := pl.driveGroup(d, &o, src, free, hitters, size); g != nil && (best == nil || g.beats(best)) {
				best = g
			}
		}
	}
	if best == nil {
		return false
	}
	earn := best.earn
	kills := make(map[string]float64)
	for _, c := range best.cs {
		if t := c.orderKill(best.src.NPC); t > 0 {
			kills[c.Account] = t
		}
	}
	pl.st.Parties = append(pl.st.Parties, Party{
		ID:          pl.st.NextID,
		Kills:       kills,
		Leader:      Member{Account: best.cs[0].Account, Character: best.cs[0].Character},
		Members:     members(best.cs[1:]),
		Keepers:     true,
		Drive:       true,
		Hunt:        &Hunt{NPC: best.src.NPC, Level: best.src.Level, Spot: best.spot.Spot, Items: []int32{r.Scroll}, Receiver: best.recv},
		Earn:        earn,
		Units:       int64(r.Need()),
		Worth:       best.rate,
		FormedAt:    pl.now,
		Since:       pl.now,
		GoneSince:   map[string]time.Time{},
		BehindSince: map[string]time.Time{},
		Ordered:     map[string]bool{},
	})
	pl.st.NextID++
	return true
}

// driveHitters are the bots of free that may hit src for the scroll of o (they attack, report a kill
// time against src and have not found the scroll), ranked by the cut they cost the drops (DropShare:
// those within HitGap of src's level cost none, then the lower levels first), the cheaper to the
// adena they earn first. It is the same for every leader, so it is sorted once a source.
func driveHitters(o *HuntOrder, src *DriveSource, free []*Candidate) []*Candidate {
	hitters := slices.DeleteFunc(slices.Clone(free), func(c *Candidate) bool {
		return !c.Attacks || c.orderKill(src.NPC) <= 0 || found(c, o.Items)
	})
	slices.SortStableFunc(hitters, func(a, b *Candidate) int {
		return cmp.Or(
			cmp.Compare(DropShare(b.Level, src.Level), DropShare(a.Level, src.Level)),
			cmp.Compare(a.EarnHour, b.EarnHour), cmp.Compare(a.Level, b.Level), cmp.Compare(a.Account, b.Account))
	})
	return hitters
}

// driveGroup is the group led by d against src, nil for none: d a Damage leader that hits src, a
// healer, a spoiler for a SPOIL source, then the ranked hitters (driveHitters) as many as the best
// prefix finds scrolls with: a hitter higher up cuts the drops of the whole party (DropShare), so it
// is taken only where its kills outweigh the cut.
func (pl *planner) driveGroup(d *Candidate, o *HuntOrder, src *DriveSource, free, ranked []*Candidate, size int) *driveGroup {
	if d.Role() != RoleDamage || !d.Attacks || d.orderKill(src.NPC) <= 0 || found(d, o.Items) {
		return nil
	}
	g := solo(d)
	used := map[string]bool{d.Account: true}
	healer := pl.nearest(g, free, used, (*Candidate).healer)
	if healer == nil {
		return nil
	}
	used[healer.Account] = true
	g.add(healer)
	cs := []*Candidate{d, healer}
	if src.Spoil && !d.Spoils {
		sp := pl.nearest(g, free, used, func(c *Candidate) bool {
			return c.Attacks && c.Spoils && c.orderKill(src.NPC) > 0 && !found(c, o.Items)
		})
		if sp == nil {
			return nil
		}
		used[sp.Account] = true
		g.add(sp)
		cs = append(cs, sp)
	}
	hitters := slices.DeleteFunc(slices.Clone(ranked), func(c *Candidate) bool { return used[c.Account] })
	bestCS, bestRate := slices.Clone(cs), 0.0
	var spot OrderSpot
	var spotOK bool
	try := func(cs []*Candidate) {
		s, ok := huntSpot(o, cs)
		if !ok {
			return
		}
		if r := driveRate(src, s, cs); r > bestRate {
			bestCS, bestRate, spot, spotOK = slices.Clone(cs), r, s, true
		}
	}
	try(cs)
	for _, c := range hitters {
		if len(cs) >= size {
			break
		}
		if !pl.fits(g, c) {
			continue
		}
		g.add(c)
		cs = append(cs, c)
		try(cs)
	}
	recv := receiver(o, bestCS)
	if !spotOK || recv == "" || bestRate <= 0 {
		return nil
	}
	var earn float64
	for _, c := range bestCS {
		earn += c.EarnHour
	}
	return &driveGroup{src: src, cs: bestCS, spot: spot, recv: recv, rate: bestRate, earn: earn}
}
