package botclient_test

// The demand hunt's specs (docs/demand-hunts.md DH1): a workshop wants a
// recipe scroll on the market board at a price, and a bot that sells scrolls
// hunts where a monster spoils it. The hunt has no packet of its own: its
// frames are the spot rule's walk to the hunt's spot, which the want, the
// claims on it and the bot's own state decide.

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The demand specs' cast: the spots' places, the other hunters that claim a
// want and the object of the scroll the bot carries.
const (
	demandBandX     int32 = 1000
	demandTurekX    int32 = 3000
	demandOther1    int32 = 0x10000f11
	demandOther2    int32 = 0x10000f12
	demandScrollObj int32 = 900
)

// demandSelf is a level Scavenger fit for the hunt's spots.
func demandSelf(level int32) botclient.UserInfo {
	u := me(botclient.ClassScavenger, level, 0)
	u.PAtk, u.PDef, u.Evasion, u.Accuracy, u.PAtkSpd = 300, 400, 60, 60, 400
	u.HP, u.MaxHP = 2000, 2000
	return u
}

// demandConfig is a Scavenger's configuration over the demand hunt's spots,
// with the sale of D grade scrolls on, over board r.
func demandConfig(t *testing.T, band int, r *botclient.StoreRegistry, m *botclient.TravelMap) botclient.BrainConfig {
	t.Helper()
	cfg := specConfig()
	cfg.Persona.Potions = []int32{botclient.LesserHealingPotion}
	cfg.Persona.Project.SellScrolls, cfg.Persona.Project.SellGrade = true, 1
	cfg.Travel, cfg.Market = m, r
	cfg.Nav = flatNav(t, botclient.Point{}, botclient.Point{X: demandBandX}, botclient.Point{X: demandTurekX})
	cfg.Spots = botclient.NewSpotRegistry(botclient.DemandSpots(band), 1)
	return cfg
}

// demandBoard is a board whose workshop wants one scroll at the demand price.
func demandBoard(m *botclient.TravelMap) *botclient.StoreRegistry {
	r := botclient.DemandBoard(m)
	botclient.BoardWant(r, botclient.DemandWorkshop, botclient.DemandScroll, 1, botclient.DemandPrice, specStart)
	return r
}

// walksPast fails the spec unless the next frame is rule spot's walk, and the
// walk goes to the spot at x: one that ends near it, or the first leg of a
// longer one that passes the band spot (demandBandX) toward the Turek spot.
func (s *spec) walksPast(x int32) {
	s.t.Helper()
	rule, p := s.next(20 * time.Second)
	move, ok := p.(botwire.ClientMoveBackwardToLocation)
	near := move.To.X >= x-200 && move.To.X <= x+200
	if x == demandTurekX {
		near = move.To.X > demandBandX+200
	}
	if rule != "spot" || !ok || !near {
		s.t.Fatalf("next frame = rule %q %#v, want a walk of rule spot toward x %d", rule, p, x)
	}
}

// Features: market, spots.
//
// A Scavenger that sells recipe scrolls to a workshop hunts the scroll's want
// at its price: the Turek spot that spoils it ranks over the band spot that
// pays in adena, and the walk goes there. The want counts for nothing at
// weight 0, with its claims full (twice its units), found by another bot, the
// scroll carried, or no sale route: the walk is the band spot's.
func TestSpecMarketDemandWalks(t *testing.T) {
	for _, tt := range []struct {
		name  string
		edit  func(cfg *botclient.BrainConfig)
		carry bool
		want  int32
	}{
		{name: "the want", want: demandTurekX},
		{name: "weight 0", edit: func(cfg *botclient.BrainConfig) {
			cfg.Spots.SetDemand(botclient.DemandSettings{Hold: time.Hour})
		}, want: demandBandX},
		{name: "claims full", edit: func(cfg *botclient.BrainConfig) {
			botclient.BoardClaimWant(cfg.Market, demandOther1, botclient.DemandScroll, false, specStart)
			botclient.BoardClaimWant(cfg.Market, demandOther2, botclient.DemandScroll, false, specStart)
		}, want: demandBandX},
		{name: "one claim of two", edit: func(cfg *botclient.BrainConfig) {
			botclient.BoardClaimWant(cfg.Market, demandOther1, botclient.DemandScroll, false, specStart)
		}, want: demandTurekX},
		{name: "found by another", edit: func(cfg *botclient.BrainConfig) {
			botclient.BoardClaimWant(cfg.Market, demandOther1, botclient.DemandScroll, true, specStart)
		}, want: demandBandX},
		{name: "the scroll carried", carry: true, want: demandBandX},
		{name: "no sale route", edit: func(cfg *botclient.BrainConfig) { cfg.Persona.Project.SellScrolls = false }, want: demandBandX},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := botclient.DemandTravel()
			cfg := demandConfig(t, 25, demandBoard(m), m)
			if tt.edit != nil {
				tt.edit(&cfg)
			}
			s := newSpec(t, cfg)
			burst := []botclient.Event{demandSelf(27), knows(botclient.SkillSpoil, botclient.SkillSweeper)}
			if tt.carry {
				burst = append(burst, botclient.ItemList{Items: []botclient.Item{{ObjectID: demandScrollObj, TemplateID: botclient.DemandScroll, Count: 1}}})
			}
			s.enter(burst...)
			s.walksPast(tt.want)
		})
	}
}

// demandHeld is a level 34 Scavenger that took the Turek spot below its level
// window for the want, arrived there with a monster of the spot in sight (the
// idle breaker would end a spot with none), over board r.
func demandHeld(t *testing.T, r *botclient.StoreRegistry, m *botclient.TravelMap) *spec {
	t.Helper()
	s := newSpec(t, demandConfig(t, 32, r, m))
	s.enter(demandSelf(34), knows(botclient.SkillSpoil, botclient.SkillSweeper))
	s.walksPast(demandTurekX)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: demandTurekX}})
	s.feed(monster(demandMonster, botclient.DemandTurek, botclient.Point{X: demandTurekX + 10}))
	return s
}

// demandMonster is the Turek War Hound in sight of the bot at its spot.
const demandMonster int32 = 5000

// spotWalks are the walks of rule spot among frames, by where they end.
func spotWalks(frames []botclient.Sent) []int32 {
	var out []int32
	for _, f := range frames {
		if p, err := botwire.DecodeClientPacket(f.Frame); err == nil && f.Rule == "spot" {
			if mv, ok := p.(botwire.ClientMoveBackwardToLocation); ok {
				out = append(out, mv.To.X)
			}
		}
	}
	return out
}

// Features: market, spots.
//
// A Scavenger of level 34 takes the Turek spot, under its level window, for
// the want: it keeps it past the outlevelled re-pick for the hold the demand
// settings give (an hour), its claim on the board renewed; the hold over, the
// claim is given back and the spot rule walks it off to the band spot.
func TestSpecMarketDemandLowerHold(t *testing.T) {
	m := botclient.DemandTravel()
	r := demandBoard(m)
	s := demandHeld(t, r, m)
	self := []int32{selfID}
	if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); !slices.Equal(got, self) {
		t.Fatalf("claims %v on the want at its spot, want the bot's", got)
	}
	for _, at := range []time.Duration{20 * time.Minute, 59 * time.Minute} {
		if walks := spotWalks(s.played(at - s.now.Sub(specStart))); len(walks) != 0 {
			t.Fatalf("spot rule walked to %v within %s, want the hold kept", walks, at)
		}
		if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); !slices.Equal(got, self) {
			t.Fatalf("claims %v at %s, want the bot's, renewed", got, at)
		}
	}
	// The claim is read within the 3 minutes it takes to lapse unrenewed
	// (wantClaimTTL), the last renewal being at most a minute before the hold's end,
	// so that a claim not given back is seen.
	walks := spotWalks(s.played(90 * time.Second))
	if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); len(got) != 0 {
		t.Fatalf("claims %v 90 s after the hold, want them given back", got)
	}
	walks = append(walks, spotWalks(s.played(5*time.Minute))...)
	if len(walks) == 0 || walks[0] >= demandTurekX-200 {
		t.Fatalf("spot rule walks %v after the hold, want a walk off the Turek spot", walks)
	}
}

// Features: market, spots.
//
// The workshop takes its want off the board: the bot at the Turek spot below
// its level window, whose hold the want gave it, is walked off within a
// minute or two instead of an hour.
func TestSpecMarketDemandWantWithdrawn(t *testing.T) {
	m := botclient.DemandTravel()
	r := demandBoard(m)
	s := demandHeld(t, r, m)
	if walks := spotWalks(s.played(10 * time.Minute)); len(walks) != 0 {
		t.Fatalf("spot rule walked to %v with the want on the board", walks)
	}
	botclient.BoardNoWants(r, botclient.DemandWorkshop)
	// Read within the claim's 3 minutes (wantClaimTTL), so that one not given
	// back is seen.
	walks := spotWalks(s.played(90 * time.Second))
	if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); len(got) != 0 {
		t.Fatalf("claims %v 90 s after the want left, want none", got)
	}
	walks = append(walks, spotWalks(s.played(5*time.Minute))...)
	if len(walks) == 0 || walks[0] >= demandTurekX-200 {
		t.Fatalf("spot rule walks %v after the want left, want a walk off the Turek spot", walks)
	}
}

// Features: market, spots, status.
//
// The scroll comes into the bag at the Turek spot: the bot's claim turns
// found, which fills the want's unit, so no other bot takes a claim on it and
// the bot keeps its own for the sale. Its Status tells the organizer what it has
// a sale route for and what it found.
func TestSpecMarketDemandFind(t *testing.T) {
	m := botclient.DemandTravel()
	r := demandBoard(m)
	s := newSpec(t, demandConfig(t, 25, r, m))
	s.enter(demandSelf(27), knows(botclient.SkillSpoil, botclient.SkillSweeper))
	s.walksPast(demandTurekX)
	if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); !slices.Equal(got, []int32{selfID}) {
		t.Fatalf("claims %v at the Turek spot, want the bot's", got)
	}
	if got := s.d.Bot().Status().Sells; !slices.Equal(got, []int32{botclient.DemandScroll}) {
		t.Fatalf("status sells %v, want the wanted scroll", got)
	}
	s.feed(itemGained(demandScrollObj, botclient.DemandScroll, 1))
	s.played(30 * time.Second)
	if got := s.d.Bot().Status().Found; !slices.Equal(got, []int32{botclient.DemandScroll}) {
		t.Fatalf("status found %v, want the scroll", got)
	}
	if botclient.BoardClaimWant(r, demandOther1, botclient.DemandScroll, false, s.now) {
		t.Fatal("another bot claims the want its one unit found")
	}
	if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); !slices.Equal(got, []int32{selfID}) {
		t.Fatalf("claims %v after the find, want the finder's alone", got)
	}
}

// demandLead gives the bot the lead of the party of Abel with the command and
// the window of the party Abel joined.
func demandLead(s *spec, hunt *botclient.PartyHunt) {
	s.t.Helper()
	if _, err := s.d.Bot().Command(botclient.Command{Kind: botclient.CommandLead, Arg: "Abel", Hunt: hunt}); err != nil {
		s.t.Fatal(err)
	}
	if err := s.d.Mail(s.now); err != nil {
		s.t.Fatal(err)
	}
	m := member(abelID, "Abel")
	m.Level = 34
	s.feed(botclient.PartySmallWindowAll{LeaderID: selfID, Members: []botclient.PartyMember{m}})
}

// Features: market, party, spots.
//
// The leader of a demand party, handed the hunt on its lead, takes the hunt's
// spot, the Turek one below its members' band, in place of its band's, and
// claims the hunt's want on the board for itself and for the receiver of the
// sale, renewed while it holds the spot. With the hunt gone from its lead it gives the claim
// back and walks to the band's spot.
func TestSpecMarketDemandParty(t *testing.T) {
	m := botclient.DemandTravel()
	r := demandBoard(m)
	s := newSpec(t, demandConfig(t, 32, r, m))
	s.enter(demandSelf(34), knows(botclient.SkillSpoil, botclient.SkillSweeper), botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}})
	demandLead(s, &botclient.PartyHunt{NPC: botclient.DemandTurek, Level: 24, Spot: "turek", Items: []int32{botclient.DemandScroll}, Receiver: "Abel"})
	s.walksPast(demandTurekX)
	s.feed(botclient.StopMove{ObjectID: selfID, Pos: botclient.Point{X: demandTurekX}})
	s.feed(monster(demandMonster, botclient.DemandTurek, botclient.Point{X: demandTurekX + 10}))
	for _, at := range []time.Duration{3 * time.Minute, 30 * time.Minute} {
		if walks := spotWalks(s.played(at - s.now.Sub(specStart))); len(walks) != 0 {
			t.Fatalf("spot rule walked to %v within %s, want the hunt's spot kept", walks, at)
		}
		if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); !slices.Equal(got, []int32{selfID, abelID}) {
			t.Fatalf("claims %v at %s, want the leader's and the receiver's", got, at)
		}
	}
	demandLead(s, nil)
	// Read within the claim's 3 minutes (wantClaimTTL), the last renewal being
	// at most a minute old, so that a claim not given back is seen.
	walks := spotWalks(s.played(30 * time.Second))
	if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); len(got) != 0 {
		t.Fatalf("claims %v 30 s after the hunt is gone, want them given back", got)
	}
	walks = append(walks, spotWalks(s.played(5*time.Minute))...)
	if len(walks) == 0 || walks[0] >= demandTurekX-200 {
		t.Fatalf("spot rule walks %v with the hunt gone, want a walk off the Turek spot", walks)
	}
}

// Features: market, party, spots.
//
// The leader of a demand party handed a hunt for a maker the spot registry
// lacks does not take a spot for it: it says so in its log once, with the
// reason, not again at its re-picks a minute on, and walks to its band's spot
// with no claim on the hunt's want. (The other reasons for a refusal stay in
// TestHuntSpotRefused, which sets the leader up past what frames can.)
func TestSpecMarketDemandPartyRefused(t *testing.T) {
	var logged bytes.Buffer
	m := botclient.DemandTravel()
	r := demandBoard(m)
	s := newSpecOf(t, demandConfig(t, 32, r, m), botclient.LoggingBrain(slog.New(slog.NewTextHandler(&logged, nil))))
	s.enter(demandSelf(34), knows(botclient.SkillSpoil, botclient.SkillSweeper), botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}})
	demandLead(s, &botclient.PartyHunt{NPC: botclient.DemandTurek, Level: 24, Spot: "gone", Items: []int32{botclient.DemandScroll}, Receiver: "Abel"})
	s.walksPast(demandBandX)
	walks := spotWalks(s.played(5 * time.Minute))
	if len(walks) != 0 && walks[0] > demandBandX+200 {
		t.Fatalf("spot rule walks %v, want none past the band's spot", walks)
	}
	if got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now); len(got) != 0 {
		t.Fatalf("claims %v on the want of a hunt with no spot, want none", got)
	}
	if n := strings.Count(logged.String(), "hunt spot refused"); n != 1 {
		t.Fatalf("%d refusals logged over five minutes, want 1:\n%s", n, logged.String())
	}
	if !strings.Contains(logged.String(), "no spot of the maker") {
		t.Fatalf("the refusal does not say the maker has no spot:\n%s", logged.String())
	}
}

// demandWorkshop is the second driver of the demand specs: a dwarven workshop
// that knows no recipe, carrying adena, over board r, played for three
// minutes, long enough to publish the wants it has.
func demandWorkshop(t *testing.T, r *botclient.StoreRegistry, m *botclient.TravelMap, adena int32) {
	t.Helper()
	cfg := specConfig()
	cfg.Persona = botclient.WorkshopPersona()
	cfg.Persona.IdleChance = 0
	cfg.Travel, cfg.Market = m, r
	s := newSpec(t, cfg)
	self := me(botclient.DwarvenFighterID, 20, 0)
	self.ObjectID = botclient.DemandWorkshop
	s.enter(self, knows(botclient.CreateItemSkill),
		botclient.RecipeBookItemList{Dwarven: true, MaxMP: 100}, botclient.RecipeBookItemList{MaxMP: 100},
		itemGained(0x30000001, botclient.AdenaTemplate, adena))
	s.played(3 * time.Minute)
	botclient.BoardLedger(r, s.now)
}

// Features: market, spots, workshop.
//
// A workshop that does not know the D soulshot's recipe, with the adena to pay
// for its scroll, puts the want on the board itself; the Scavenger on the same
// board hunts it at the Turek spot. A workshop with no adena wants nothing: the
// Scavenger takes the band spot.
func TestSpecMarketDemandWorkshopWants(t *testing.T) {
	for _, tt := range []struct {
		name  string
		adena int32
		want  int32
	}{
		{name: "the workshop pays", adena: 5_000_000, want: demandTurekX},
		{name: "the workshop has no adena", want: demandBandX},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := botclient.DemandTravel()
			r := botclient.DemandBoard(m)
			demandWorkshop(t, r, m, tt.adena)
			s := newSpec(t, demandConfig(t, 25, r, m))
			s.enter(demandSelf(27), knows(botclient.SkillSpoil, botclient.SkillSweeper))
			s.walksPast(tt.want)
		})
	}
}
