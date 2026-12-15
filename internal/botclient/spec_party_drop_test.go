package botclient_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of a party mate's drop (#1275): what a player drops next to the
// bot in its party, the bot takes whatever its ground policy, its Junk
// excepted; what a bot sheds is not traded back and forth; and the bot says
// why it leaves such an item.

// The items of a party mate's drop: a recipe scroll, a material and a piece
// of gear, none of which the bot keeps (the strangers' drops below prove it).
const (
	recipeTpl int32 = 1806
	gearTpl   int32 = 2
)

// partyDropObj is the item the mate drops.
const partyDropObj int32 = 0x30000040

// dropStrangerID is a player in sight who is no member of the party.
const dropStrangerID int32 = 0x10000009

// partyOf is a bot under cfg in a loot-0 (finders keepers) party of the
// leader and mates, built by build, with sight beside it.
func partyOf(t *testing.T, cfg botclient.BrainConfig, build botclient.BrainFunc, mates ...botclient.PartyMember) *spec {
	t.Helper()
	cfg.Nav = botclient.FixtureNav(t)
	s := newSpecOf(t, cfg, build)
	s.enter(me(0, 20, 0), leader, botclient.CharInfo{ObjectID: dropStrangerID, Name: "Stranger", Pos: botclient.Point{X: 60}})
	s.feed(botclient.AskJoinParty{Requester: leaderName})
	s.want(10*time.Second, "prompt", botwire.ClientRequestAnswerJoinParty{Accept: true})
	s.feed(botclient.PartySmallWindowAll{LeaderID: leaderID, Members: append([]botclient.PartyMember{leaderRow}, mates...)})
	return s
}

// partyConfig is the default persona's configuration, one that joins a party,
// with the travel map's item weights, under ground policy ground and the Junk
// list junk.
func partyConfig(t *testing.T, ground botclient.GroundLoot, junk ...int32) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Travel = botclient.FixtureTravelMap()
	cfg.Persona.Loot.Ground, cfg.Persona.Loot.Junk = ground, junk
	return cfg
}

// Features: loot, party.
//
// The leader of a party, a player, drops an item next to the bot: the bot
// takes it 15 s after, whatever its ground policy, but the bot's Junk. A
// player outside the party who drops the same item is left alone by the
// policies that leave the ground alone, so the item is one they would not
// take.
func TestSpecPartyDropTakenWhateverPolicy(t *testing.T) {
	for _, ground := range []struct {
		name  string
		value botclient.GroundLoot
		any   bool
	}{
		{"none", botclient.GroundNone, false},
		{"fit", botclient.GroundFit, false},
		{"any", botclient.GroundAny, true},
	} {
		for _, item := range []struct {
			name string
			tpl  int32
		}{
			{"recipe", recipeTpl},
			{"material", stemTemplate},
			{"gear", gearTpl},
		} {
			t.Run(ground.name+"/"+item.name, func(t *testing.T) {
				for _, tt := range []struct {
					name    string
					dropper int32
					junk    []int32
					want    bool
				}{
					{name: "a party mate", dropper: leaderID, want: true},
					{name: "a party mate, the bot's junk", dropper: leaderID, junk: []int32{item.tpl}},
					{name: "a stranger", dropper: dropStrangerID, want: ground.any},
				} {
					t.Run(tt.name, func(t *testing.T) {
						s := partyOf(t, partyConfig(t, ground.value, tt.junk...), botclient.NewBrain)
						s.feed(dropped(tt.dropper, lies(partyDropObj, item.tpl, 20)))
						if got := s.pickups(10 * time.Second); len(got) != 0 {
							t.Fatalf("clicked %v inside the grace", got)
						}
						got := s.pickups(20 * time.Second)
						if tt.want && (len(got) != 1 || got[0] != partyDropObj) {
							t.Fatalf("clicked %v after the grace, want the dropped item", got)
						}
						if !tt.want && len(got) != 0 {
							t.Fatalf("clicked %v, want nothing", got)
						}
					})
				}
			})
		}
	}
}

// Features: loot, party.
//
// A mate's drop that left the ground is no mark on the item that comes into
// sight under its object id: only the deliberate drop is taken.
func TestSpecPartyDropOnlyTheDeliberateOne(t *testing.T) {
	s := partyOf(t, partyConfig(t, botclient.GroundFit), botclient.NewBrain)
	s.feed(dropped(leaderID, lies(partyDropObj, recipeTpl, 20)))
	s.feed(botclient.GetItem{ObjectID: partyDropObj, PickerID: leaderID}, botclient.DeleteObject{ObjectID: partyDropObj})
	s.feed(seen(lies(partyDropObj, recipeTpl, 20)))
	if got := s.pickups(40 * time.Second); len(got) != 0 {
		t.Fatalf("clicked %v, want the item that came into sight left", got)
	}
}

// The stacks the shedding bot of the loop specs carries: light enough for a
// mate to take, and so heavy that none would.
const (
	shedLightObj int32 = 0x30000050
	shedHeavyObj int32 = 0x30000051
)

// Features: loot, party.
//
// A bot sheds a stack it carries and sees its own drop on the ground: it
// never takes it back, so what bots drop does not come back to the one that
// dropped it.
func TestSpecPartyDropOwnShedStaysDropped(t *testing.T) {
	cfg := hunterConfig(t)
	cfg.Persona.Loot.Ground = botclient.GroundAny
	botclient.SetWeights(cfg.Travel, map[int32]int32{lightTpl: 1, heavyTpl: 100})
	ui := hunter()
	ui.Load, ui.MaxLoad = hunterMaxLoad, hunterMaxLoad
	s := newSpec(t, cfg)
	s.enter(ui)
	s.feed(itemGained(lightObj, lightTpl, 3), itemGained(heavyObj, heavyTpl, 5))
	s.want(5*time.Second, "overweight", botwire.ClientRequestDropItem{ObjectID: heavyObj, Count: 5})
	s.feed(dropped(selfID, lies(shedHeavyObj, heavyTpl, 0)))
	if got := s.pickups(time.Minute); len(got) != 0 {
		t.Fatalf("clicked its own drop %v", got)
	}
}

// Features: loot, party.
//
// A bot's mate sheds a stack, which the mate's bot party reads as any mate's
// drop: it takes the light one it has room for and keeps it, dropping
// nothing, and leaves the heavy one, which would take it past the weight cap;
// so a shed passes from bot to bot at most once, and never back.
func TestSpecPartyDropShedIsNotTradedBack(t *testing.T) {
	const shedder int32 = 0x10000004
	for _, tt := range []struct {
		name    string
		obj     int32
		tpl     int32
		count   int32
		pickups int
	}{
		{"a light stack is taken", shedLightObj, lightTpl, 3, 1},
		{"a heavy stack is left", shedHeavyObj, heavyTpl, 6, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := partyConfig(t, botclient.GroundFit)
			botclient.SetWeights(cfg.Travel, map[int32]int32{lightTpl: 1, heavyTpl: 100})
			s := partyOf(t, cfg, botclient.NewBrain, member(shedder, "bot2"))
			ui := me(0, 20, 0)
			ui.Load, ui.MaxLoad = 100, hunterMaxLoad
			s.feed(ui)
			it := lies(tt.obj, tt.tpl, 20)
			it.Count = tt.count
			s.feed(dropped(shedder, it))
			var drops int
			got := s.pickups(time.Minute)
			if len(got) != tt.pickups {
				t.Fatalf("clicked %v, want %d pickups", got, tt.pickups)
			}
			if tt.pickups == 1 {
				s.feed(botclient.GetItem{ObjectID: tt.obj, PickerID: selfID}, itemGained(tt.obj, tt.tpl, tt.count))
			}
			drops = countFrames[botwire.ClientRequestDropItem](s.framesFor(5 * time.Minute))
			if drops != 0 {
				t.Fatalf("dropped %d stacks, want none", drops)
			}
		})
	}
}

// Features: loot, party.
//
// A bot drops the junk of its list at DropAbove, and a mate with the same
// list leaves it: the bot's Junk is the one thing it takes from a party
// mate's drop, so two bots of one build never trade it.
func TestSpecPartyDropJunkIsNotTraded(t *testing.T) {
	cfg := partyConfig(t, botclient.GroundAny, lightTpl)
	botclient.SetWeights(cfg.Travel, map[int32]int32{lightTpl: 1})
	s := partyOf(t, cfg, botclient.NewBrain, member(0x10000004, "bot2"))
	s.feed(dropped(0x10000004, lies(shedLightObj, lightTpl, 20)))
	if got := s.pickups(time.Minute); len(got) != 0 {
		t.Fatalf("clicked %v, want its junk left", got)
	}
}

// Features: loot, party.
//
// A bot left with its mate's drop says why, once: the weight cap, and an
// order to stay.
func TestSpecPartyDropLeftSaysWhy(t *testing.T) {
	for _, tt := range []struct {
		name string
		stay bool
		load int32
		want string
	}{
		{name: "over the weight cap", load: 700, want: "weight"},
		{name: "ordered to stay", stay: true, load: 100, want: "ordered to stay"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			cfg := partyConfig(t, botclient.GroundFit)
			botclient.SetWeights(cfg.Travel, map[int32]int32{lightTpl: 1, heavyTpl: 100})
			s := partyOf(t, cfg, botclient.LoggingBrain(slog.New(slog.NewTextHandler(&buf, nil))))
			ui := me(0, 20, 0)
			ui.Load, ui.MaxLoad = tt.load, hunterMaxLoad
			s.feed(ui)
			if tt.stay {
				if err := s.order(botclient.Command{Kind: botclient.CommandStay}); err != nil {
					t.Fatal(err)
				}
			}
			s.feed(dropped(leaderID, lies(partyDropObj, heavyTpl, 20)))
			if got := s.pickups(time.Minute); len(got) != 0 {
				t.Fatalf("clicked %v, want the item left", got)
			}
			s.framesFor(time.Minute)
			if n := strings.Count(buf.String(), "a party mate's drop left on the ground"); n != 1 {
				t.Fatalf("%d log lines, want 1: %s", n, buf.String())
			}
			if !strings.Contains(buf.String(), tt.want) {
				t.Fatalf("log does not say %q: %s", tt.want, buf.String())
			}
		})
	}
}

// Features: loot, party.
//
// A mate's drop the bot already queued and clicked when the order to stay
// comes is left too, and the bot says so, once.
func TestSpecPartyDropQueuedThenStay(t *testing.T) {
	var buf bytes.Buffer
	cfg := partyConfig(t, botclient.GroundFit)
	botclient.SetWeights(cfg.Travel, map[int32]int32{lightTpl: 1})
	s := partyOf(t, cfg, botclient.LoggingBrain(slog.New(slog.NewTextHandler(&buf, nil))))
	ui := me(0, 20, 0)
	ui.Load, ui.MaxLoad = 100, hunterMaxLoad
	s.feed(ui)
	s.feed(dropped(leaderID, lies(partyDropObj, lightTpl, 20)))
	if got := s.pickups(16 * time.Second); len(got) != 1 {
		t.Fatalf("clicked %v, want the drop clicked once the grace is over", got)
	}
	if err := s.order(botclient.Command{Kind: botclient.CommandStay}); err != nil {
		t.Fatal(err)
	}
	s.framesFor(time.Minute)
	if n := strings.Count(buf.String(), "ordered to stay"); n != 1 {
		t.Fatalf("%d \"ordered to stay\" lines, want 1: %s", n, buf.String())
	}
}
