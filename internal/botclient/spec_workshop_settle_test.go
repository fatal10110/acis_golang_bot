package botclient_test

// Right after its start a workshop with a full recipe book does not trust the roster's count of who
// knows a recipe (#1653), seen from outside, on the new brain: with the scroll in the bag and only
// the holders of its old recipe in, it keeps its book. The present brain deletes nothing ever.

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

func init() {
	registerSpecs(TestSpecWorkshopFullBookWaitsForRoster)
}

// Features: market, workshop, crafting.
//
// The book holds Mithril Boots and an old recipe, with room for two, and the bag the Crafted
// Leather's scroll, which monsters drop. Two workshops that know the old recipe are on the roster, none that knows the
// Crafted Leather's. Three minutes in, two that do either come or not; the old recipe goes only when
// they did not, and not within nine minutes of the start.
func TestSpecWorkshopFullBookWaitsForRoster(t *testing.T) {
	if !onNewBrain(t) {
		t.Skip("the full book's rules are the new brain's")
	}
	for _, tt := range []struct {
		name string
		late []int32
		want bool
	}{
		{name: "the others' books bring the recipe", late: []int32{0x10000f23, 0x10000f24}},
		{name: "nobody brings it", want: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			scroll := stack(120, botclient.ArmorLeatherScroll, 1)
			s, reg := intermediatesWorkshopOver(t, botclient.ArmorForgetDroppedTravel(), []int32{botclient.ArmorRecipe, botclient.ArmorOldRecipe}, append(armorParts()[2:], scroll)...)
			// Before the page is full to the bot, so that it uses no scroll yet.
			rosterKnows(reg, botclient.ArmorOldRecipe, 0x10000f21, 0x10000f22)
			s.feed(botclient.ExStorageMaxCount{DwarfRecipe: 2, CommonRecipe: 50})

			destroyed := func(d time.Duration) (frames []botwire.ClientRequestRecipeBookDestroy) {
				for _, f := range s.played(d) {
					if p, err := botwire.DecodeClientPacket(f.Frame); err == nil {
						if p, ok := p.(botwire.ClientRequestRecipeBookDestroy); ok {
							frames = append(frames, p)
						}
					}
				}
				return frames
			}
			if got := destroyed(3 * time.Minute); len(got) != 0 {
				t.Fatalf("deletes %v right after the start", got)
			}
			rosterKnows(reg, botclient.ArmorLeatherRecipe, tt.late...)
			if got := destroyed(5 * time.Minute); len(got) != 0 {
				t.Fatalf("deletes %v within eight minutes of the start", got)
			}
			if !tt.want {
				if got := destroyed(10 * time.Minute); len(got) != 0 {
					t.Fatalf("deletes %v for a recipe two others know", got)
				}
				return
			}
			got := s.until(5*time.Minute, botwire.ClientRequestRecipeBookDestroy{})
			if want := (botwire.ClientRequestRecipeBookDestroy{RecipeID: botclient.ArmorOldRecipe}); got != want {
				t.Fatalf("frame %#v, want %#v", got, want)
			}
		})
	}
}
