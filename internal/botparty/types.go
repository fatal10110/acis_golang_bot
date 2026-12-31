// Package botparty is the bot party organizer's planner (docs/parties/organizer.md,
// docs/parties/composition.md): given its state and every candidate bot, Plan returns the next
// state and the lead, join and unparty orders that move bots into parties. It is pure: no
// goroutine, no clock of its own, no wire dependency; the panel's supervisor owns its State and
// carries its orders out (P5b).
package botparty

import (
	"fmt"
	"strings"
	"time"
)

// The presets bot parties were made of (D26): a farmer is Damage, a support Support or a healer. A
// pvp bot is Damage. What a preset does in a party is told by the Candidate's traits; its weight
// (Weights, #1008) says how much it takes part.
const (
	PresetFarmer  = "farmer"
	PresetSupport = "support"
	PresetPvP     = "pvp"
)

// ModeOff is the registry party mode that keeps a bot out of auto parties and pins.
const ModeOff = "off"

// Why a bot cleared its own slot (botclient.Status.PartyLeft).
const (
	LeftLeft    = "left"
	LeftTimeout = "timeout"
)

// MaxSize is the most bots a party holds (D26).
const MaxSize = 4

// Point is a world position (botclient.Point).
type Point struct{ X, Y, Z int32 }

// dist2 is the squared straight-line distance between a and b.
func dist2(a, b Point) int64 {
	dx, dy, dz := int64(a.X)-int64(b.X), int64(a.Y)-int64(b.Y), int64(a.Z)-int64(b.Z)
	return dx*dx + dy*dy + dz*dz
}

// OrderKind is the kind of an organizer order.
type OrderKind uint8

// The organizer's orders (botclient.CommandLead, CommandJoin, CommandUnparty).
const (
	OrderLead OrderKind = iota + 1
	OrderJoin
	OrderUnparty
)

func (k OrderKind) String() string {
	switch k {
	case OrderLead:
		return "lead"
	case OrderJoin:
		return "join"
	case OrderUnparty:
		return "unparty"
	}
	return ""
}

// Order is one order to one bot: lead Names, join Names (the leader first, then the party's other
// bot members) or unparty (no Names). Names are character names.
type Order struct {
	Account string
	Kind    OrderKind
	Names   []string
	// Keepers is set on the lead of a Party.Keepers party: its invitations carry loot rule 0,
	// finders keepers, instead of by turn (D27, #1008). The slot does not read it.
	Keepers bool
	// NonHitter, on a lead or a join, puts the bot under restraint in its party: it casts nothing
	// offensive at a monster whose level + 5 is below its own (D59). The slot does not read it.
	NonHitter bool
	// Hunt, on the lead of a demand party only, is the hunt it is formed for (Party.Hunt, DH5): its
	// leader claims the hunt's spot. The slot does not read it.
	Hunt *Hunt
}

// Slot is the order as the bot's party slot reads it (botclient.Status.Party): "lead A B",
// "join L A", "unparty".
func (o Order) Slot() string {
	if len(o.Names) == 0 {
		return o.Kind.String()
	}
	return o.Kind.String() + " " + strings.Join(o.Names, " ")
}

// Answer is what became of the last order handed to a run (organizer.md, "Which orders arrived").
type Answer uint8

// The answers. The zero Answer is no order handed, or ErrBusy at Bot.Command.
const (
	AnswerNone Answer = iota
	// AnswerPending: in the mailbox or queued for the next session.
	AnswerPending
	// AnswerBadCommand: Command.valid refused it (ErrBadCommand, a bug).
	AnswerBadCommand
	// AnswerError: answered with an error (ErrStopped, ErrWhispered), not carried out.
	AnswerError
	// AnswerOK: answered nil, the brain set or cleared the slot.
	AnswerOK
)

// Sent is the last order handed to the current run and its answer.
type Sent struct {
	Order  Order
	Answer Answer
}

// Candidate is one registry bot with a live run, as the supervisor reads it this pass. Every
// timer lives in State.
type Candidate struct {
	Account   string
	Character string
	// Preset is the persona preset (D21), the key of the bot's weight (Weights.Preset).
	Preset  string
	ClassID int32
	Level   int32
	// The traits are what the bot does in a party, filled from its preset where the candidate is
	// built (composition.md, "TR1"): botparty reads them and never the preset's name. PlaysParty:
	// it takes part in bot parties at all, and one without it is not picked. SeatsHealer: it is its
	// party's healer when its class, level and skill list let it (healer). PlaysSupport: else its
	// role is Support, not Damage. KeepersOnly: it joins only a party that keeps its loot
	// (Party.Keepers). ReceivesByTargets: it receives a hunt's items by its hunt targets
	// (HuntTargets), not by what it sells.
	PlaysParty        bool
	SeatsHealer       bool
	PlaysSupport      bool
	KeepersOnly       bool
	ReceivesByTargets bool
	// Heals is botclient.Status.Heals: the run's skill list holds its row's heal.
	Heals bool
	// Town is the town of the travel map nearest to Position, nil without one.
	Town     *Point
	Position Point
	// PaidTowns is botclient.Status.PaidTowns: the towns other than Town the bot's adena pays a
	// gatekeeper trip to and its way back from (#995). A healer no party of its town takes is
	// seated in a new party of one of them (crossTown).
	PaidTowns []Point
	HP        int32
	// Online is true while the run is online in the world; a reconnecting run's snapshot is
	// stale.
	Online bool
	// Leader and Members are the live party: the leader's name and the other members' names.
	Leader  string
	Members []string
	// Spot is the spot held or farmed beside, "" for none.
	Spot string
	// Stranded is botclient.Status.Stranded: in no party, the bot has no spot of its level in
	// walking reach and no trip its adena pays (#946). Grouping carries it first.
	Stranded bool
	// Carried is botclient.Status.Carried: in a party it joined stranded (#946), which carries
	// it until the party ends. It keeps a carried pvp bot in its party (#957), and a carried bot of
	// weight 0 (a `town` bot, #1045).
	Carried bool
	// Rule is botclient.Status.Rule, the rule of the bot's latest decision while online: only
	// what a lost member was doing is told by it (Absent).
	Rule string
	// Errand is botclient.Status.Errand: the town errand that holds the bot off a spot ("train",
	// "shop", "preparing" and the like), "" for none (#1045). No group whose leader is on one takes
	// a stranded candidate (joins): the carry would wait in town on the errand, and the party break
	// on no spot.
	Errand string
	// NoWayOut is botclient.Status.NoWayOut: the bot holds no spot and cannot leave where it
	// stands for one (none of its level in walking reach and no trip its adena pays, none that
	// fits it, off the navigation, in water). No group it leads takes a stranded candidate
	// (joins, #1045).
	NoWayOut bool
	// CarryTrip is botclient.Status.CarryTrip: the bot leads a party that carries a stranded
	// member and its gatekeeper trip to a spot of the party's band is planned or under way
	// (#1045). Its party's NoSpotFor holds while the trip stands (holdNoSpot).
	CarryTrip bool
	// PartyCall is botclient.Status.PartyCall: why the bot's preset holds it out of its farming
	// phase ("town spell", "store", "arena", "duel", "hunt"), "" while it farms (#1008). Such a
	// bot is not free, and an auto party drops it.
	PartyCall string
	// HuntTargets is botclient.Status.HuntTargets: a workshop's hunt targets, the templates it
	// hunts for its crafts, sorted; HuntSpoils is botclient.Status.HuntSpoils: it spoils the
	// monsters it fights. SpotDrops and SpotSpoils are botclient.Status.SpotDrops and SpotSpoils:
	// the templates a party leader's spot drops and yields to a spoil, sorted. A short party whose
	// leader's spot drops a workshop's target (or spoils one, for a workshop that spoils) takes it
	// first (spotDrops, #1019).
	HuntTargets           []int32
	HuntSpoils            bool
	SpotDrops, SpotSpoils []int32
	// Spoils, Attacks, SignsEvents, EarnHour, OrderKills, Sells and Found are the
	// botclient.Status fields a demand party is planned by (DH5, demand.go): the bot spoils the
	// monsters it fights; it hits them (false for a healer or buffer restraint covers); the Seven
	// Signs events (datapack.SevenSignsEvent) whose spots it farms now; the adena an hour plus the
	// hunt items' worth an hour of the spot it farms (exp not converted); its solo kill time against
	// the templates of its top hunt orders; the wanted items it holds a sale route for; and the
	// wanted items its want claims found.
	Spoils, Attacks bool
	SignsEvents     []string
	EarnHour        float64
	OrderKills      []OrderKill
	Sells, Found    []int32
	// Slot is the party slot (botclient.Status.Party), PartyLeft why the bot cleared it itself.
	Slot      string
	PartyLeft string
	// NewRun is a run the supervisor started since the last pass: its Sent is dropped.
	NewRun bool
	Sent   Sent
	// Order is the panel's standing order ("stay", "go Wolves"), "" for none; Whispered is true
	// while a GM's whispered order holds the session.
	Order     string
	Whispered bool
	// Mode is the registry party mode: "" auto, ModeOff. Group and Lead are the registry pin:
	// the pin's name ("" for none) and whether the bot leads it.
	Mode  string
	Group string
	Lead  bool
	// NewBrain is the half of a split run the bot plays: true on the new brain, false on the
	// preset's own. The caller sets it only when the run is split (a share of the bots strictly
	// between 0 and 1 on the new brain), and false everywhere else, so that a run that is not
	// split plans as it did before. Grouping takes no two bots of different halves into one
	// party (joins).
	NewBrain bool
	// DriveBrain is set by the organizer for a bot that plays the new brain, the only one the recipe
	// drive draws (Drive, #1552): the present brain neither reads the drive's board nor reports the
	// kill times it plans by. False everywhere else, so a run with no drive plans as before.
	DriveBrain bool
}

// PartyState is where a party stands.
type PartyState uint8

// The party states.
const (
	// Forming: ordered, the leader's snapshot lists no bot member yet.
	Forming PartyState = iota
	// Active: an online leader snapshot listed a bot member.
	Active
	// Broken: unparty went out to every member this pass; the next pass forgets the party.
	Broken
)

func (s PartyState) String() string {
	switch s {
	case Forming:
		return "forming"
	case Active:
		return "active"
	case Broken:
		return "broken"
	}
	return ""
}

// Member is a bot of a party.
type Member struct {
	Account   string
	Character string
}

// Why a party lacks a member (Absent.Cause). A member that cleared its own slot gives its
// PartyLeft (LeftLeft, LeftTimeout), AbsentCleared when it gave none.
const (
	AbsentCleared    = "cleared its slot"
	AbsentIneligible = "ineligible"
	AbsentGone       = "gone"
	AbsentBehind     = "behind"
	AbsentStrayed    = "in a player's party"
	AbsentLeftPin    = "left the pin"
	// AbsentDead and AbsentOffline are a healer still a member at a no healer break, offline one
	// with no live run too.
	AbsentDead    = "dead"
	AbsentOffline = "offline"
)

// Absent is a member a party lacks (#1718): who, why, and what it was doing when the party
// dropped it, or at the break for one still a member.
type Absent struct {
	Account string
	Cause   string
	Dead    bool
	// Rule and Errand are Candidate.Rule and Candidate.Errand then.
	Rule, Errand string
	// Distance is how far it stood from its leader in world units, -1 unknown.
	Distance int64
	At       time.Time
}

// Party is the record of one bot party. A timer is the zero time while its condition fails, and
// the first pass it held while it holds.
type Party struct {
	ID       int
	Leader   Member
	Members  []Member
	FormedAt time.Time
	State    PartyState
	// Since is when the party entered its State.
	Since time.Time
	// Why is the break's cause, "" for none.
	Why string
	// Dissolve is the cause of a break the panel asked for (Dissolve, Form), "" for none: the next
	// pass breaks the party with it.
	Dissolve string
	// Await are the accounts of a party the panel formed that are ordered only once they hold no
	// slot, have no order pending and are online in no party: unparty first when they hold a
	// slot, so the player-led-party rule never clears the new one (docs/parties/panel.md).
	Await map[string]bool
	// Pinned is a pin of the panel; Group its name.
	Pinned bool
	Group  string
	// Keepers is a party formed with loot rule 0, finders keepers (#1008): it seats a workshop,
	// which joins no other party. The server keeps the rule of the invitation that formed a party,
	// so it is set before its lead is first ordered and kept.
	Keepers bool
	// Hunt is the hunt a demand party is formed for (DH5), nil for another party; Earn its members'
	// EarnHour sum at forming, the earnings its worth must beat by Demand.Margin; Units and Worth
	// the order's units outstanding and the party's worth an hour of it at the latest pass.
	Hunt *Hunt
	// Drive marks a hunt formed by the recipe drive (drive.go): it is tended by tendDrive and holds
	// no demand party's place.
	Drive bool
	Earn  float64
	Units int64
	Worth float64
	// Kills are the members' last reported kill times against the hunt's monster, in seconds, by
	// account (rated); Detail what the party's worth was computed from when it broke on the margin.
	Kills  map[string]float64
	Detail string
	// Missing is the member a party broken on no healer or on no bot member lacks, the zero
	// value on another break. lost and lostHealer are the latest member and healer dropped,
	// and healerSeen the latest member seen to be a healer: a member with no live run at its
	// drop tells none itself.
	Missing          Absent
	lost, lostHealer Absent
	healerSeen       string
	// NoHealerSince: no living healer member online.
	NoHealerSince time.Time
	// NoSpotSince: the leader online in the world with no spot, or a demand party's leader off its
	// hunt's spot.
	NoSpotSince time.Time
	// CarryTripSince: the leader with no spot on its carry trip (Candidate.CarryTrip, #1045), zero
	// while not. NoSpotSince holds while it stands: the time the trip stood does not count toward
	// NoSpotFor (holdNoSpot).
	CarryTripSince time.Time
	// LeaderGoneSince: the leader not online in the world, or online with its lead delivered,
	// a bot member online and leading no party or another.
	LeaderGoneSince time.Time
	// GoneSince: a member not online in the world; BehindSince: a member online beyond the
	// party range of its online leader.
	GoneSince   map[string]time.Time
	BehindSince map[string]time.Time
	// Ordered are the accounts this party ordered a lead or a join: only their answers say the
	// bot holds this party's slot.
	Ordered map[string]bool
}

// accounts are the party's accounts, the leader first.
func (pt *Party) accounts() []string {
	out := make([]string, 0, 1+len(pt.Members))
	out = append(out, pt.Leader.Account)
	for _, m := range pt.Members {
		out = append(out, m.Account)
	}
	return out
}

// clone is a deep copy of pt.
func (pt Party) clone() Party {
	pt.Members = append([]Member(nil), pt.Members...)
	pt.GoneSince = cloneMap(pt.GoneSince)
	pt.BehindSince = cloneMap(pt.BehindSince)
	pt.Ordered = cloneMap(pt.Ordered)
	if pt.Await != nil {
		pt.Await = cloneMap(pt.Await)
	}
	if pt.Kills != nil {
		pt.Kills = cloneMap(pt.Kills)
	}
	return pt
}

func cloneMap[K comparable, V any](m map[K]V) map[K]V {
	out := make(map[K]V, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// State is the organizer's state: returned by one pass, handed to the next.
type State struct {
	Parties []Party
	// Freed is when a bot left a party; it is grouped again Cooldown after.
	Freed map[string]time.Time
	// PairBans is until when two bots (pairKey) may not share a party.
	PairBans map[[2]string]time.Time
	// Unpin are the accounts whose registry pin (PartyGroup, PartyLead) the supervisor clears
	// after this pass: a bot that left its pin, every bot of a dissolved pin.
	Unpin []string
	// NextID is the id of the next party formed.
	NextID int
	// AutoOff is the panel's switch of auto parties off: a pass forms and fills none and breaks
	// every auto party; pins are kept.
	AutoOff bool
	// Unseated is why each free healer the pass grouped into no party stays out (WhySeat*, #977),
	// by account; nil for none. Each pass sets its own.
	Unseated map[string]string
	// DemandCool and OrderCool are until when a bot and an order's template join no demand party:
	// one ended on Demand.Hold, and the order's also one broken on no spot or on the margin (DH5).
	DemandCool map[string]time.Time
	OrderCool  map[int32]time.Time
	// DriveCool is until when a recipe drive source (a scroll and a monster) is not hunted again:
	// one a drive party ended on Demand.Hold or on no spot.
	DriveCool map[DriveKey]time.Time
}

func (s State) clone() State {
	out := State{
		Parties:    make([]Party, 0, len(s.Parties)),
		Freed:      cloneMap(s.Freed),
		PairBans:   cloneMap(s.PairBans),
		NextID:     s.NextID,
		AutoOff:    s.AutoOff,
		DemandCool: cloneMap(s.DemandCool),
		OrderCool:  cloneMap(s.OrderCool),
		DriveCool:  cloneMap(s.DriveCool),
	}
	for _, pt := range s.Parties {
		out.Parties = append(out.Parties, pt.clone())
	}
	return out
}

// pairKey is the PairBans key of two accounts, in order.
func pairKey(a, b string) [2]string {
	if b < a {
		a, b = b, a
	}
	return [2]string{a, b}
}

// Policy is the organizer's tuning (docs/parties/organizer.md, composition.md).
type Policy struct {
	// Size is the party size grouping fills to, 2 to MaxSize.
	Size int
	// Band is the most levels bot members of a forming party lie apart; MaxSpread the most
	// before a party breaks.
	Band, MaxSpread int32
	// MaxTravel is the straight-line reach of a member from its leader at forming.
	MaxTravel int32
	// Range is the party range a member keeps to its leader.
	Range int32
	// FormPerPass is the most new parties a pass.
	FormPerPass int
	// Cooldown is how long a freed bot waits; RePairAfter how long a pair stays apart after a
	// fall-behind or a no-spot break.
	Cooldown, RePairAfter time.Duration
	// LeaderGone, BehindFor, NoSpotFor and NoHealerFor are the timers' limits.
	LeaderGone, BehindFor, NoSpotFor, NoHealerFor time.Duration
	// XPCutoff is the server's party exp cutoff (#1007): no auto party is formed or kept with a
	// bot member it leaves out of a kill's share, on top of Band and MaxSpread.
	XPCutoff XPCutoff
	// Weights rank the free candidates (#1008): who is grouped, who leads and who is taken first.
	Weights Weights
	// Demand is the demand parties' policy (DH5).
	Demand Demand
	// Drive is the recipe drive's policy (#1552): off (no bots) by default.
	Drive Drive
}

// SpreadLimit is the most a Policy's MaxSpread, and so its Band, may be: 80 levels, past any
// level gap between two characters of the game.
const SpreadLimit = 80

// CheckSpread refuses a Band and MaxSpread out of 0 <= band <= maxSpread <= SpreadLimit, with
// the reason (#1006).
func CheckSpread(band, maxSpread int64) error {
	switch {
	case band < 0:
		return fmt.Errorf("party band %d: want 0 or more", band)
	case maxSpread > SpreadLimit:
		return fmt.Errorf("party max spread %d: want at most %d", maxSpread, SpreadLimit)
	case band > maxSpread:
		return fmt.Errorf("party band %d over the max spread %d: want the band at most the spread", band, maxSpread)
	}
	return nil
}

// DefaultPolicy is the design's tuning.
func DefaultPolicy() Policy {
	return Policy{
		Size:        3,
		Band:        3,
		MaxSpread:   5,
		MaxTravel:   20000,
		Range:       1500,
		FormPerPass: 2,
		Cooldown:    5 * time.Minute,
		RePairAfter: 30 * time.Minute,
		LeaderGone:  5 * time.Minute,
		BehindFor:   10 * time.Minute,
		NoSpotFor:   15 * time.Minute,
		NoHealerFor: 10 * time.Minute,
		XPCutoff:    DefaultXPCutoff,
		Weights:     DefaultWeights(),
		Demand:      DefaultDemand(),
	}
}
