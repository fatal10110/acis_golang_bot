package botclient_test

// What the rest of the process reads of a brain's Status (docs/composition.md
// section 1, BT4): the organizer, the panel and the registry read two brains
// alike, so every field one of them reads has a row here with what it holds
// and when it changes. TestSpecStatusReaders takes the list from the code.

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang/shared/model/zone"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// statusSeen are the snapshots the histories took, by moment.
type statusSeen map[string]botclient.Status

// take plays s on past the publication throttle and keeps the snapshot as
// moment.
func (seen statusSeen) take(s *spec, moment string) {
	s.t.Helper()
	s.framesFor(10 * time.Second)
	seen[moment] = s.d.Bot().Status()
}

// statusRow is one Status field read outside the brain: its value at one
// moment of a history and, after what changes it, at another. read, when
// set, is the part of the field the row asserts.
type statusRow struct {
	field     string
	read      func(botclient.Status) any
	from      string
	was       any
	to        string
	is        any
	changedBy string
	// later is a row whose history needs a feature the new brain lacks
	// (TestSpecStatusLater).
	later bool
}

const (
	statusHide   int32 = 1864
	statusBuyer  int32 = 0x10000007
	statusGM     int32 = 0x10000009
	statusSword  int32 = 0x30000021
	statusRecipe int32 = 7
)

var errStatusLost = errors.New("connection lost")

var statusRows = []statusRow{
	// The session and the character.
	{
		field: "At", read: func(st botclient.Status) any { return st.At.Sub(specStart) },
		from: "life/entered", was: time.Duration(0), to: "life/throttled", is: time.Duration(0),
		changedBy: "nothing within a second of the last publication",
	},
	{
		field: "At", read: func(st botclient.Status) any { return st.At.Sub(specStart) >= time.Second },
		from: "life/throttled", was: false, to: "life/played", is: true, changedBy: "a decision a second or more after the last publication",
	},
	{field: "State", from: "life/new", was: botclient.StateNew, to: "life/entered", is: botclient.StateOnline, changedBy: "the session's start"},
	{field: "State", from: "life/played", was: botclient.StateOnline, to: "life/offline", is: botclient.StateReconnecting, changedBy: "the session's end"},
	{field: "Character", from: "life/new", was: "", to: "life/entered", is: "bot1", changedBy: "the first session"},
	{field: "Character", from: "life/entered", was: "bot1", to: "life/offline", is: "bot1", changedBy: "nothing: kept between sessions"},
	{field: "ClassID", from: "life/entered", was: int32(10), to: "life/played", is: botclient.SorcererID, changedBy: "UserInfo"},
	{field: "Level", from: "life/entered", was: int32(20), to: "life/played", is: int32(21), changedBy: "UserInfo"},
	{field: "HP", from: "life/entered", was: int32(100), to: "life/played", is: int32(40), changedBy: "StatusUpdate"},
	{field: "MaxHP", from: "life/entered", was: int32(100), to: "life/played", is: int32(120), changedBy: "StatusUpdate"},
	{field: "MP", from: "life/entered", was: int32(100), to: "life/played", is: int32(30), changedBy: "StatusUpdate"},
	{field: "MaxMP", from: "life/entered", was: int32(100), to: "life/played", is: int32(130), changedBy: "StatusUpdate"},
	{field: "CP", from: "life/entered", was: int32(50), to: "life/played", is: int32(10), changedBy: "StatusUpdate"},
	{field: "MaxCP", from: "life/entered", was: int32(60), to: "life/played", is: int32(70), changedBy: "StatusUpdate"},
	{field: "Position", from: "life/entered", was: botclient.Point{}, to: "life/played", is: botclient.Point{X: 500, Y: 20}, changedBy: "UserInfo, a walk"},
	{field: "DeathPenalty", from: "life/entered", was: int32(0), to: "life/played", is: int32(2), changedBy: "EtcStatusUpdate and message 1916"},
	{
		field: "Sighted", read: func(st botclient.Status) any { return st.Sighted },
		from: "life/entered", was: []botclient.SightedPlayer(nil),
		to: "life/played", is: []botclient.SightedPlayer{{ObjectID: statusBuyer, Name: "buyer"}}, changedBy: "a player coming into sight",
	},
	{
		field: "Sighted", from: "life/played", was: []botclient.SightedPlayer{{ObjectID: statusBuyer, Name: "buyer"}},
		to: "life/offline", is: []botclient.SightedPlayer(nil), changedBy: "the session's end",
	},
	{field: "PvP", read: statusPvPKills, from: "life/new", was: int32(-1), to: "life/entered", is: int32(0), changedBy: "the session's start"},
	{field: "PvP", read: statusPvPKills, from: "life/played", was: int32(3), to: "life/offline", is: int32(3), changedBy: "UserInfo; kept between sessions"},
	{field: "Preset", from: "life/new", was: "support", to: "life/reentered", is: "support", changedBy: "nothing: the Bot's configuration"},
	{field: "Build", read: statusRole, from: "life/new", was: botclient.RoleNone, to: "life/entered", is: botclient.RoleSupport, changedBy: "the first session's entry"},
	{field: "Reconnects", from: "life/played", was: 0, to: "life/reentered", is: 1, changedBy: "an attempt after the first, kept by the brain's publication"},
	{field: "Err", read: statusError, from: "life/played", was: "", to: "life/reentered", is: "connection lost", changedBy: "an attempt ending, kept by the brain's publication"},

	// The rule, the errand and the walk.
	{field: "Rule", from: "trainer/entered", was: "", to: "trainer/visiting", is: "train", changedBy: "a decision"},
	{field: "Rule", from: "trainer/visiting", was: "train", to: "trainer/offline", is: "", changedBy: "the session's end"},
	{field: "Errand", from: "trainer/entered", was: "", to: "trainer/visiting", is: "train", changedBy: "a town errand"},
	{field: "Errand", from: "trainer/visiting", was: "train", to: "trainer/offline", is: "", changedBy: "the session's end"},
	{field: "Walk", from: "walk/entered", was: "", to: "walk/failed", is: "unreachable: no nav", changedBy: "a walk ending with no route"},
	{
		field: "Order", read: func(st botclient.Status) any { return st.Order.String() },
		from: "slot/entered", was: botclient.Command{}.String(), to: "slot/ordered", is: botclient.Command{Kind: botclient.CommandStay}.String(), changedBy: "a panel order",
	},
	{field: "Party", from: "slot/entered", was: "", to: "slot/slotted", is: "join Beth", changedBy: "a party order"},
	{field: "Party", from: "slot/slotted", was: "join Beth", to: "slot/strange", is: "", changedBy: "a party the order does not name"},
	{field: "PartyLeft", from: "slot/slotted", was: "", to: "slot/strange", is: "left", changedBy: "the brain clearing its own slot"},
	{field: "Whispered", from: "whisper/entered", was: false, to: "whisper/held", is: true, changedBy: "a GM's whispered stay"},
	{field: "Whispered", from: "whisper/held", was: true, to: "whisper/replaced", is: false, changedBy: "a panel order"},
	{field: "PartyOff", from: "life/entered", was: false, to: "solo/entered", is: true, changedBy: "nothing within a run: the persona's feature set"},

	// Spots and travel.
	{field: "Spot", from: "farm/new", was: "", to: "farm/farming", is: hereSpot, changedBy: "a spot claimed"},
	{field: "Spot", from: "farm/farming", was: hereSpot, to: "farm/offline", is: "", changedBy: "the session's end"},
	{field: "NoSpot", from: "strand/entered", was: "", to: "strand/stranded", is: "no spot: none on the map fits it by the model, none of its level in walking reach", changedBy: "no spot to pick"},
	{field: "NoSpot", from: "strand/stranded", was: "no spot: none on the map fits it by the model, none of its level in walking reach", to: "strand/carried", is: "no spot: follows its party leader", changedBy: "joining a party"},
	{field: "NoWayOut", from: "strand/entered", was: false, to: "strand/stranded", is: true, changedBy: "no spot to pick"},
	{field: "Stranded", from: "strand/entered", was: false, to: "strand/stranded", is: true, changedBy: "no spot to pick"},
	{field: "NoWayOut", from: "strand/stranded", was: true, to: "strand/carried", is: false, changedBy: "joining a party"},
	{field: "Stranded", from: "strand/stranded", was: true, to: "strand/carried", is: false, changedBy: "joining a party"},
	{field: "Carried", from: "strand/stranded", was: false, to: "strand/carried", is: true, changedBy: "joining a party while stranded"},
	{field: "Stuck", from: "earn/claimed", was: "", to: "earn/gaveUp", is: "stuck: death penalty unaffordable", changedBy: "earning with no kill for EarnGiveUp"},
	{field: "Town", read: statusTown, from: "town/noMap", was: botclient.Point{X: -1}, to: "town/near", is: botclient.Point{X: 2000}, changedBy: "a travel map"},
	{field: "TownName", from: "town/far", was: "", to: "town/near", is: "Gludio", changedBy: "coming within reach of a town"},
	{field: "InTown", from: "town/near", was: false, to: "town/inside", is: true, changedBy: "walking into its zone"},
	{field: "PaidTowns", from: "paid/poor", was: []botclient.Point(nil), to: "paid/rich", is: []botclient.Point{{X: botclient.TravelDest}}, changedBy: "adena for the trip and back"},
	{field: "CarryTrip", from: "carry/entered", was: false, to: "carry/trip", is: true, changedBy: "a carrying leader's gatekeeper trip", later: true},

	// The party.
	{field: "Leader", from: "strand/stranded", was: "", to: "strand/carried", is: leaderName, changedBy: "a party window"},
	{field: "Leader", from: "lead/entered", was: "", to: "lead/farming", is: "bot1", changedBy: "leading a party"},
	{field: "Members", from: "strand/stranded", was: []string(nil), to: "strand/carried", is: []string{leaderName}, changedBy: "a party window"},
	{field: "SpotDrops", from: "lead/entered", was: []int32(nil), to: "lead/farming", is: []int32{botclient.HuntScroll}, changedBy: "a leader farming a spot"},
	{field: "SpotSpoils", from: "lead/entered", was: []int32(nil), to: "lead/farming", is: []int32{botclient.HuntOre, botclient.HuntGem}, changedBy: "a leader farming a spot"},
	{field: "EarnHour", read: func(st botclient.Status) any { return st.EarnHour > 0 }, from: "lead/entered", was: false, to: "lead/farming", is: true, changedBy: "holding a spot, read once a minute", later: true},
	{field: "Heals", from: "buffer/entered", was: false, to: "buffer/learned", is: true, changedBy: "the heal in the skill list"},
	{field: "Heals", from: "buffer/learned", was: true, to: "buffer/offline", is: true, changedBy: "nothing: kept between sessions"},
	{
		field: "BuffsMissing", from: "buffer/learned", was: map[string][]int32(nil),
		to: "buffer/party", is: map[string][]int32{"bot1": {botclient.SkillMight, botclient.SkillShield}, leaderName: {botclient.SkillMight, botclient.SkillShield}},
		changedBy: "a party without its buffs",
	},
	{field: "BuffsLapsed", from: "buffer/party", was: 0, to: "buffer/lapsed", is: 2, changedBy: "two buffs gone from a member"},
	{field: "PartyCall", from: "workshop/noSpells", was: "", to: "workshop/town", is: "town spell", changedBy: "the preset's own schedule", later: true},

	// Demand hunts and crafting.
	{field: "HuntTargets", from: "workshop/noSpells", was: []int32(nil), to: "workshop/town", is: []int32{botclient.HuntScroll}, changedBy: "playing the workshop", later: true},
	{field: "HuntSpoils", from: "workshop/noSpells", was: false, to: "workshop/town", is: true, changedBy: "playing the workshop with its Spoil"},
	{field: "Spoils", from: "workshop/entered", was: false, to: "workshop/town", is: true, changedBy: "a kit that spoils", later: true},
	{field: "Attacks", from: "workshop/town", was: true, to: "workshop/healer", is: false, changedBy: "the class: a healer holds back in a bot party", later: true},
	{field: "SignsEvents", from: "signs/entered", was: []string(nil), to: "signs/member", is: []string{"ssq_event"}, changedBy: "the priest taking its sign-up", later: true},
	{field: "Sells", from: "demand/noDemand", was: []int32(nil), to: "demand/wanted", is: []int32{statusHide}, changedBy: "a buyer's posted demand", later: true},
	{field: "Found", from: "demand/wanted", was: []int32(nil), to: "demand/found", is: []int32{statusHide}, changedBy: "the wanted item arriving", later: true},
	{field: "OrderKills", read: statusOrderNPCs, from: "demand/noLedger", was: []int32(nil), to: "demand/ledger", is: []int32{botclient.HuntToadNPC}, changedBy: "the ledger's first build", later: true},
	{field: "Crafter", read: statusCraftPhase, from: "crafter/noBoard", was: "", to: "crafter/idle", is: "idle", changedBy: "a crafter's persona and a craft board", later: true},
	{field: "Crafter", read: statusCraftPhase, from: "crafter/idle", was: "idle", to: "crafter/offline", is: "", changedBy: "the session's end", later: true},

	// What the owner keeps across restarts.
	{field: "Ledger", read: func(st botclient.Status) any { return len(st.Ledger) }, from: "kept/new", was: 0, to: "kept/held", is: 1, changedBy: "a valuable carried", later: true},
	{field: "Ledger", read: func(st botclient.Status) any { return len(st.Ledger) }, from: "kept/held", was: 1, to: "kept/offline", is: 1, changedBy: "nothing: kept between sessions", later: true},
	{field: "Project", read: statusProject, from: "kept/new", was: statusRecipe, to: "kept/offline", is: statusRecipe, changedBy: "nothing: the Bot starts with the restored one"},
}

// statusUnread are the Status fields nothing outside the brain reads.
var statusUnread = []string{
	"RunSpeed", "Running", "Load", "MaxLoad", "Weight", "WeightPenalty", "Stash", "GradePenalty", "Earning", "ClanID", "ClanLeader",
}

func statusPvPKills(st botclient.Status) any {
	if st.PvP == nil {
		return int32(-1)
	}
	return st.PvP.PvPKills
}

func statusRole(st botclient.Status) any {
	if st.Build == nil {
		return botclient.RoleNone
	}
	return st.Build.Role
}

func statusError(st botclient.Status) any {
	if st.Err == nil {
		return ""
	}
	return st.Err.Error()
}

// statusTown is the town's point, X -1 for none.
func statusTown(st botclient.Status) any {
	if st.Town == nil {
		return botclient.Point{X: -1}
	}
	return *st.Town
}

func statusCraftPhase(st botclient.Status) any {
	if st.Crafter == nil {
		return ""
	}
	return st.Crafter.Phase
}

func statusOrderNPCs(st botclient.Status) any {
	var npcs []int32
	for _, k := range st.OrderKills {
		npcs = append(npcs, k.NPC)
	}
	return npcs
}

func statusProject(st botclient.Status) any {
	if st.Project == nil {
		return int32(0)
	}
	return st.Project.Recipe
}

// statusHistory is a play of the brain that takes the snapshots whose moments
// start with its name.
type statusHistory struct {
	name string
	play func(*testing.T, statusSeen)
}

var statusHistories = []statusHistory{
	{"life", statusLife},
	{"trainer", statusTrainer},
	{"walk", statusWalk},
	{"slot", statusSlot},
	{"whisper", statusWhisper},
	{"farm", statusFarm},
	{"strand", statusStrand},
	{"earn", statusEarn},
	{"town", statusTownHistory},
	{"paid", statusPaid},
	{"carry", statusCarry},
	{"lead", statusLead},
	{"buffer", statusBuffer},
	{"workshop", statusWorkshop},
	{"signs", statusSigns},
	{"demand", statusDemand},
	{"crafter", statusCrafter},
	{"kept", statusKept},
	{"solo", statusSolo},
}

// momentOf is the history a moment belongs to.
func momentOf(moment string) string {
	name, _, _ := strings.Cut(moment, "/")
	return name
}

// Features: status, kernel, party.
//
// The rows the party's brain covers (the rest are TestSpecStatusLater).
func TestSpecStatus(t *testing.T) { playStatus(t, false) }

// Features: status, kernel, party, trade, market, workshop, crafting, valuables.
//
// The rows whose histories need a feature the new brain lacks: the fare's hold
// (CarryTrip), the workshop's party call, hunt targets, spoil and attacks, the
// priest's sign-ups, the market's demand (Sells, Found, OrderKills), the
// earn hour, the crafter and the valuables' ledger.
func TestSpecStatusLater(t *testing.T) { playStatus(t, true) }

// playStatus plays the histories the rows of one of the two specs read, and
// checks the rows.
func playStatus(t *testing.T, later bool) {
	var rows []statusRow
	used := map[string]bool{}
	for _, r := range statusRows {
		if r.later == later {
			rows = append(rows, r)
			used[momentOf(r.from)], used[momentOf(r.to)] = true, true
		}
	}
	seen := statusSeen{}
	for _, h := range statusHistories {
		if !used[h.name] {
			continue
		}
		if !t.Run("history/"+h.name, func(t *testing.T) { h.play(t, seen) }) {
			t.Fatalf("history %s failed", h.name)
		}
	}
	field := func(row statusRow, moment string) any {
		st, ok := seen[moment]
		if !ok {
			t.Fatalf("%s: no moment %q", row.field, moment)
		}
		if row.read != nil {
			return row.read(st)
		}
		return reflect.ValueOf(st).FieldByName(row.field).Interface()
	}
	for _, row := range rows {
		t.Run(row.field+"/"+row.to, func(t *testing.T) {
			if got := field(row, row.from); !reflect.DeepEqual(got, row.was) {
				t.Errorf("%s at %s = %#v, want %#v", row.field, row.from, got, row.was)
			}
			if got := field(row, row.to); !reflect.DeepEqual(got, row.is) {
				t.Errorf("%s at %s = %#v, want %#v (%s)", row.field, row.to, got, row.is, row.changedBy)
			}
		})
	}
}

// statusLife is one Bot's life: before its first session, a session, between
// sessions and the next one.
func statusLife(t *testing.T, seen statusSeen) {
	s := newSpecBuilt(t, specConfig(), specPlain, func(c *botclient.BotConfig) { c.Preset = "support" })
	seen["life/new"] = s.d.Bot().Status()
	self := me(10, 20, 0)
	self.CP, self.MaxCP = 50, 60
	s.enter(self)
	seen["life/entered"] = s.d.Bot().Status()
	s.feed(vitals(10, 100))
	s.want(time.Second-time.Millisecond, "rest", sitToggle) // a decision within the second
	seen["life/throttled"] = s.d.Bot().Status()

	self.ClassID, self.Level, self.Pos, self.PvPKills = botclient.SorcererID, 21, botclient.Point{X: 500, Y: 20}, 3
	s.feed(self,
		botclient.StatusUpdate{
			ObjectID: selfID,
			Set: botclient.StatusHP | botclient.StatusMaxHP | botclient.StatusMP | botclient.StatusMaxMP |
				botclient.StatusCP | botclient.StatusMaxCP,
			HP: 40, MaxHP: 120, MP: 30, MaxMP: 130, CP: 10, MaxCP: 70,
		},
		botclient.CharInfo{ObjectID: statusBuyer, Name: "buyer", Pos: botclient.Point{X: 600}},
		botclient.EtcStatusUpdate{DeathPenalty: 2}, botclient.SystemMessage{ID: 1916, Number: 2})
	seen.take(s, "life/played")

	s.d.End(s.now)
	botclient.PublishOffline(s.d.Bot(), botclient.StateReconnecting, errStatusLost)
	seen["life/offline"] = s.d.Bot().Status()
	botclient.CountReconnect(s.d.Bot())
	botclient.PublishOffline(s.d.Bot(), botclient.StateEntering, nil)
	s.enter(self)
	seen["life/reentered"] = s.d.Bot().Status()
}

// statusTrainer is a bot whose trainer comes into sight and is talked to.
func statusTrainer(t *testing.T, seen statusSeen) {
	s := newSpec(t, trainerConfig())
	s.enter(me(botclient.ClassHumanMystic, 15, 200))
	seen["trainer/entered"] = s.d.Bot().Status()
	s.feed(trainerInSight)
	click := botwire.ClientAction{ObjectID: trainerID}
	s.want(10*time.Second, "train", click) // selects it
	s.feed(botclient.MyTargetSelected{ObjectID: trainerID})
	s.want(10*time.Second, "train", click) // talks to it
	s.framesFor(2 * time.Second)           // within the wait for its page
	seen["trainer/visiting"] = s.d.Bot().Status()
	s.d.End(s.now)
	botclient.PublishOffline(s.d.Bot(), botclient.StateStopped, nil)
	seen["trainer/offline"] = s.d.Bot().Status()
}

// statusWalk is a member of a bot with no navigation whose leader is out of
// its sight.
func statusWalk(t *testing.T, seen statusSeen) {
	s := newSpec(t, specConfig())
	far := leader
	far.Pos = botclient.Point{X: 3000}
	s.enter(me(0, 20, 0), far)
	seen["walk/entered"] = s.d.Bot().Status()
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.feed(joinedBy)
	s.framesFor(30 * time.Second)
	seen.take(s, "walk/failed")
}

func statusSlot(t *testing.T, seen statusSeen) {
	s := newSpec(t, specConfig())
	s.enter(me(0, 20, 0), leader)
	seen["slot/entered"] = s.d.Bot().Status()
	s.slot(botclient.CommandStay, "")
	seen.take(s, "slot/ordered")
	s.slot(botclient.CommandJoin, "Beth")
	seen.take(s, "slot/slotted")
	s.feed(joinedBy)
	seen.take(s, "slot/strange")
}

func statusWhisper(t *testing.T, seen statusSeen) {
	cfg := specConfig()
	cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{statusGM}, Clock: botclient.NewFakeClock(specStart)})
	s := newSpec(t, cfg)
	s.enter(me(0, 20, 0))
	seen["whisper/entered"] = s.d.Bot().Status()
	s.feed(botclient.CreatureSay{ObjectID: statusGM, Type: botclient.ChatTell, Name: "GM", Text: "stay"})
	seen.take(s, "whisper/held")
	s.slot(botclient.CommandStay, "")
	seen.take(s, "whisper/replaced")
}

func statusFarm(t *testing.T, seen statusSeen) {
	var fresh botclient.Status
	s := farming(t, specConfig(), func(t *testing.T, cfg botclient.BrainConfig) *spec {
		s := newSpec(t, cfg)
		fresh = s.d.Bot().Status()
		return s
	})
	seen["farm/new"] = fresh
	seen.take(s, "farm/farming")
	s.d.End(s.now)
	botclient.PublishOffline(s.d.Bot(), botclient.StateReconnecting, nil)
	seen["farm/offline"] = s.d.Bot().Status()
}

// statusStrand is a bot with no spot of its level that then joins a party,
// which carries it (TestSpecOrderPartyEndAfterApply).
func statusStrand(t *testing.T, seen statusSeen) {
	cfg := specConfig()
	botclient.NewPartyClaims().Apply(&cfg)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "high", MinLevel: 70, MaxLevel: 75, MaximumNPCs: 3}}, 1)
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	// A stranded bot lists the party rooms at once (#1335): a frame the suite
	// has no decoder for.
	s.skipsUndecoded = true
	s.enter(me(0, 20, 0), leader)
	seen["strand/entered"] = s.d.Bot().Status()
	seen.take(s, "strand/stranded")
	s.slot(botclient.CommandJoin, leaderName)
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(joinedBy)
	seen.take(s, "strand/carried")
}

// statusEarn is a level 6 bot under a death penalty that no spot fits: it
// farms an earning spot, lands no kill there and gives up.
func statusEarn(t *testing.T, seen statusSeen) {
	cfg := specConfig()
	cfg.Persona.Potions = []int32{botclient.LesserPotion}
	cfg.Persona.Spots.EarnGiveUp = time.Minute
	cfg.Spots = botclient.NewSpotRegistry(botclient.EarnSpots(), 1)
	cfg.Travel, cfg.Nav = botclient.EarnTravel(), botclient.FixtureNav(t)
	s := newSpec(t, cfg)
	self := me(0, 6, 0)
	botclient.EarnSelf(&self)
	s.enter(self, botclient.EtcStatusUpdate{DeathPenalty: 15}, itemGained(0x30000009, 57, 1000))
	s.framesFor(10 * time.Second)
	seen.take(s, "earn/claimed")
	s.framesFor(3 * time.Minute)
	seen.take(s, "earn/gaveUp")
}

// statusTownHistory is a bot walking up to the town of a travel map.
func statusTownHistory(t *testing.T, seen statusSeen) {
	bare := newSpec(t, specConfig())
	bare.enter(me(0, 20, 0))
	seen["town/noMap"] = bare.d.Bot().Status()

	cfg := specConfig()
	cfg.Travel = botclient.FixtureTravelMap()
	form, err := zone.NewCuboid(1500, 2500, -500, 500, -500, 500)
	if err != nil {
		t.Fatal(err)
	}
	town, err := datapack.NewZone(form)
	if err != nil {
		t.Fatal(err)
	}
	town.TownID = 7
	botclient.SetTownZones(cfg.Travel, []datapack.Zone{town})
	s := newSpec(t, cfg)
	self := me(0, 20, 0)
	self.Pos = botclient.Point{X: 20000}
	s.enter(self)
	seen["town/far"] = s.d.Bot().Status()
	self.Pos = botclient.Point{}
	s.feed(self)
	seen.take(s, "town/near")
	self.Pos = botclient.Point{X: 2000}
	s.feed(self)
	seen.take(s, "town/inside")
}

// statusPaid is a bot by one town of two, without and with the adena the
// gatekeeper trip to the other and back takes.
func statusPaid(t *testing.T, seen statusSeen) {
	cfg := specConfig()
	cfg.Travel = botclient.FixtureTravelMap()
	botclient.CrossTownGates(cfg.Travel)
	cfg.Nav, _, _ = botclient.FixtureGateTrip(t)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{Maker: "there", Center: datapack.Point{X: botclient.TravelDest}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}}, 1)
	s := newSpec(t, cfg)
	self := me(0, 20, 0)
	self.Pos = botclient.Point{X: 2000}
	s.enter(self)
	seen["paid/poor"] = s.d.Bot().Status()
	s.feed(itemGained(0x30000009, 57, 5000))
	seen.take(s, "paid/rich")
}

// statusCarry is a level 30 leader carrying a stranded level 5 member, its
// own spot in reach and its member's past the wall.
func statusCarry(t *testing.T, seen statusSeen) {
	const abel int32 = 0x10000003
	claims := botclient.NewPartyClaims()
	cfg := specConfig()
	claims.Apply(&cfg)
	botclient.CarryStranded(claims, "Abel")
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Travel = botclient.FixtureTravelMap()
	cfg.Nav, _, _ = botclient.FixtureGateTrip(t)
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{
		{Maker: "own", Center: datapack.Point{X: 1000}, MinLevel: 28, MaxLevel: 32, MaximumNPCs: 9},
		{Maker: "far", Center: datapack.Point{X: botclient.TravelFar}, MinLevel: 3, MaxLevel: 7, MaximumNPCs: 9},
	}, 1)
	s := newSpec(t, cfg)
	s.enter(me(0, 30, 0), botclient.CharInfo{ObjectID: abel, Name: "Abel", Pos: botclient.Point{X: 50}}, itemGained(0x30000009, 57, 5000))
	seen["carry/entered"] = s.d.Bot().Status()
	s.slot(botclient.CommandLead, "Abel")
	s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{{ObjectID: abel, Name: "Abel", HP: 100, MaxHP: 100, Level: 5}}})
	seen.take(s, "carry/trip")
}

// statusLead is a party leader farming a spot whose monsters drop and yield
// a spoil.
func statusLead(t *testing.T, seen statusSeen) {
	cfg := specConfig()
	cfg.Persona.Potions = []int32{botclient.LesserPotion}
	cfg.Travel, cfg.Nav = botclient.HuntTravel(), botclient.FixtureNav(t)
	spot := botclient.HuntSpots()[1]
	spot.Center = datapack.Point{} // the bot stands on it
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{spot}, 1)
	s := newSpec(t, cfg)
	self := me(0, 6, 0)
	botclient.SquireSelf(&self)
	s.enter(self, leader)
	seen["lead/entered"] = s.d.Bot().Status()
	s.slot(botclient.CommandLead, leaderName)
	s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{leaderRow}})
	s.framesFor(2 * time.Minute) // the earnings are read once a demandGap
	seen.take(s, "lead/farming")
}

// statusBuffer is a cleric that learns its heal and buffs, joins a party
// and sees two buffs go from its leader (TestSpecOrderBuffLapseBeforeApply).
func statusBuffer(t *testing.T, seen statusSeen) {
	const cleric = 15
	s := newSpec(t, specConfig())
	s.enter(me(cleric, 40, 0), leader)
	seen["buffer/entered"] = s.d.Bot().Status()
	s.feed(knows(botclient.SkillHeal, botclient.SkillMight, botclient.SkillShield))
	seen.take(s, "buffer/learned")
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.framesFor(3 * time.Second)
	s.feed(joinedBy)
	seen.take(s, "buffer/party")
	had := []botclient.Effect{{SkillID: botclient.SkillMight, Left: time.Hour}, {SkillID: botclient.SkillShield, Left: time.Hour}}
	s.feed(botclient.PartySpelled{ObjectID: leaderID, Effects: had})
	s.feed(botclient.PartySpelled{ObjectID: leaderID})
	seen.take(s, "buffer/lapsed")
	s.d.End(s.now)
	botclient.PublishOffline(s.d.Bot(), botclient.StateReconnecting, nil)
	seen["buffer/offline"] = s.d.Bot().Status()
}

// statusWorkshop is a Dwarven Fighter that learns its Spoil, without and
// with a workshop's town spells, and then turns into a healer's class.
func statusWorkshop(t *testing.T, seen statusSeen) {
	enter := func(cfg botclient.BrainConfig) *spec {
		cfg.Travel = botclient.HuntTravel()
		s := newSpec(t, cfg)
		s.enter(me(botclient.DwarvenFighterID, 10, 0))
		return s
	}
	learn := []botclient.Event{
		knows(botclient.SkillSpoil, botclient.SkillSweeper, botclient.CreateItemSkill),
		botclient.RecipeBookItemList{Dwarven: true},
		botclient.RecipeBookItemList{},
	}
	s := enter(specConfig())
	s.feed(learn...)
	seen.take(s, "workshop/noSpells")

	cfg := specConfig()
	cfg.Persona.Workshop = botclient.WorkshopPersona().Workshop
	s = enter(cfg)
	seen["workshop/entered"] = s.d.Bot().Status()
	s.feed(learn...)
	s.framesFor(5 * time.Minute) // the hunt targets are read again in minutes
	seen.take(s, "workshop/town")
	const cleric = 15
	s.feed(me(cleric, 40, 0))
	seen.take(s, "workshop/healer")
}

// statusSigns is a Seven Signs member whose priest takes its sign-up.
func statusSigns(t *testing.T, seen statusSeen) {
	const priest int32 = 0x20000040
	cfg := specConfig()
	cfg.Persona.Newbie.MaxLevel = 0
	cfg.Persona.SevenSigns = botclient.SevenSignsPolicy{Members: []string{"bot1"}, MaxMembers: 1}
	cfg.Travel, cfg.Nav = botclient.FixtureTravelMap(), botclient.FixtureNav(t)
	botclient.SetSignsPriest(cfg.Travel)
	s := newSpec(t, cfg)
	s.enter(me(1, 40, 0), botclient.NPCInfo{ObjectID: priest, NPCID: botclient.SignsPriestNPC, Pos: botclient.Point{X: 100}})
	seen["signs/entered"] = s.d.Bot().Status()
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.MyTargetSelected{ObjectID: priest})
	s.until(time.Minute, botwire.ClientAction{})
	s.feed(botclient.NpcHtmlMessage{ObjectID: priest, HTML: botclient.SignsAcceptedPage})
	s.framesFor(5 * time.Second)
	seen.take(s, "signs/member")
}

// statusDemand is a bot with a sale route and a buyer's demand on the
// board, before and after the registry's ledger is built.
func statusDemand(t *testing.T, seen statusSeen) {
	cfg := specConfig()
	cfg.Persona.Potions = []int32{botclient.LesserPotion}
	cfg.Travel, cfg.Nav = botclient.HuntTravel(), botclient.FixtureNav(t)
	cfg.Spots = botclient.NewSpotRegistry(botclient.HuntSpots()[1:], 1)
	cfg.Market = botclient.NewStoreRegistry([]botclient.Point{{}}, cfg.Travel, 5, 150)
	play := func(moment string) *spec {
		s := newSpec(t, cfg)
		self := me(0, 6, 0)
		botclient.SquireSelf(&self)
		s.enter(self)
		seen.take(s, moment)
		return s
	}
	play("demand/noDemand")
	botclient.DemandUnits(cfg.Market, statusBuyer, statusHide, 5, 1000)
	s := play("demand/wanted")
	s.feed(itemGained(0x30000051, statusHide, 1))
	s.framesFor(time.Minute)
	seen.take(s, "demand/found")

	botclient.DemandUnits(cfg.Market, statusBuyer, botclient.HuntScroll, 5, 1_000_000)
	play("demand/noLedger")
	botclient.BuildLedger(cfg.Market, specStart)
	play("demand/ledger")
}

// statusCrafter is a bot whose persona runs the crafter's cycle, without
// and with a craft board.
func statusCrafter(t *testing.T, seen statusSeen) {
	cfg := specConfig()
	cfg.Persona.Crafter.CheckEvery = 5 * time.Minute
	cfg.Travel = botclient.HuntTravel()
	s := newSpec(t, cfg)
	s.enter(me(botclient.DwarvenFighterID, 20, 0))
	seen["crafter/noBoard"] = s.d.Bot().Status()

	cfg.CraftBoard = botclient.NewCraftBoard()
	s = newSpec(t, cfg)
	s.enter(me(botclient.DwarvenFighterID, 20, 0))
	seen.take(s, "crafter/idle")
	s.d.End(s.now)
	botclient.PublishOffline(s.d.Bot(), botclient.StateReconnecting, nil)
	seen["crafter/offline"] = s.d.Bot().Status()
}

// statusSolo is a bot whose persona leaves the party out.
func statusSolo(t *testing.T, seen statusSeen) {
	s := newSpec(t, without(specConfig(), botclient.FeatureParty))
	s.enter(me(0, 20, 0))
	seen.take(s, "solo/entered")
}

// statusKept is a bot with a restored recipe project that carries a
// valuable.
func statusKept(t *testing.T, seen statusSeen) {
	cfg := specConfig()
	cfg.Persona.Valuables = botclient.DefaultValuablePolicy()
	cfg.Travel = botclient.FixtureRound()
	s := newSpecBuilt(t, cfg, specPlain, func(c *botclient.BotConfig) { c.Project = &botclient.Project{Recipe: statusRecipe} })
	seen["kept/new"] = s.d.Bot().Status()
	s.enter(me(0, 20, 0), botclient.ItemList{Items: []botclient.Item{{
		ObjectID: statusSword, TemplateID: botclient.ValuableSword, Count: 1, BodySlot: botclient.RightHandSlot,
	}}})
	seen.take(s, "kept/held")
	s.d.End(s.now)
	botclient.PublishOffline(s.d.Bot(), botclient.StateStopped, nil)
	seen["kept/offline"] = s.d.Bot().Status()
}

// Features: status.
//
// Every Status field is either read outside the brain, and has its rows, or
// is listed as unread: a new or renamed field has to be put in one of the
// two.
func TestSpecStatusFields(t *testing.T) {
	var rows []string
	for _, r := range statusRows {
		rows = append(rows, r.field)
	}
	slices.Sort(rows)
	rows = slices.Compact(rows)
	all := slices.Concat(rows, statusUnread)
	slices.Sort(all)
	var fields []string
	for f := range reflect.TypeFor[botclient.Status]().Fields() {
		fields = append(fields, f.Name)
	}
	slices.Sort(fields)
	if !slices.Equal(all, fields) {
		t.Fatalf("Status fields with rows or listed unread:\n%v\nStatus has:\n%v", all, fields)
	}
}
