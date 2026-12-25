package botclient_test

import (
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

func init() {
	registerSpecs(TestSpecRecipeDriveKills)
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
		want  bool
	}{
		{name: "no board"},
		{name: "a board watching another monster", board: &botclient.DriveBoard{Watch: []int32{999999}}},
		{name: "a board watching the toad", board: &botclient.DriveBoard{Watch: []int32{botclient.HuntToadNPC}}, want: true},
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
