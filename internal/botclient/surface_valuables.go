package botclient

import "time"

// What the new brain's valuables package takes from kept code that stays unexported here
// (docs/new-brain/valuables.md, #1164). The bot's valuables value (the ledger entries, the
// round, the responder's talk, the keeper marks) is the Bot's: it outlives a session and
// Bot.publish reads its ledger between sessions, so the package works on this carrier through
// the names below. Names, wrappers and accessors for the fields the package writes, no logic of
// their own.

// AnchorArrive is how near the round's anchor every walk back of the valuables rule ends.
const AnchorArrive = anchorArrive

// ValuableKey names a ledger entry: a template at an enchant level (valuableKey).
type ValuableKey = valuableKey

// NewValuableKey is the key of template at enchant.
func NewValuableKey(template int32, enchant uint16) ValuableKey {
	return valuableKey{template: template, enchant: enchant}
}

// Template returns the template of a key, and Enchant its enchant level.
func (k valuableKey) Template() int32 { return k.template }

// Enchant returns the enchant level of a key.
func (k valuableKey) Enchant() uint16 { return k.enchant }

// CarriedUnits are the units of one entry the bot carries (carriedUnits).
type CarriedUnits = carriedUnits

// NewCarriedUnits are count units held in objects.
func NewCarriedUnits(count int64, objects []int32) CarriedUnits {
	return carriedUnits{count: count, objects: objects}
}

// ValuableEntry is one entry of the ledger (valuableEntry), Valuables the bot's ledger, round
// and keeper marks (valuables).
type (
	ValuableEntry = valuableEntry
	Valuables     = valuables
)

// NewValuables is an empty valuables value, for a brain given none.
func NewValuables() *Valuables { return newValuables() }

// Rounds, Ask, Released, Carried and Stored are an entry's unsold rounds, its ask of one unit,
// the cap's release mark and the units the last decision derived.
func (e *valuableEntry) Rounds() int    { return e.rounds }
func (e *valuableEntry) Ask() int64     { return e.ask }
func (e *valuableEntry) Released() bool { return e.released }
func (e *valuableEntry) Carried() int64 { return e.carried }
func (e *valuableEntry) Stored() int64  { return e.stored }

// SetRounds and SetAsk set an entry's unsold rounds and ask (the unsold round's step).
func (e *valuableEntry) SetRounds(n int)  { e.rounds = n }
func (e *valuableEntry) SetAsk(ask int64) { e.ask = ask }

// Entries are the ledger's entries; the map is the value's own, read by the caller.
func (v *valuables) Entries() map[valuableKey]*valuableEntry { return v.entries }

// Entry is the entry of k, nil for none.
func (v *valuables) Entry(k valuableKey) *valuableEntry { return v.entries[k] }

// Ledger is the entries as kept across restarts (ledger).
func (v *valuables) Ledger() []LedgerEntry { return v.ledger() }

// SetStored sets the accessor of the units the private warehouse holds per entry and whether its
// status is known, which the next Sync reads (valuables.stored).
func (v *valuables) SetStored(f func() (map[valuableKey]int64, bool)) { v.stored = f }

// Sync derives every entry's units from carried and the stored units (sync).
func (v *valuables) Sync(carried map[valuableKey]carriedUnits, firstAsk func(valuableKey) int64, now time.Time) {
	v.sync(carried, firstAsk, now)
}

// CapEntries runs the cap over every entry and returns how many it released (capEntries).
func (v *valuables) CapEntries(p ValuablePolicy, stackable map[int32]bool) int {
	return v.capEntries(p, stackable)
}

// Carried reports whether an entry not released has carried units (carried), ReleasedStored
// whether a released entry has stored units (releasedStored), Released whether entry k is
// released (released) and HeldUnits the units carried and stored (heldUnits).
func (v *valuables) Carried() bool                     { return v.carried() }
func (v *valuables) ReleasedStored() bool              { return v.releasedStored() }
func (v *valuables) Released(k valuableKey) bool       { return v.released(k) }
func (v *valuables) HeldUnits() int64                  { return v.heldUnits() }
func (v *valuables) MarkDeposited(rows []WarehouseRow) { v.markDeposited(rows) }

// NewFind reports whether rows hold a valuable picked up since the last deposit tried (newFind).
func (v *valuables) NewFind(rows []WarehouseRow) bool { return v.newFind(rows) }

// OpenRound opens a round at now anchored at anchor, EndRound ends it (openRound, endRound).
func (v *valuables) OpenRound(anchor Point, now time.Time) { v.openRound(anchor, now) }
func (v *valuables) EndRound(now time.Time)                { v.endRound(now) }

// NoPrivate are the keeper templates that refused a private request, the map the warehouse
// errand shares; it is made on the first call.
func (v *valuables) NoPrivate() map[int32]bool {
	if v.noPrivate == nil {
		v.noPrivate = make(map[int32]bool)
	}
	return v.noPrivate
}

// LastStart is the latest round's start, zero before any, and CapDue whether a round an earlier
// session cut waits for its cap.
func (v *valuables) LastStart() time.Time { return v.lastStart }
func (v *valuables) CapDue() bool         { return v.capDue }

// SetCapDue sets CapDue.
func (v *valuables) SetCapDue(due bool) { v.capDue = due }

// Round is the open round's state and Talk the responder's of the latest one.
func (v *valuables) Round() *valuableRound { return &v.round }

// Talk is the responder's state of the latest round.
func (v *valuables) Talk() *whisperTalk { return &v.talk }

// ValuableRound is the state of a valuables round (valuableRound).
type ValuableRound = valuableRound

// Open and the readers below are the round's fields: open or not, its start, its anchor, the ad
// lines it claimed (the first at First, the last at AdAt), the entries a line named since the round
// last named every entry, the partners it asked, when the walk back after its withdrawal ended and
// whether its end was put off for the Grace.
func (r *valuableRound) Open() bool                  { return r.open }
func (r *valuableRound) Start() time.Time            { return r.start }
func (r *valuableRound) Anchor() Point               { return r.anchor }
func (r *valuableRound) Ads() int                    { return r.ads }
func (r *valuableRound) First() time.Time            { return r.first }
func (r *valuableRound) AdAt() time.Time             { return r.adAt }
func (r *valuableRound) Named() map[valuableKey]bool { return r.named }
func (r *valuableRound) Asked() map[int32]bool       { return r.asked }
func (r *valuableRound) Back() time.Time             { return r.back }
func (r *valuableRound) Extended() bool              { return r.extended }

// SetAds, SetFirst, SetAdAt, SetNamed, SetAsked, SetBack and SetExtended set the fields above.
func (r *valuableRound) SetAds(n int)                    { r.ads = n }
func (r *valuableRound) SetFirst(t time.Time)            { r.first = t }
func (r *valuableRound) SetAdAt(t time.Time)             { r.adAt = t }
func (r *valuableRound) SetNamed(m map[valuableKey]bool) { r.named = m }
func (r *valuableRound) SetAsked(m map[int32]bool)       { r.asked = m }
func (r *valuableRound) SetBack(t time.Time)             { r.back = t }
func (r *valuableRound) SetExtended(extended bool)       { r.extended = extended }

// ValuableInvite is a round's trade request to a whisperer (valuableInvite): the zero value is
// none.
type ValuableInvite = valuableInvite

// NewValuableInvite is the invite of partner, who stood at to, not sent yet.
func NewValuableInvite(partner int32, to Point) ValuableInvite {
	return valuableInvite{partner: partner, to: to}
}

// Partner, To and Sent are the invite's partner, the place the bot walks to and when the
// request went out, zero before.
func (i valuableInvite) Partner() int32  { return i.partner }
func (i valuableInvite) To() Point       { return i.to }
func (i valuableInvite) Sent() time.Time { return i.sent }

// WithSent is the invite with its request sent at now.
func (i valuableInvite) WithSent(now time.Time) ValuableInvite {
	i.sent = now
	return i
}

// Invite is the round's trade request under way, SetInvite sets it.
func (r *valuableRound) Invite() ValuableInvite     { return r.invite }
func (r *valuableRound) SetInvite(i ValuableInvite) { r.invite = i }

// WhisperTalk is the responder's state of the latest round (whisperTalk), WhisperDeal a partner's
// haggle over one entry and WhisperPrice where it stands.
type (
	WhisperTalk  = whisperTalk
	WhisperDeal  = whisperDeal
	WhisperPrice = whisperPrice
)

// NewWhisperDeal is the haggle of partner over k.
func NewWhisperDeal(partner int32, k ValuableKey) WhisperDeal {
	return whisperDeal{partner: partner, k: k}
}

// Partner and Key are the deal's partner and entry.
func (d whisperDeal) Partner() int32   { return d.partner }
func (d whisperDeal) Key() ValuableKey { return d.k }

// NewWhisperPrice is a deal's standing: the partner's current price of one unit, the counters used
// and whether the bot agreed to it.
func NewWhisperPrice(current int64, counters int, agreed bool) WhisperPrice {
	return whisperPrice{current: current, counters: counters, agreed: agreed}
}

// Current, Counters and Agreed are the standing's fields.
func (p whisperPrice) Current() int64 { return p.current }
func (p whisperPrice) Counters() int  { return p.counters }
func (p whisperPrice) Agreed() bool   { return p.agreed }

// Ended is the latest round's end, zero while one is open and before any; Replies the replies sent
// in all, To those per partner and Deals the haggles.
func (t *whisperTalk) Ended() time.Time                    { return t.ended }
func (t *whisperTalk) Replies() int                        { return t.replies }
func (t *whisperTalk) To() map[int32]int                   { return t.to }
func (t *whisperTalk) Deals() map[whisperDeal]whisperPrice { return t.deals }

// SetReplies, SetTo and SetDeals set the fields above.
func (t *whisperTalk) SetReplies(n int)                        { t.replies = n }
func (t *whisperTalk) SetTo(m map[int32]int)                   { t.to = m }
func (t *whisperTalk) SetDeals(m map[whisperDeal]whisperPrice) { t.deals = m }

// Allows reports whether a reply to partner stays within p's caps (allows).
func (t *whisperTalk) Allows(partner int32, p ValuablePolicy) bool { return t.allows(partner, p) }

// NewValuableOffer is the row the bot offers in a trade as valuable entry k.
func NewValuableOffer(row TradeItem, k ValuableKey) TradeOffer { return tradeOffer{row: row, key: k} }

// Key is the ledger entry of a valuable offer, the zero key for a plain row.
func (o tradeOffer) Key() ValuableKey { return o.key }

// The helpers of the ads and whispers (ads.go, whispers.go, valuables.go), pure functions of
// their arguments.

// AdHead and AdTail wrap an ad's labels.
const (
	AdHead = adHead
	AdTail = adTail
)

// AdText is the ad line naming the first of labels that fit a chat line and how many it names
// (adText); ListText is the same for any head and tail (listText).
func AdText(labels []string) (string, int) { return adText(labels) }

// ListText is head, the labels that fit, then tail, and how many it names (listText).
func ListText(head, tail string, labels []string) (string, int) {
	return listText(head, tail, labels)
}

// PriceText writes price as players do, "173k" or "1.2kk" (priceText), and CeilDiv is a / b
// rounded up (ceilDiv).
func PriceText(price int64) string { return priceText(price) }

// CeilDiv is a / b rounded up, for a >= 0 and b > 0.
func CeilDiv(a, b int64) int64 { return ceilDiv(a, b) }

// SafeLead gives text a lowercase "wts " lead when it starts with a command the server drops from
// a whisper, and cuts it to a chat line (safeLead).
func SafeLead(text string) string { return safeLead(text) }

// AskingPrice reports whether line asks a price (askingPrice) and LinePrice reads the one price
// line writes (linePrice).
func AskingPrice(line string) bool { return askingPrice(line) }

// LinePrice is the one price line writes, none when it writes none or two or more.
func LinePrice(line string) (int64, bool) { return linePrice(line) }
