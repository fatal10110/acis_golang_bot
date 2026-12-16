package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// Features: buffs, party slot, bot party.
//
// Does a join member of a bot party drink its buff potion? It holds no spot
// to drink at, so it drinks beside its leader (within the party's buff reach),
// town or not, and not with its leader farther off. A free bot at its spot
// drinks it (the deed of the state tables). Owner question 6 on #1092,
// answered 2026-12-15.
func TestSpecBuffPotionMember(t *testing.T) {
	for _, tc := range []struct {
		name   string
		leader int32 // where the leader stands on the X axis
		drinks bool
	}{
		{"leader beside it", 300, true},
		{"leader at the edge of the buff reach", 1000, true},
		{"leader beyond the buff reach", 1500, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := stateConfig(t)
			hasting(&cfg)
			s := newSpec(t, cfg)
			s.enter(me(botclient.ClassHumanMystic, 15, 200), leader)
			s.slot(botclient.CommandJoin, leaderName)
			s.joins(botclient.Point{X: tc.leader})
			s.feed(itemGained(hasteObj, hastePotion, 4))
			if got := s.says(5*time.Second, botwire.ClientUseItem{ObjectID: hasteObj}); got != tc.drinks {
				t.Errorf("drank its buff potion = %v, want %v", got, tc.drinks)
			}
		})
	}
}
