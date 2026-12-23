package facts

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// The derived events are emitted by one feature for others to handle. A
// derived event takes no template: it runs only its own list, at the point it
// is emitted (docs/new-brain.md section 4).

// CastRefused is a SystemMessage that refuses the cast in flight, emitted in
// the SystemMessage list at the place castRefused runs today.
type CastRefused struct {
	// ID is the SystemMessage id.
	ID int32
}

// OwnCastAnswered is the server's answer to the bot's own cast: its
// MagicSkillUse. Combat emits it.
type OwnCastAnswered struct {
	Use botclient.MagicSkillUse
}

// OwnWarp is the bot's own teleport. Walk emits it.
type OwnWarp struct {
	// Pos is where the server put the bot.
	Pos botclient.Point
	// Fast is a correction in place: no loading screen, no Appearing.
	Fast bool
	// Whether the teleport ends a gatekeeper trip is Record.Gatekeeper, which
	// the trip's handler gatekeeperFlag sets before the handlers that read it.
}

// LogoutOrdered is a logout the session or a GM command asked for. Orders
// emits it.
type LogoutOrdered struct {
	// Commanded is whether a GM command asked.
	Commanded bool
}

// SpotClaimed is a spot claimed (or farmed beside, or walked to far) after a
// landing: the path a gatekeeper trip was on ends. Spots emit it, the trip
// handles it (travelTrip.onward, which five files outside travel.go wrote).
type SpotClaimed struct{}

// BookBought is a spellbook the trainer asked for arrived in the bag: the
// trainer's visit is due again for it, and one under way ends due again. The shop
// emits it, training handles it (the present booksArrived's writes of the
// trainer's doneLevel and again).
type BookBought struct{}

// TownArrived is a supply trip's arrival in town (a Scroll of Escape's landing, the
// gatekeeper trip's last teleport, or the walk's end), once per arrival; a restart
// arms the town preparation only. Supplytrip emits it; the features that start
// their town work handle it: the warehouse's half-speed stash, the recipe project's
// visit, the customer chain's withdrawal, the second armor set's fetch and the
// hand-over's post (the present townArrival's writes).
type TownArrived struct{}

// ClassChanged is the bot's class changed at a class master: the visit saw the
// new class in UserInfo. Classchange emits it from its rule, and the trainer
// takes it as its handler trainClassChanged (a trainer visit is due at once:
// the new class learns its own skills there, even at the level the last visit
// was at), which the present brain does by writing the trainer's fields.
type ClassChanged struct{}

// The warehouse emits one of these when a private request ended because the keeper it
// went to has no private warehouse link, and the keeper is marked: the source whose
// request it was (the recipe project's, the customer chain's, the second armor set's)
// asks again at once, so its request runs at the next keeper. Each source handles its
// own: the present ruleWarehouse's re-arm of proj.due, chain.due and gear.fetchDue.
type (
	// ProjectUnlinked is the recipe project's request ended so.
	ProjectUnlinked struct{}
	// ChainUnlinked is the customer chain's.
	ChainUnlinked struct{}
	// SetFetchUnlinked is the second armor set's fetch.
	SetFetchUnlinked struct{}
)
