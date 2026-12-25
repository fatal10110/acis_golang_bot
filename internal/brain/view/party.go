package view

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Leading reports whether the bot leads a party. It replaces Brain.leading.
func Leading(w *botclient.World) bool {
	p := &w.Party
	return p.In() && p.LeaderID == w.Self.ObjectID
}

// PartyMate reports whether player id is the bot's party member. It replaces
// Brain.partyMate.
func PartyMate(w *botclient.World, id int32) bool {
	_, mate := w.Party.Members[id]
	return mate
}

// PartyMateNamed reports whether name is one of the bot's party members. It
// replaces Brain.partyMateNamed.
func PartyMateNamed(w *botclient.World, name string) bool {
	for _, m := range w.Party.Members {
		if m.Name == name {
			return true
		}
	}
	return false
}

// Vitals are member id's HP and maximum: the bot's own, or the party
// window's coarse row. It replaces Brain.vitals.
func Vitals(w *botclient.World, id int32) (hp, maxHP int32) {
	if id == w.Self.ObjectID {
		return w.Self.HP, w.Self.MaxHP
	}
	if m := w.Party.Members[id]; m != nil {
		return m.HP, m.MaxHP
	}
	return 0, 0
}

// ClassOf is the class of patient id: the bot's own or a party member's. It
// replaces Brain.classOf.
func ClassOf(w *botclient.World, id int32) int32 {
	if id == w.Self.ObjectID {
		return w.Self.ClassID
	}
	if m := w.Party.Members[id]; m != nil {
		return m.ClassID
	}
	return 0
}

// Slot is the bot's party slot, the lead or join its panel link holds: the
// zero Command for none, and for a brain with no link. Every function below
// that reads the slot takes it, and answers for the zero one as a brain with
// no link does.
func Slot(cfg *botclient.BrainConfig) botclient.Command {
	if l := cfg.Link(); l != nil {
		return l.Party()
	}
	return botclient.Command{}
}

// Slotted reports whether the bot holds a party slot, a lead or a join. It
// replaces Brain.slotted.
func Slotted(slot botclient.Command) bool { return slot.Kind != 0 }

// slotNames reports whether slot names name: a join's leader or listed
// member, or a lead's listed member, as botclient's slotNames.
func slotNames(slot botclient.Command, name string) bool {
	return slices.Contains(strings.Fields(slot.Arg), name)
}

// slotLeader is the leader a join names, its first name, as botclient's
// slotLeader.
func slotLeader(c botclient.Command) string {
	name, _, _ := strings.Cut(c.Arg, " ")
	return name
}

// inSlotParty reports whether the bot is in the bot party slot names: the
// party it leads under a lead, the named leader's under a join. Names match
// exactly, never by the bot marker. It is Brain.inSlotParty, which the
// kernel keeps no more than this reads.
func inSlotParty(w *botclient.World, slot botclient.Command) bool {
	p := &w.Party
	if !p.In() {
		return false
	}
	switch slot.Kind {
	case botclient.CommandLead:
		return p.LeaderID == w.Self.ObjectID
	case botclient.CommandJoin:
		m := p.Members[p.LeaderID]
		return m != nil && m.Name == slotLeader(slot)
	}
	return false
}

// InBotParty reports whether the bot is in its own bot party: the party its
// lead slot leads, or the named leader's under a join. A bot with no slot, or
// in a player's party, is not. It replaces Brain.inBotParty.
func InBotParty(w *botclient.World, slot botclient.Command) bool {
	return inSlotParty(w, slot)
}

// RestsAsMember reports whether the bot rests as a member of its bot party:
// the persona's party rest rules (RestWithParty, for a damage role that names
// no rest level of its own: Brain.restsByParty) while it is in the party its
// slot names and does not lead it. Unlike the rests by fight it is open to a
// persona that fights players (PvPPolicy): the party rules move no level, and
// a hunt, an arena or a siege still starts only above the row's stand levels
// (#1068, #1370). It replaces Brain.restsAsMember.
func RestsAsMember(w *botclient.World, p *botclient.Persona, slot botclient.Command) bool {
	return p.RestWithParty && p.Role == botclient.RoleDamage && p.SitMP == 0 && p.StandMP == 0 &&
		InBotParty(w, slot) && !Leading(w)
}

// LeaderStands reports whether the bot is a member sitting while its leader is
// seen standing. A leader out of sight has no known posture. It replaces
// Brain.leaderStands; slot is the bot's party slot (the zero Command for a
// brain with no link).
func LeaderStands(w *botclient.World, p *botclient.Persona, slot botclient.Command) bool {
	if !w.Self.Sitting || !RestsAsMember(w, p, slot) {
		return false
	}
	o := w.Objects[w.Party.LeaderID]
	return o != nil && !o.Dead && !o.Sitting
}

// SlotAnswer is the party slot's answer to an invitation from requester, ok
// false for one it leaves to the persona and the claim table: a join accepts
// its named leader's ahead of the persona, outside the claim table (D29), and
// any other leader a join of this run named is declined, slot set or not.
// Names match exactly: the bot marker plays no part. It replaces
// Brain.slotAnswer. leaders are the leaders a join of this run named
// (botLink.Leaders), nil for a brain with no link.
func SlotAnswer(slot botclient.Command, leaders map[string]bool, requester string) (accept, ok bool) {
	if slot.Kind == botclient.CommandJoin && slotLeader(slot) == requester {
		return true, true
	}
	if leaders[requester] {
		return false, true
	}
	return false, false
}

// LeadsBotParty reports whether the bot leads its bot party: its slot is a
// lead and the window names it leader. It replaces Brain.leadsBotParty.
func LeadsBotParty(w *botclient.World, slot botclient.Command) bool {
	return slot.Kind == botclient.CommandLead && Leading(w)
}

// SpotWeight is how many places of a spot the bot takes: its party window's
// size, players included, while it leads its bot party, else 1. A member's
// death, raise or trip leaves the window as it is, so only a window add or
// delete, the party's end or the slot's change weighs it anew (reweighSpot).
// It replaces Brain.spotWeight.
func SpotWeight(w *botclient.World, slot botclient.Command) int {
	if !LeadsBotParty(w, slot) {
		return 1
	}
	return 1 + len(w.Party.Members)
}

// BotLevels are the lowest and highest levels of the bot and the bot members
// of the party it leads, the names its lead slot lists; ok false while it
// leads no bot member. A player member counts for none. It replaces
// Brain.botLevels.
func BotLevels(w *botclient.World, slot botclient.Command) (lo, hi int, ok bool) {
	if !LeadsBotParty(w, slot) {
		return 0, 0, false
	}
	lo, hi = int(w.Self.Level), int(w.Self.Level)
	for _, m := range w.Party.Members {
		if slotNames(slot, m.Name) {
			lo, hi, ok = min(lo, int(m.Level)), max(hi, int(m.Level)), true
		}
	}
	return lo, hi, ok
}

// LeadsBotMembers reports whether the bot leads its bot party with a bot
// member in it: such a leader gathers them before its gatekeeper teleport and
// regroups them after it (docs/parties/spots.md, "Gatekeeper trip"). It
// replaces Brain.leadsBotMembers.
func LeadsBotMembers(w *botclient.World, slot botclient.Command) bool {
	_, _, ok := BotLevels(w, slot)
	return ok
}

// PartyHunt is the hunt of the demand party the bot leads with a bot member
// in it (Command.Hunt on its lead), nil for none. It replaces
// Brain.partyHunt.
func PartyHunt(w *botclient.World, slot botclient.Command) *botclient.PartyHunt {
	if slot.Kind != botclient.CommandLead || slot.Hunt == nil || !LeadsBotMembers(w, slot) {
		return nil
	}
	return slot.Hunt
}

// HuntReceiver is the object id of the receiver the hunt of the demand party
// the bot leads names (PartyHunt.Receiver): the bot itself or a mate of that
// name, 0 for none. It replaces Brain.huntReceiver.
func HuntReceiver(w *botclient.World, slot botclient.Command) int32 {
	h := PartyHunt(w, slot)
	if h == nil || h.Receiver == "" {
		return 0
	}
	if h.Receiver == w.Self.Name {
		return w.Self.ObjectID
	}
	for _, id := range slices.Sorted(maps.Keys(w.Party.Members)) {
		if m := w.Party.Members[id]; m.Name == h.Receiver {
			return id
		}
	}
	return 0
}

// Carrying reports whether the bot leads a party a member of which joined it
// stranded (PartyClaims.Carries, #946): such a member is broke, so the
// leader's gatekeeper trip waits for the bots of its party to hand it the
// fare (fareHold, #970), and a party none of whose bots can spare it takes the
// far walk instead (claimSpot, claimFar). It replaces Brain.carrying.
func Carrying(w *botclient.World, cfg *botclient.BrainConfig) bool {
	c, p := cfg.PartyClaims, &w.Party
	if c == nil || !p.In() || p.LeaderID != w.Self.ObjectID {
		return false
	}
	names := make([]string, 0, len(p.Members))
	for _, m := range p.Members {
		names = append(names, m.Name)
	}
	return c.Carries(names)
}

// CraftGiveFrom reports whether partner is a member handing the keeper its
// crafting items, or the receiver its order's items (DH6): the keeper accepts
// its trade request. It replaces Brain.craftGiveFrom.
func CraftGiveFrom(w *botclient.World, cfg *botclient.BrainConfig, partner int32, now time.Time) bool {
	return partner != 0 && cfg.Ground.Giving(partner, now) == w.Self.ObjectID
}

// DemandSettings are the demand hunt's settings in effect: the spot
// registry's, the defaults without one. It replaces Brain.demandSettings.
func DemandSettings(cfg *botclient.BrainConfig) botclient.DemandSettings {
	if r := cfg.Spots; r != nil {
		return r.Demand()
	}
	return botclient.DefaultDemand()
}

// DropRates are the server's drop rates in effect: the spot registry's, the
// stock 1s without one (#1549).
func DropRates(cfg *botclient.BrainConfig) botclient.DropRates {
	if r := cfg.Spots; r != nil {
		return r.DropRates()
	}
	return botclient.DefaultDropRates()
}

// Leaders are the leaders a join of this run named (botLink.Leaders): nil for
// a brain with no link. It is SlotAnswer's second input.
func Leaders(cfg *botclient.BrainConfig) map[string]bool {
	if l := cfg.Link(); l != nil {
		return l.Leaders()
	}
	return nil
}
