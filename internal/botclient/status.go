package botclient

import (
	"cmp"
	"fmt"
	"slices"
	"sync/atomic"
	"time"
)

// statusEvery is the least time between two snapshots a session's brain
// publishes.
const statusEvery = time.Second

// BotState is where a Bot is in its loop of sessions.
type BotState uint8

// The states of a Bot.
const (
	// StateNew is a bot whose Run has not started.
	StateNew BotState = iota
	// StateWaiting waits for its turn of the login gate.
	StateWaiting
	// StateEntering logs in and enters the world.
	StateEntering
	// StateOnline plays a session in the world.
	StateOnline
	// StateReconnecting waits before its next attempt; Status.Err is why
	// the last one ended.
	StateReconnecting
	// StateStopped is a bot whose Run returned; Status.Err is why.
	StateStopped
)

var stateNames = [...]string{
	StateNew:          "new",
	StateWaiting:      "waiting for the gate",
	StateEntering:     "entering",
	StateOnline:       "online",
	StateReconnecting: "reconnecting",
	StateStopped:      "stopped",
}

func (s BotState) String() string {
	if int(s) < len(stateNames) {
		return stateNames[s]
	}
	return fmt.Sprintf("BotState(%d)", uint8(s))
}

// Status is a snapshot of a Bot (Bot.Status). It is immutable once
// published: Members, Crafter and Build are shared by every copy and must not be
// changed.
// Between sessions it keeps what the last session saw of the character.
type Status struct {
	// At is when it was taken, on the bot's clock.
	At    time.Time
	State BotState
	// Character is the character's name, "" until known.
	Character      string
	ClassID, Level int32
	HP, MaxHP      int32
	MP, MaxMP      int32
	CP, MaxCP      int32
	Position       Point
	// RunSpeed is the run speed the server gave last, its penalties
	// applied (UserInfo), and Running whether the bot runs rather than
	// walks.
	RunSpeed int32
	Running  bool
	// Load and MaxLoad are the carried weight and the weight limit, 0
	// until known; Weight is Load in percent of MaxLoad, and WeightPenalty
	// the server's weight band for it (weightBand, 0-4: 2 and 3 halve the
	// move speed, 4 stops the bot).
	Load, MaxLoad int32
	Weight        int32
	WeightPenalty int32
	// Stash is how the last half-speed stash ended (docs/items.md section
	// 7, #449): the deposit, in the bot's own warehouse, of the kept items
	// it does not use while its load is in the half-speed band.
	// WarehouseUnreachable reports no warehouse keeper (none on the travel
	// map, or none reached), WarehouseShort the fee unpaid, WarehouseFull
	// no slot; zero before any.
	Stash WarehouseResult
	// GradePenalty is set while the server holds the grade penalty on the
	// bot: a worn piece above its Expertise grade slows it (skill 4267).
	// DeathPenalty is its death penalty level (0-15).
	GradePenalty bool
	DeathPenalty int32
	// Town is the town of the travel map nearest to Position, nil without
	// a travel map (BrainConfig.Travel). TownName is its name (townNames)
	// while Position lies in its town zone, InTown then set, or within
	// nearTownRadius of it; "" farther, and for a town the server has no
	// name for.
	Town     *Point
	TownName string
	InTown   bool
	// PaidTowns are the towns other than Town the bot's adena pays a
	// gatekeeper trip to and its way back from (paidTowns, #995), none
	// without a travel map or with karma.
	PaidTowns []Point
	// Preset is the persona preset the bot plays (BotConfig.Preset).
	Preset string
	// PartyOff is true for a persona that leaves the party out
	// (Persona.Features): no party order is carried out (ErrNoPartyFeature),
	// and the organizer seats it nowhere.
	PartyOff bool
	// Rule is the rule of the latest decision while online.
	Rule string
	// Spot is the npcmaker name of the farming spot the bot holds in its
	// spot registry (BrainConfig.Spots), "" while it holds none.
	// Earning is set while that spot is an earning spot (the earning mode,
	// #527): a bot under a death penalty that no spot fits farms it for
	// the adena a Scroll: Recovery costs.
	Spot    string
	Earning bool
	// Walk is "unreachable: <reason>" while the bot's latest walk ended
	// with no route that holds (blocked, desync, door, watchdog, no route,
	// isolated, no nav), "" otherwise (docs/navigation.md, "Walker").
	Walk string
	// Stuck is "stuck: death penalty unaffordable" while the earning mode
	// gave up on the bot (#772): its death penalty left it no kill in
	// SpotPolicy.EarnGiveUp, so it claims no spot and holds in town until
	// its pause before a retry ends (SpotPolicy.EarnRetry, #820); ""
	// otherwise, a retry included.
	Stuck string
	// NoSpot is why the bot holds no spot (#905), "" while it farms one,
	// travels to one or Stuck says why: "no spot: <reason>", a party
	// member following its leader, a town spell, the town preparation, or
	// its latest pick finding every spot of its level in reach full, none
	// in walking reach nor by a trip its adena pays (and every far walk to
	// one past Wander unsafe, claimFar, #915), or no place on the
	// navigation.
	NoSpot string
	// Stranded is true while the bot, in no party, is stranded where it
	// stands (#946: NoSpot says none of its level in walking reach and no
	// trip its adena pays, or none fits it): the organizer gives it first
	// to a party whose leader is above it.
	Stranded bool
	// Carried is true while the bot is in a party it joined stranded
	// (#946), which carries it until the party ends: the organizer keeps a
	// carried pvp bot in its party (#957).
	Carried bool
	// Errand is the town errand that holds the bot off a spot while online
	// (statusErrand, #1045): the rule of its latest decision when it walks the
	// bot to a town NPC ("train", "classchange", "shop" and the like), "store"
	// while a private store opens or stands open, "travel" on a gatekeeper trip
	// of its own (a leader's carry trip is none), else
	// "preparing" while the town preparation holds it; "" for none, and
	// offline. The organizer hands no stranded bot to a leader on one.
	Errand string
	// NoWayOut is true while NoSpot says the bot cannot leave where it
	// stands for a spot (noWayOut, #1045): none of its level in walking
	// reach and no trip its adena pays, every far walk unsafe, none that
	// fits it, off the navigation, or in water with no landing. The
	// organizer hands no stranded bot to a leader with none.
	NoWayOut bool
	// CarryTrip is true while the bot leads a bot party that carries a
	// stranded member and its gatekeeper trip to a spot of the party's band
	// is planned or under way (carryTrip, #1045), the fare call included:
	// the organizer holds the party's no-spot timer while it stands.
	CarryTrip bool
	// PartyCall is why the bot's preset holds it out of its farming phase
	// while online (partyCall, #1008): "town spell", "store", "arena",
	// "duel" or "hunt"; "" while it farms, and offline. The organizer
	// groups none such and drops it from an auto party.
	PartyCall string
	// HuntTargets are a workshop's hunt targets while online (huntTargets,
	// #1019): the templates its huntWants hold, sorted; nil for a bot of
	// another preset and offline. HuntSpoils is true while such a workshop
	// spoils the monsters it fights (spoilsKills). The organizer gives a
	// workshop first to a party whose spot drops one of them, or spoils one
	// for a workshop that spoils.
	HuntTargets []int32
	HuntSpoils  bool
	// SpotDrops and SpotSpoils are the templates the monsters of the spot
	// the bot farms drop and yield to a spoil, sorted (spotItems, #1019),
	// while it leads a party; nil otherwise and offline.
	SpotDrops, SpotSpoils []int32
	// Spoils, Attacks, SignsEvents, EarnHour, OrderKills, Sells and Found
	// are what the organizer plans a demand party by while online (DH5,
	// demandStatus): the bot spoils the monsters it fights (spoilsKills);
	// it hits them, false for a class restraint covers in a bot party
	// (mateRestrained: a healer or buffer, no spoiler, party_restraint on);
	// the Seven Signs events whose spots it farms now (signsFarms); the
	// adena an hour plus the hunt items' worth an hour of the spot it farms
	// (earnHour, exp not converted); its kill times against the templates
	// of the ledger's top hunt orders (orderKills); the wanted items it
	// holds a sale route for (demandWants); and the wanted items its want
	// claims found. The last four sorted, refreshed every demandGap but
	// Found; all zero offline.
	Spoils, Attacks bool
	SignsEvents     []string
	EarnHour        float64
	OrderKills      []OrderKill
	Sells, Found    []int32
	// Leader is the party leader's name, the bot's own when it leads, and
	// Members the other members' names in order; empty outside a party.
	Leader  string
	Members []string
	// Sighted is every named player in sight, sorted by name then object
	// id, while online; nil offline. The panel resolves a character name
	// to its object id over it (#868).
	Sighted []SightedPlayer
	// ClanID is the bot's clan, 0 for none, and ClanLeader its leader's
	// name, "" until the clan's roster arrived.
	ClanID     int32
	ClanLeader string
	// Crafter is the crafter's cycle while online, nil for a bot that
	// plays none (BrainConfig.CraftBoard, Persona.Crafter) and offline.
	Crafter *CrafterStatus
	// Build is the build the bot plays (BuildStatus), nil for a persona
	// with no role and before the first session's entry.
	Build *BuildStatus
	// PvP is the bot's PvP view (PvPStatus) while online; between sessions
	// it keeps the last session's.
	PvP *PvPStatus
	// Order is the standing order of the panel, the zero Command for none.
	Order Command
	// Party is the party slot, "lead A B" or "join L A B", "" for none
	// (docs/parties/orders.md).
	Party string
	// Whispered is true while a GM's whispered follow, assist, stay or go
	// holds the session: a lead or a join then answers ErrWhispered.
	Whispered bool
	// PartyLeft is why the brain last cleared its own party slot this run,
	// "left" or "timeout"; "" while a slot is set or after an unparty.
	PartyLeft string
	// Heals is true while the skill list holds the heal of the bot's row
	// (docs/parties/composition.md, "Healer"): 1011, 1015 or 1027 for a
	// mystic, Cleric, Elven Oracle or Shillien Oracle line, 1229 for an
	// Orc Shaman line. Between sessions it keeps the last session's.
	Heals bool
	// BuffsMissing are a buffer's kit buffs missing on each member of its
	// party, itself included, by name (buffsMissing); nil for a bot that is
	// no buffer or in no party. BuffsLapsed counts the kit buffs it put on
	// members that lapsed within the last hour (buffLapseEvent).
	BuffsMissing map[string][]int32
	BuffsLapsed  int
	// Ledger is the bot's valuables ledger, by template and enchant, as its
	// owner keeps it across process restarts (BotConfig.Ledger): the last
	// session's between sessions, the restored one before the first.
	Ledger []LedgerEntry
	// Project is the bot's open recipe project, nil for none, as its owner
	// keeps it across process restarts (BotConfig.Project): the last
	// session's when offline (docs/crafter-market.md section 7.4).
	Project *Project
	// Reconnects counts the bot's attempts after its first.
	Reconnects int
	// Err is why the latest attempt ended, or why the bot stopped; nil
	// while none ended.
	Err error
}

// BuildStatus is the build a bot plays (Brain.build, docs/strategy.md
// section 10): its role, the first profession its line heads for or plays
// (Build.Branch, 0 for none) and its kit's skill ids in their kit order.
type BuildStatus struct {
	Role   Role
	Branch int32
	// Skills are the skills the kit learns at a trainer; Rotation, Buffs,
	// Heals and Toggles the skills it casts.
	Skills, Rotation, Buffs, Heals, Toggles []int32
}

// buildStatus is bd's BuildStatus; its slices are its own, since a
// published Status is shared.
func buildStatus(bd Build) *BuildStatus {
	k := &bd.Kit
	v := &BuildStatus{Role: bd.Role, Branch: bd.Branch, Skills: slices.Clone(k.Skills)}
	for _, s := range k.Rotation {
		v.Rotation = append(v.Rotation, s.Skill)
	}
	for _, s := range k.Buffs {
		v.Buffs = append(v.Buffs, s.Skill)
	}
	for _, s := range k.Heals {
		v.Heals = append(v.Heals, s.Skill)
	}
	for _, s := range k.Toggles {
		v.Toggles = append(v.Toggles, s.Skill)
	}
	return v
}

// statusBoard is a Bot's published snapshot. Run's goroutine is its one
// writer; any goroutine reads it.
type statusBoard struct {
	cur atomic.Pointer[Status]
	// at is the brain's last publication, owned by the writer.
	at time.Time
}

func (s *statusBoard) Load() Status    { return *s.cur.Load() }
func (s *statusBoard) Store(st Status) { s.cur.Store(&st) }

// Status is the bot's latest snapshot. It is safe from any goroutine.
func (b *Bot) Status() Status { return b.link.board.Load() }

// publish publishes the bot's offline state, keeping what the last session
// saw; err, when set, becomes the snapshot's error. It runs on Run's
// goroutine.
func (b *Bot) publish(state BotState, err error) {
	st := b.link.board.Load()
	st.At, st.State, st.Rule, st.Spot, st.Walk, st.Stuck, st.Crafter = b.cfg.Clock.Now(), state, "", "", "", "", nil
	st.Character, st.Order, st.Reconnects = cmp.Or(b.char.Name, st.Character), b.link.order.cmd, b.reconnects
	st.Party, st.Whispered, st.PartyLeft, st.PartyCall = b.link.party.String(), false, b.link.partyLeft, ""
	st.Errand, st.CarryTrip = "", false
	st.HuntTargets, st.HuntSpoils, st.SpotDrops, st.SpotSpoils = nil, false, nil, nil
	st.Spoils, st.Attacks, st.SignsEvents, st.EarnHour, st.OrderKills, st.Sells, st.Found = false, false, nil, 0, nil, nil, nil
	// An offline bot has nothing in sight.
	st.Sighted = nil
	// The session's brain, which owned the ledger, has returned.
	st.Ledger, st.Project = b.valuables.ledger(), b.projects.status()
	if err != nil {
		st.Err = err
	}
	b.link.board.Store(st)
}

// publishStatus publishes the bot's snapshot online at now: at once when
// force, else at most once every statusEvery.
func (b *Brain) publishStatus(now time.Time, force bool) {
	l := b.cfg.link
	if l == nil || !force && now.Sub(l.board.at) < statusEvery {
		return
	}
	l.board.at = now
	st, w := l.board.Load(), b.world
	s := &w.Self
	st.At, st.State, st.Rule, st.Order = now, StateOnline, b.lastRule, l.order.cmd
	st.Party, st.Whispered, st.PartyLeft = l.party.String(), b.orders.whispered, l.partyLeft
	st.Spot, st.Earning, st.Walk, st.Stuck = "", false, b.walk.failed(), ""
	if b.spot.earn.stuck {
		st.Stuck = stuckEarning
	}
	st.NoSpot = b.spotWhy()
	st.NoWayOut = noWayOut(st.NoSpot)
	st.Stranded = !w.Party.In() && b.stranded()
	st.Carried = w.Party.In() && b.partyStrand.carried
	st.PartyCall = b.partyCall(now)
	st.Errand, st.CarryTrip = b.statusErrand(), b.carryTrip()
	if b.spot.farming() {
		st.Spot, st.Earning = b.cfg.Spots.spots[b.spot.idx].Maker, b.spot.earning
	}
	st.Character, st.ClassID, st.Level = s.Name, s.ClassID, s.Level
	st.HP, st.MaxHP, st.MP, st.MaxMP, st.CP, st.MaxCP = s.HP, s.MaxHP, s.MP, s.MaxMP, s.CP, s.MaxCP
	st.Position = s.Position(now)
	st.RunSpeed, st.Running, st.Load, st.MaxLoad, st.Weight = s.RunSpeed, s.Running, s.Load, s.MaxLoad, 0
	if s.MaxLoad > 0 {
		st.Weight = int32(int64(s.Load) * 100 / int64(s.MaxLoad))
	}
	st.PartyOff = !b.persona.Has(FeatureParty)
	st.WeightPenalty, st.GradePenalty, st.DeathPenalty = weightBand(s.Load, s.MaxLoad), w.GradePenalty(), s.DeathPenalty
	st.Stash = b.wh.stashed
	st.Stash.Rows = slices.Clone(st.Stash.Rows)
	b.townStatus(&st)
	st.PaidTowns = b.paidTowns(st.Town)
	st.ClanID, st.ClanLeader = w.Clan.ID, w.Clan.Leader
	st.Heals = rowHeals(s.ClassID, w.Skills)
	st.BuffsMissing, st.BuffsLapsed = b.buffsMissing(now), len(b.lapsesWithin(now))
	st.Crafter = b.crafterStatus(now)
	st.Build = nil
	if b.persona.Role != RoleNone {
		st.Build = buildStatus(b.build())
	}
	st.PvP = b.pvpStatus()
	st.Ledger, st.Project = b.cfg.valuables.ledger(), b.cfg.projects.status()
	st.HuntTargets, st.HuntSpoils = b.huntTargets(now)
	b.demandStatus(&st, now)
	st.Leader, st.Members, st.SpotDrops, st.SpotSpoils = "", nil, nil, nil
	if p := &w.Party; p.In() {
		if p.LeaderID == s.ObjectID {
			st.Leader = s.Name
			if b.spot.farming() {
				st.SpotDrops, st.SpotSpoils = b.spotItems(b.spot.idx)
			}
		} else if m := p.Members[p.LeaderID]; m != nil {
			st.Leader = m.Name
		}
		for _, m := range p.Members {
			st.Members = append(st.Members, m.Name)
		}
		slices.Sort(st.Members)
	}
	st.Sighted = sightedPlayers(w.Objects)
	l.board.Store(st)
}

// SightedPlayer is a player in a bot's sight.
type SightedPlayer struct {
	ObjectID int32
	Name     string
}

// sightedPlayers lists the named players of objs, sorted by name then
// object id, in a new slice: the snapshot is immutable once published.
func sightedPlayers(objs map[int32]*Object) []SightedPlayer {
	var out []SightedPlayer
	for id, o := range objs {
		if o.Kind == KindPlayer && o.Name != "" {
			out = append(out, SightedPlayer{ObjectID: id, Name: o.Name})
		}
	}
	slices.SortFunc(out, func(a, b SightedPlayer) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ObjectID, b.ObjectID))
	})
	return out
}

// classProphet is the Cleric's buffer profession (data/xml/classes): its
// row keeps the heals the Cleric learned.
const classProphet int32 = 17

// rowHeals reports a skill list holding the heal of classID's row: 1011
// Heal, 1015 Battle Heal or 1027 Group Heal for a human, elven or dark
// mystic, a Cleric, Elven Oracle or Shillien Oracle and the professions
// after them, 1229 Chant of Life for an Orc Shaman or Warcryer. No other
// row heals a party: an orc mystic's 1090 Life Drain heals only itself.
func rowHeals(classID int32, skills map[int32]KnownSkill) bool {
	switch classID {
	case classHumanMystic, classElvenMystic, classDarkMystic,
		classCleric, classBishop, classProphet, classElvenOracle, classElvenElder,
		classShillienOracle, classShillienElder:
		return hasSkill(skills, skillHeal) || hasSkill(skills, skillBattleHeal) || hasSkill(skills, SkillGroupHeal)
	case classOrcShaman, classWarcryer:
		return hasSkill(skills, SkillChantLife)
	}
	return false
}

// hasSkill reports id in skills.
func hasSkill(skills map[int32]KnownSkill, id int32) bool {
	_, ok := skills[id]
	return ok
}

// travelTowns are the travel map's towns (Brain.towns, filled on first
// use), none without a travel map.
func (b *Brain) travelTowns() []Point {
	if b.towns == nil && b.cfg.Travel != nil {
		b.towns = b.cfg.Travel.Towns()
	}
	return b.towns
}

// nearestTown is the town of the travel map nearest to at, nil without a
// travel map or towns.
func (b *Brain) nearestTown(at Point) *Point {
	towns := b.travelTowns()
	var best *Point
	for i := range towns {
		if best == nil || Dist2D(at, towns[i]) < Dist2D(at, *best) {
			best = &towns[i]
		}
	}
	if best == nil {
		return nil
	}
	t := *best
	return &t
}

// noWayOut reports whether why, the bot's NoSpot (spotWhy), leaves it no way
// out of where it stands to a spot (Status.NoWayOut, #1045): every reason
// stranded holds, and off the navigation or in water with no landing. A
// full spot, a town spell, the preparation or following a leader is none
// such: the bot moves on by itself.
func noWayOut(why string) bool {
	switch why {
	case noSpotNone, noSpotRoute, noSpotUnfit, noSpotUnplaced, noSpotWater:
		return true
	}
	return false
}
