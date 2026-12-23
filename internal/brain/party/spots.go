package party

import (
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
	"github.com/fatal10110/acis_golang_bot/internal/brain/supplytrip"
	"github.com/fatal10110/acis_golang_bot/internal/brain/training"
	"github.com/fatal10110/acis_golang_bot/internal/brain/walk"
)

// The spot side of the party (party-spots, #1162, #1225): what a leader's party
// tells the spots about the crew, the hunt and the die time of its members and
// the line it logs when it carries a stranded member with no carry trip (crew.go);
// the gather its leader holds for members behind (gather.go); the stranding of a
// member led far from home, the carry and the way back once its party ended
// (strand.go); and the gatekeeper trips of a party's members and the regroup of
// its leader (travel.go). docs/new-brain/party-spots.md has the notes.

// SpotsDeps are the dependencies of the spot side (embedded in Deps). A nil one is
// that feature off, and its comment gives the answer then. The names are the
// follow side's (FollowDeps): one wire call sets both.
type SpotsDeps struct {
	// Walker is where the bot stands, on the navigation, for the way back: nil is no
	// navigation, and the head back plans nothing.
	Walker *walk.Walker
	// Log is the bot's logger; nil logs nothing.
	Log *slog.Logger
	// Build is the kernel's build fact (the crew's kill time judges the party by the
	// bot's own build); nil is the zero Build.
	Build func() facts.Build
	// PartyBuffer says which buffs of the buffers of the party are due, and holds
	// the party's fresh pulls for them; nil: none is due.
	PartyBuffer *partybuffer.PartyBuffer
	// Training says whether the trainer errand's hop trip runs, which a member's own
	// gatekeeper trip leaves to the hop; nil: it does not.
	Training *training.Training
	// SupplyTrip says whether the supply trip is under way, which a member's own
	// gatekeeper trip to its leader's town leaves it; nil: it is not.
	SupplyTrip *supplytrip.SupplyTrip
}

// SpotsHooks are what the spot side reads from features above (embedded in
// Hooks): none. What it reads of the features it sits above is a Deps value, and
// what the spots read of it are the methods of this side (Crew, ClaimHunt,
// PartyExpRates, MemberDie, LogNoCarryTrip, Left), which the entry sets as theirs.
type SpotsHooks struct{}

// spotSide is the spot side's state, owned by the brain's goroutine.
type spotSide struct {
	p *Party
	d SpotsDeps

	// members keeps the model of a bot member of a class and level for the brain's
	// life (the travel map is fixed): memberModel.
	members map[memberKey]memberModel

	// gatherSince is when a bot member of the party the bot leads fell behind it at
	// its spot, buffSince when each buff of a buffer member fell due on a member:
	// the gather's clocks, cleared when the spot is given up (Left).
	gatherSince time.Time
	buffSince   map[partybuffer.Key]time.Time

	// strand is the bot's stranding state as a party member (strand.go).
	strand strand

	// noTrip is why the leader last logged carrying a stranded member with no carry
	// trip, at noTripAt (LogNoCarryTrip).
	noTrip   string
	noTripAt time.Time

	// wake is the alarm of the settle after a party ended (StrandDue).
	wake kit.Alarm

	// towns are the travel map's towns, read once.
	towns []Point
}

// newSpotSide is the spot side of p.
func newSpotSide(p *Party, d SpotsDeps) spotSide {
	return spotSide{p: p, d: d, strand: strand{left: kit.Holds[string]{}}}
}

// logger is the bot's logger, discarding without one.
func (s *spotSide) logger() *slog.Logger {
	if s.d.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.d.Log
}

// build is the bot's build fact.
func (s *spotSide) build() facts.Build {
	if s.d.Build == nil {
		return facts.Build{}
	}
	return s.d.Build()
}

