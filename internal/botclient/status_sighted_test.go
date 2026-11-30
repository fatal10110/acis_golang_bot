package botclient

import (
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botnames"
)

// TestStatusSighted checks Status.Sighted (#868): the named players in
// sight sorted by name then object id, no NPC and no nameless record; nil
// once nothing is in sight.
func TestStatusSighted(t *testing.T) {
	b, _ := newTestBrain(t, Persona{})
	linkBrain(b, standing{})
	b.world.Objects = map[int32]*Object{
		300: {Kind: KindPlayer, Name: "Zed"},
		200: {Kind: KindPlayer, Name: "Ann"},
		100: {Kind: KindPlayer, Name: "Ann"},
		400: {Kind: KindNPC, NPCID: 20001},
		500: {Kind: KindPlayer},
	}
	b.publishStatus(t0, true)
	want := []SightedPlayer{{100, "Ann"}, {200, "Ann"}, {300, "Zed"}}
	got := b.Status().Sighted
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Sighted %+v, want %+v", got, want)
	}
	clear(b.world.Objects)
	b.publishStatus(t0, true)
	if got := b.Status().Sighted; got != nil {
		t.Fatalf("Sighted %+v with nothing in sight, want nil", got)
	}
}

// TestStatusSightedOffline checks an offline publish drops what the last
// session had in sight: an offline bot sees nothing.
func TestStatusSightedOffline(t *testing.T) {
	ch, err := NewCharacter(botnames.DefaultMarker, "bot1", rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatal(err)
	}
	bot, err := NewBot(SessionConfig{Clock: newFakeClock(t0)}, "bot1", "not-a-secret", BotConfig{Character: ch}, rand.New(rand.NewPCG(1, 2)))
	if err != nil {
		t.Fatal(err)
	}
	bot.link.board.store(Status{State: StateOnline, Sighted: []SightedPlayer{{100, "Ann"}}})
	bot.publish(StateReconnecting, nil)
	if st := bot.Status(); st.Sighted != nil {
		t.Fatalf("offline Sighted %+v, want nil", st.Sighted)
	}
}
