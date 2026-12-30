package botclient_test

// The specs of the night's two bows (#1687): the bot wears one of its two
// grade D bows and stays with it, whatever its buffs do to its stats and while
// its arrows run down and are refilled.

import (
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() { registerSpecs(TestSpecGearBowsStayWithTheStats) }

// The reports of the two bows' spec: the defence and maximum MP UserInfo
// carries, which buffs move. With a low defence the kill is limited by the HP
// it costs, with a high one by the MP, unless the maximum MP is raised too.
var gearBowsReports = []struct{ pDef, maxMP int32 }{
	{800, 1000}, {1600, 1000}, {1600, 5000}, {800, 1000}, {3000, 700}, {0, 1000},
}

// Features: gear.
//
// TestSpecGearBowsStayWithTheStats has a Silver Ranger carry the two grade D
// bows of the night log and start with either. Its stats change with its buffs
// while its arrows run down and are refilled: it uses at most one bow in all of
// it, ends with the same one from either start, and the gear rule never holds a
// put-back. The new brain's: the present brain values a weapon by the stats as
// they stand.
func TestSpecGearBowsStayWithTheStats(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("weapons valued without the buffs are the new brain's")
	}
	var ends []int32
	for _, start := range []int32{botclient.GearBowsFast, botclient.GearBowsHeavy} {
		cfg := specConfig()
		cfg.Persona.Gear.Classes = nil
		cfg.Persona.Role = botclient.RoleDamage
		cfg.Travel = botclient.GearBowsTravel()
		var logs gearLogged
		s := newSpecLogged(t, cfg, slog.New(&logs))

		worn := gearItem(1, start, gearBothHands, true)
		spare := gearItem(2, botclient.GearBowsFast+botclient.GearBowsHeavy-start, gearBothHands, false)
		arrows := botclient.Item{ObjectID: 3, TemplateID: botclient.GearBowsArrow, Count: 500, BodySlot: gearLHand}
		self := me(24, 40, 0)
		self.HP, self.MaxHP, self.MP, self.MaxMP = 2000, 2000, 1000, 1000
		s.enter(self, botclient.ItemList{Items: []botclient.Item{worn, spare, arrows}},
			botclient.SkillList{Skills: []botclient.KnownSkill{{ID: gearExpertise, Level: 1, Passive: true}, {ID: botclient.GearBowsStunShot, Level: 1}}})

		var used []int32
		play := func() {
			for _, f := range s.played(5 * time.Second) {
				if f.Rule != gearRule {
					continue
				}
				p, err := botwire.DecodeClientPacket(f.Frame)
				if err != nil {
					t.Fatalf("frame of %q: %v", gearRule, err)
				}
				obj := p.(botwire.ClientUseItem).ObjectID
				used = append(used, obj)
				// The server's answer: the other bow goes on.
				if obj == spare.ObjectID {
					worn.Equipped, spare.Equipped = false, true
					worn, spare = spare, worn
					s.feed(gearWorn([]botclient.Item{worn}, []botclient.Item{spare}))
				}
			}
		}
		play()
		for i, r := range gearBowsReports {
			self.PDef, self.MaxMP = r.pDef, r.maxMP
			s.feed(self)
			play()
			arrows.Count = []int32{400, 120, 1, 2000, 1500, 90}[i]
			s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{{State: botclient.ItemModified, Item: arrows}}})
			play()
		}

		if len(used) > 1 {
			t.Errorf("from bow %d worn: used %v, want at most one bow", start, used)
		}
		if logs.warned() {
			t.Errorf("from bow %d worn: the gear rule held a put-back, want one bow preferred", start)
		}
		ends = append(ends, worn.TemplateID)
	}
	if !slices.Equal(ends, []int32{ends[0], ends[0]}) {
		t.Errorf("ends with bows %v, want one bow from either start", ends)
	}
}
