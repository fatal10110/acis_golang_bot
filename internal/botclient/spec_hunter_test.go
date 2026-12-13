package botclient_test

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
)

// The specs of the hunter's features (docs/composition.md, FM4 and NB10), one
// file a feature or a small group of them: spec_hunter_<feature>_test.go.
// Every one is built under the hunter's configuration from the first spec, so
// a brain that plays the hunter alone can run them. This file holds that
// configuration and what the sets share.

// hunterConfig is the hunter's configuration: the hunter's persona with the
// game data and the navigation a live hunter is given, and the choices it
// draws by chance turned off.
func hunterConfig(t *testing.T) botclient.BrainConfig {
	p := botclient.HunterPersona()
	p.IdleChance = 0
	p.Emotes = nil
	p.Chat.Replies = nil
	return botclient.BrainConfig{Persona: p, Travel: botclient.FixtureTravelMap(), Nav: botclient.FixtureNav(t)}
}

// The hunter of the specs: a level 20 human fighter.
const hunterLevel int32 = 20

// wolfNPC is the npc id of the wolves the hunter meets.
const wolfNPC int32 = 20001

// hunter is me as the hunter of the specs.
func hunter() botclient.UserInfo { return me(0, hunterLevel, 0) }

// newHunter is a hunter in the world under cfg, with sight beside it.
func newHunter(t *testing.T, cfg botclient.BrainConfig, sight ...botclient.Event) *spec {
	t.Helper()
	s := newSpec(t, cfg)
	s.enter(append([]botclient.Event{hunter()}, sight...)...)
	return s
}

// wolf is a wolf beside the hunter, slower than it.
func wolf(id, x int32) botclient.NPCInfo {
	n := monster(id, wolfNPC, botclient.Point{X: x})
	n.RunSpeed = 50
	return n
}

// attack is the frame that attacks or selects the object id from where the
// specs' bot stands.
func attack(id int32) botwire.ClientAction { return botwire.ClientAction{ObjectID: id} }

// countFrames is how many of frames are of type P.
func countFrames[P botwire.ClientPacket](frames []botwire.ClientPacket) int {
	n := 0
	for _, p := range frames {
		if _, ok := p.(P); ok {
			n++
		}
	}
	return n
}

// quiet fails the spec if the bot writes a frame within d.
func (s *spec) quiet(d time.Duration) {
	s.t.Helper()
	if sent := s.played(d); len(sent) != 0 {
		s.t.Fatalf("%d frames within %s, the first of rule %q: %x", len(sent), d, sent[0].Rule, sent[0].Frame)
	}
}
