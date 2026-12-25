package botclient_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

func init() {
	registerSpecs(TestSpecRecipeDriveKills, TestSpecRecipeDriveCrowd)
}

// Features: status, demand.
//
// The recipe drive's organizer publishes the monsters of its sources on the market board
// (DriveBoard.Watch), and the bots that play the new brain list their kill times against them in
// Status.OrderKills, beside their top hunt orders, for the spots they may farm: that is how a drive
// party is planned for a monster no bot has among its top orders. With no board published, or one
// that watches no monster the bot knows, nothing changes; the present brain reads no board and
// reports none either way.
func TestSpecRecipeDriveKills(t *testing.T) {
	rows := []struct {
		name  string
		board *botclient.DriveBoard
		level int32
		want  bool
	}{
		{name: "no board"},
		{name: "a board watching another monster", board: &botclient.DriveBoard{Watch: []int32{999999}}},
		{name: "a board watching the toad", board: &botclient.DriveBoard{Watch: []int32{botclient.HuntToadNPC}}, want: true},
		// The toad is level 5: the level rule cuts a level 40 bot's drops to a tenth, which the planner
		// prices (botparty.DropShare); the bot still reports its kill time.
		{name: "a bot 35 levels over the toad", board: &botclient.DriveBoard{Watch: []int32{botclient.HuntToadNPC}}, level: 40, want: true},
	}
	for _, tt := range rows {
		t.Run(tt.name, func(t *testing.T) {
			cfg := specConfig()
			cfg.Persona.Potions = []int32{botclient.LesserPotion}
			cfg.Travel, cfg.Nav = botclient.HuntTravel(), botclient.FixtureNav(t)
			cfg.Spots = botclient.NewSpotRegistry(botclient.HuntSpots()[1:], 1)
			cfg.Market = botclient.NewStoreRegistry([]botclient.Point{{}}, cfg.Travel, 5, 150)
			botclient.BuildLedger(cfg.Market, specStart)
			if tt.board != nil {
				cfg.Market.SetDrive(tt.board)
			}
			s := newSpec(t, cfg)
			self := me(0, 6, 0)
			botclient.SquireSelf(&self)
			if tt.level > 0 {
				self.Level = tt.level
			}
			s.enter(self)
			s.framesFor(10 * time.Second)
			var npcs []int32
			for _, k := range s.d.Bot().Status().OrderKills {
				if k.Seconds <= 0 {
					t.Fatalf("kill time %+v, want one above 0", k)
				}
				npcs = append(npcs, k.NPC)
			}
			if got := slices.Contains(npcs, botclient.HuntToadNPC); got != (tt.want && onNewBrain(t)) {
				t.Fatalf("kill times against %v, toad reported %v, want %v", npcs, got, tt.want && onNewBrain(t))
			}
		})
	}
}

// crowdSpots are the demand fixture's spots with the Turek spot, the drive's source, ringed by a crowd
// of neighbors of other makers that the mean of its own monsters leaves out and the reading that adds
// them as attackers (charmodel.ReadAdded) takes in full.
func crowdSpots(crowd bool) []datapack.Spot {
	spots := botclient.DemandSpots(32)
	if !crowd {
		return spots
	}
	ogre := datapack.Combat{HP: 4000, PAtk: 400, PDef: 300, AtkSpd: 400, Crit: 4, STR: 60, CON: 60, DEX: 30}
	for i := range spots {
		if spots[i].Maker == "turek" {
			spots[i].Neighbors = []datapack.Neighbor{{NPCID: 99, Level: 40, Combat: &ogre, Count: 30}}
		}
	}
	return spots
}

// crowdSpec is a level 34 Scavenger over crowdSpots with the sale of D grade scrolls on, over a board
// with a workshop wanting the scroll (wanted: the Turek monster is then a top hunt order of the ledger
// besides a monster of the drive) or none, with the drive's board b published.
func crowdSpec(t *testing.T, crowd, wanted bool, b *botclient.DriveBoard) (*spec, *botclient.StoreRegistry) {
	t.Helper()
	m := botclient.DemandTravel()
	r := botclient.DemandBoard(m)
	if wanted {
		r = demandBoard(m)
	}
	r.SetDrive(b)
	cfg := demandConfig(t, 32, r, m)
	cfg.Spots = botclient.NewSpotRegistry(crowdSpots(crowd), 1)
	return newSpec(t, cfg), r
}

// Features: market, party, spots, status.
//
// The Turek spot holds the monster of a recipe of the drive. With a crowd of strong neighbors about
// it, the bot passes the spot by the mean of its own monsters but not by the reading the drive judges
// it by (the neighbors added as attackers, the hard gate of the epic #1548): it lists no kill time for
// that spot (OrderKills[].Spots) while it lists it with no crowd, and the leader of a drive party,
// handed the hunt, refuses it (the pack is too much for the party) and claims no want, while with no crowd it
// takes the spot. The hunt's monster is not on the board's watch list: the gate does not read it, and
// a drive party of a monster the watch list moved off is judged all the same. The present brain reads
// no board.
func TestSpecRecipeDriveCrowd(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the drive is read by the new brain only")
	}
	board := func(watch ...int32) *botclient.DriveBoard {
		return &botclient.DriveBoard{Asks: []botclient.DriveAsk{{Scroll: botclient.DemandScroll, Workshops: 1}}, Watch: watch}
	}
	for _, crowd := range []bool{false, true} {
		name := "no crowd"
		if crowd {
			name = "a crowd"
		}
		for _, wanted := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, kill times, a top order %v", name, wanted), func(t *testing.T) {
				s, _ := crowdSpec(t, crowd, wanted, board(botclient.DemandTurek))
				s.enter(demandSelf(34), knows(botclient.SkillSpoil, botclient.SkillSweeper))
				s.framesFor(3 * time.Minute)
				var spots []string
				for _, k := range s.d.Bot().Status().OrderKills {
					if k.NPC == botclient.DemandTurek {
						if k.Seconds <= 0 {
							t.Fatalf("kill time %+v, want one above 0", k)
						}
						spots = k.Spots
					}
				}
				if got := slices.Contains(spots, "turek"); got == crowd {
					t.Fatalf("kill time spots %v with crowd %v: the Turek spot listed %v, want %v", spots, crowd, got, !crowd)
				}
			})
		}
		t.Run(name+", claim", func(t *testing.T) {
			s, r := crowdSpec(t, crowd, true, board())
			s.enter(demandSelf(34), knows(botclient.SkillSpoil, botclient.SkillSweeper), botclient.CharInfo{ObjectID: abelID, Name: "Abel", Pos: botclient.Point{X: 50}})
			demandLead(s, &botclient.PartyHunt{NPC: botclient.DemandTurek, Level: 24, Spot: "turek", Items: []int32{botclient.DemandScroll}, Receiver: "Abel"})
			s.framesFor(2 * time.Second)
			got := botclient.BoardWantClaims(r, botclient.DemandScroll, s.now)
			if (len(got) == 0) != crowd {
				t.Fatalf("crowd %v: claims %v on the hunt's want, want none only with the crowd", crowd, got)
			}
		})
	}
}
