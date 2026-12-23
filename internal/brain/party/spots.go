package party

import (
	"log/slog"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/kit"
	"github.com/fatal10110/acis_golang_bot/internal/brain/partybuffer"
)

// The spot side of the party (party-spots, #1162, #1225): what a leader's party
// tells the spots about the crew, the hunt and the die time of its members and
// the line it logs when it carries a stranded member with no carry trip (crew.go);
// the gather its leader holds for members behind (gather.go); the stranding of a
// member led far from home, the carry and the way back once its party ended
// (strand.go); and the gatekeeper trips of a party's members and the regroup of
// its leader (travel.go). docs/new-brain/party-spots.md has the notes.

// SpotsDeps are the dependencies of the spot side (embedded in Deps): none of its own.
// It reads the follow side's (FollowDeps): the walker, the logger, the build fact, the
// party buffer, the supply trip and the trainer, one wire call for both sides.
type SpotsDeps struct{}

// SpotsHooks are what the spot side reads from features above (embedded in
// Hooks): none. What it reads of the features it sits above is a Deps value, and
// what the spots read of it are the methods of this side (Crew, ClaimHunt,
// PartyExpRates, MemberDie, LogNoCarryTrip, Left), which the entry sets as theirs.
type SpotsHooks struct{}

// spotSide is the spot side's state, owned by the brain's goroutine.
type spotSide struct {
	p *Party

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
}

// newSpotSide is the spot side of p.
func newSpotSide(p *Party, _ SpotsDeps) spotSide {
	return spotSide{p: p, strand: strand{left: kit.Holds[string]{}}}
}

// logger is the bot's logger, discarding without one.
func (s *spotSide) logger() *slog.Logger {
	if s.p.follow.d.Log == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.p.follow.d.Log
}

// build is the bot's build fact.
func (s *spotSide) build() facts.Build {
	if s.p.follow.d.Build == nil {
		return facts.Build{}
	}
	return s.p.follow.d.Build()
}
