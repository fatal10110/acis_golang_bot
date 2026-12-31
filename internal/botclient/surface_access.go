package botclient

import (
	"log/slog"
	"time"

	sharedxml "github.com/fatal10110/acis_golang/shared/data/xml"
	modelskill "github.com/fatal10110/acis_golang/shared/model/skill"
	"github.com/fatal10110/acis_golang_bot/internal/botnames"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// The reading and writing surface of kept code: an accessor for each field brain
// code outside this package reads, and a setter for each field it writes. They
// hold no logic; the fields stay unexported and the present brain uses them
// directly (docs/new-brain.md section 6). A map or slice an accessor returns is the
// field itself: shared and read only for a TravelMap, which is written once, by its
// builder, and for every other type the owner of the field, never a reader.

// Action

// Interrupts returns the interrupts of an Action.
//
// interrupts marks a cast that answers an opponent's cast
// (Brain.interruptCast), what bot_pvp_interrupts_total counts.
func (a Action) Interrupts() bool { return a.interrupts }

// Item returns the item of an Action.
//
// item is the template id of the item a UseItem or RequestAutoSoulShot
// acts on, or the row id a MultiSellChoose names.
func (a Action) Item() int32 { return a.item }

// Kind returns the kind of an Action.
func (a Action) Kind() ActionKind { return a.kind }

// Learn returns the learn of an Action.
//
// learn marks a recipe book open of the recipe errand (ruleRecipe),
// the one its attempt waits on; the craft row's open is not marked.
func (a Action) Learn() bool { return a.learn }

// Object returns the object of an Action.
//
// object is the object an attack, a selection or a cast acts on, or
// the item a gear UseItem puts on or takes off.
func (a Action) Object() int32 { return a.object }

// Opens returns the opens of an Action.
func (a Action) Opens() bool { return a.opens }

// Payload returns the payload of an Action.
func (a Action) Payload() []byte { return a.payload }

// Skill returns the skill of an Action.
//
// skill is the skill a cast casts; opens marks a cast of an attack
// step, which uses up the target's opener (Brain.opened).
func (a Action) Skill() int32 { return a.skill }

// Walk returns the walk of an Action.
//
// walk marks a move that is one of the walker's segments (goTo), or
// the walker's own /unstuck.
func (a Action) Walk() bool { return a.walk }

// Yes returns the yes of an Action.
//
// yes marks a duel answer that accepts the challenge, a challenge to a
// party duel, or a room invitation answer that accepts it.
func (a Action) Yes() bool { return a.yes }

// SetInterrupts sets the interrupts of an Action.
func (a *Action) SetInterrupts(val bool) { a.interrupts = val }

// SetItem sets the item of an Action.
func (a *Action) SetItem(val int32) { a.item = val }

// SetKind sets the kind of an Action.
func (a *Action) SetKind(val ActionKind) { a.kind = val }

// SetLearn sets the learn of an Action.
func (a *Action) SetLearn(val bool) { a.learn = val }

// SetObject sets the object of an Action.
func (a *Action) SetObject(val int32) { a.object = val }

// SetOpens sets the opens of an Action.
func (a *Action) SetOpens(val bool) { a.opens = val }

// SetPayload sets the payload of an Action.
func (a *Action) SetPayload(val []byte) { a.payload = val }

// SetSkill sets the skill of an Action.
func (a *Action) SetSkill(val int32) { a.skill = val }

// SetWalk sets the walk of an Action.
func (a *Action) SetWalk(val bool) { a.walk = val }

// SetYes sets the yes of an Action.
func (a *Action) SetYes(val bool) { a.yes = val }

// BrainConfig

// Account returns the account of a BrainConfig.
//
// account is the bot's account name the branch draw hashes
// (BranchChoice.Account); a Bot sets it.
func (b BrainConfig) Account() string { return b.account }

// BurstSkips returns the burstSkips of a BrainConfig.
//
// burstSkips counts the EnterWorld burst frames NewWorld skipped, which
// NewBrain logs and counts (Brain.skipped).
func (b BrainConfig) BurstSkips() BurstSkips { return b.burstSkips }

// Chat returns the chat of a BrainConfig.
//
// chat is the bot's whisper replies for the caps, carried from session
// to session by its Bot; nil starts an empty one.
func (b BrainConfig) Chat() *ChatLog { return b.chat }

// Link returns the link of a BrainConfig.
//
// link is the Bot's mailbox, standing order and status board; nil
// takes no panel command and publishes no status.
func (b BrainConfig) Link() *botLink { return b.link }

// Log returns the log of a BrainConfig.
//
// log takes the brain's diagnostics, the Bot's logger; nil discards
// them.
func (b BrainConfig) Log() *slog.Logger { return b.log }

// Markers returns the markers of a BrainConfig.
//
// markers mark the bots' names: the brain answers no whisper from a
// name any of them marks. A Bot sets its SessionConfig.Markers; none
// takes botnames.DefaultMarker.
func (b BrainConfig) Markers() botnames.Markers { return b.markers }

// Preset returns the preset of a BrainConfig.
//
// preset is the persona preset the bot plays (BotConfig.Preset): it
// labels the rule metrics, and stands for SeatsHealer when that is unset.
// A Bot sets it; "" for none.
func (b BrainConfig) Preset() string { return b.preset }

// Projects returns the projects of a BrainConfig.
//
// projects is the bot's open recipe project, carried from session to
// session by its Bot; nil starts with none.
func (b BrainConfig) Projects() *projectBook { return b.projects }

// Valuables returns the valuables of a BrainConfig.
//
// valuables is the bot's valuables ledger and round, carried from
// session to session by its Bot; nil starts an empty one.
func (b BrainConfig) Valuables() *valuables { return b.valuables }

// SetChat sets the chat of a BrainConfig.
func (b *BrainConfig) SetChat(val *ChatLog) { b.chat = val }

// SetLog sets the log of a BrainConfig.
func (b *BrainConfig) SetLog(val *slog.Logger) { b.log = val }

// SetMarkers sets the markers of a BrainConfig.
func (b *BrainConfig) SetMarkers(val botnames.Markers) { b.markers = val }

// SetProjects sets the projects of a BrainConfig.
func (b *BrainConfig) SetProjects(val *projectBook) { b.projects = val }

// SetValuables sets the valuables of a BrainConfig.
func (b *BrainConfig) SetValuables(val *valuables) { b.valuables = val }

// BuffPotion

// Lasts returns the lasts of a BuffPotion.
func (b BuffPotion) Lasts() time.Duration { return b.lasts }

// Stack returns the stack of a BuffPotion.
func (b BuffPotion) Stack() StackEffect { return b.stack }

// Channel

// AskedAt returns the askedAt of a Channel.
func (c *Channel) AskedAt() time.Time { return c.askedAt }

// ListAsked returns the listAsked of a Channel.
func (c *Channel) ListAsked() time.Time { return c.listAsked }

// Listed returns the listed of a Channel.
//
// listed is set once an overview arrived, at listedAt; listAsked is
// when the bot last asked for one.
func (c *Channel) Listed() bool { return c.listed }

// ListedAt returns the listedAt of a Channel.
func (c *Channel) ListedAt() time.Time { return c.listedAt }

// SetAsked sets the asked of a Channel.
func (c *Channel) SetAsked(val int32) { c.asked = val }

// SetAskedAt sets the askedAt of a Channel.
func (c *Channel) SetAskedAt(val time.Time) { c.askedAt = val }

// SetListAsked sets the listAsked of a Channel.
func (c *Channel) SetListAsked(val time.Time) { c.listAsked = val }

// ChannelParty

// SetAskedAt sets the askedAt of a ChannelParty.
func (c *ChannelParty) SetAskedAt(val time.Time) { c.askedAt = val }

// ConnLost

// Err returns the err of a ConnLost.
func (c ConnLost) Err() error { return c.err }

// DecodeSkipped

// Err returns the err of a DecodeSkipped.
func (d DecodeSkipped) Err() error { return d.err }

// Key returns the key of a DecodeSkipped.
func (d DecodeSkipped) Key() opcodeKey { return d.key }

// Length returns the length of a DecodeSkipped.
func (d DecodeSkipped) Length() int { return d.length }

// DemandPiece

// Item returns the item of a DemandPiece.
func (d DemandPiece) Item() int32 { return d.item }

// Pays returns the pays of a DemandPiece.
func (d DemandPiece) Pays() int64 { return d.pays }

// Recipe returns the recipe of a DemandPiece.
func (d DemandPiece) Recipe() int32 { return d.recipe }

// Units returns the units of a DemandPiece.
func (d DemandPiece) Units() int32 { return d.units }

// SetItem sets the item of a DemandPiece.
func (d *DemandPiece) SetItem(val int32) { d.item = val }

// SetMost sets the most of a DemandPiece.
func (d *DemandPiece) SetMost(val int64) { d.most = val }

// SetPays sets the pays of a DemandPiece.
func (d *DemandPiece) SetPays(val int64) { d.pays = val }

// SetRecipe sets the recipe of a DemandPiece.
func (d *DemandPiece) SetRecipe(val int32) { d.recipe = val }

// SetUnits sets the units of a DemandPiece.
func (d *DemandPiece) SetUnits(val int32) { d.units = val }

// Stocked returns the stocked of a DemandPiece.
func (d DemandPiece) Stocked() bool { return d.stocked }

// SetStocked sets the stocked of a DemandPiece.
func (d *DemandPiece) SetStocked(val bool) { d.stocked = val }

// Destination

// At returns the at of a Destination.
func (d Destination) At() Point { return d.at }

// Cmd returns the cmd of a Destination.
//
// cmd, set for a dungeon gatekeeper's destination, is the command
// prefix of the link on its first page that teleports the bot there
// (folk_dungeon.go: necro, cata, exit); the link is read from the page.
func (d Destination) Cmd() string { return d.cmd }

// Index returns the index of a Destination.
//
// index is its position in the NPC's whole list, other kinds counted:
// the list page links it as "teleport <index>" (gatekeeper.Window).
func (d Destination) Index() int { return d.index }

// Price returns the price of a Destination.
//
// price is its base price in adena: the server only ever lowers it
// (weekend core time) or waives it (free teleports).
func (d Destination) Price() int32 { return d.price }

// SetAt sets the at of a Destination.
func (d *Destination) SetAt(val Point) { d.at = val }

// SetCmd sets the cmd of a Destination.
func (d *Destination) SetCmd(val string) { d.cmd = val }

// SetIndex sets the index of a Destination.
func (d *Destination) SetIndex(val int) { d.index = val }

// SetPrice sets the price of a Destination.
func (d *Destination) SetPrice(val int32) { d.price = val }

// Gatekeeper

// At returns the at of a Gatekeeper.
func (g Gatekeeper) At() Point { return g.at }

// Dests returns the dests of a Gatekeeper.
func (g Gatekeeper) Dests() []Destination { return g.dests }

// NPCID returns the npcID of a Gatekeeper.
func (g Gatekeeper) NPCID() int32 { return g.npcID }

// Seal returns the seal of a Gatekeeper.
//
// seal is the seal governing a dungeon gatekeeper's way in (Avarice a
// necropolis, Gnosis a catacomb); 0 for a way out and for a standard
// gatekeeper.
func (g Gatekeeper) Seal() Seal { return g.seal }

// SetAt sets the at of a Gatekeeper.
func (g *Gatekeeper) SetAt(val Point) { g.at = val }

// SetDests sets the dests of a Gatekeeper.
func (g *Gatekeeper) SetDests(val []Destination) { g.dests = val }

// SetNPCID sets the npcID of a Gatekeeper.
func (g *Gatekeeper) SetNPCID(val int32) { g.npcID = val }

// SetSeal sets the seal of a Gatekeeper.
func (g *Gatekeeper) SetSeal(val Seal) { g.seal = val }

// GearItem

// Grade returns the grade of a GearItem.
func (g GearItem) Grade() int32 { return g.grade }

// Kind returns the kind of a GearItem.
//
// kind is a weapon's type, with "/MAGIC" for a magical one, and a body or
// legs piece's armor type; "" for any other piece.
func (g GearItem) Kind() string { return g.kind }

// Part returns the part of a GearItem.
//
// part is the body part mask of the template.
func (g GearItem) Part() int32 { return g.part }

// Tmpl returns the tmpl of a GearItem.
//
// tmpl is the template, whose stats and enchant gain score it.
func (g GearItem) Tmpl() datapack.Item { return g.tmpl }

// GradePiece

// SetItem sets the item of a GradePiece.
func (g *GradePiece) SetItem(val int32) { g.item = val }

// SetMost sets the most of a GradePiece.
func (g *GradePiece) SetMost(val int64) { g.most = val }

// SetPays sets the pays of a GradePiece.
func (g *GradePiece) SetPays(val int64) { g.pays = val }

// InspectState

// Asked returns the asked of an InspectState.
func (i *InspectState) Asked() bool { return i.asked }

// Deadline returns the deadline of an InspectState.
func (i *InspectState) Deadline() time.Time { return i.deadline }

// Replies returns the replies of an InspectState.
func (i *InspectState) Replies() []chan<- Inspection { return i.replies }

// WakeAt returns the wakeAt of an InspectState.
func (i *InspectState) WakeAt() time.Time { return i.wakeAt }

// SetAsked sets the asked of an InspectState.
func (i *InspectState) SetAsked(val bool) { i.asked = val }

// SetDeadline sets the deadline of an InspectState.
func (i *InspectState) SetDeadline(val time.Time) { i.deadline = val }

// SetReplies sets the replies of an InspectState.
func (i *InspectState) SetReplies(val []chan<- Inspection) { i.replies = val }

// SetWakeAt sets the wakeAt of an InspectState.
func (i *InspectState) SetWakeAt(val time.Time) { i.wakeAt = val }

// ItemDrop

// Item returns the item of a ItemDrop.
func (d ItemDrop) Item() int32 { return d.item }

// Each returns the each of a ItemDrop.
func (d ItemDrop) Each() float64 { return d.each }

// Spoil returns the spoil of a ItemDrop.
func (d ItemDrop) Spoil() bool { return d.spoil }

// Mail

// Answer returns the answer of a Mail.
func (m Mail) Answer() chan error { return m.answer }

// Cmd returns the cmd of a Mail.
func (m Mail) Cmd() Command { return m.cmd }

// Deadline returns the deadline of a Mail.
func (m Mail) Deadline() time.Time { return m.deadline }

// Inspect returns the inspect of a Mail.
func (m Mail) Inspect() chan Inspection { return m.inspect }

// Queued returns the queued of a Mail.
func (m Mail) Queued() bool { return m.queued }

// MarketBuyRow

// Item returns the item of a MarketBuyRow.
func (m MarketBuyRow) Item() int32 { return m.item }

// Price returns the price of a MarketBuyRow.
func (m MarketBuyRow) Price() int32 { return m.price }

// Wanted returns the wanted of a MarketBuyRow.
func (m MarketBuyRow) Wanted() int32 { return m.wanted }

// SetCount sets the count of a MarketBuyRow.
func (m *MarketBuyRow) SetCount(val int32) { m.count = val }

// SetItem sets the item of a MarketBuyRow.
func (m *MarketBuyRow) SetItem(val int32) { m.item = val }

// SetPrice sets the price of a MarketBuyRow.
func (m *MarketBuyRow) SetPrice(val int32) { m.price = val }

// SetWanted sets the wanted of a MarketBuyRow.
func (m *MarketBuyRow) SetWanted(val int32) { m.wanted = val }

// MarketCraftRow

// Fee returns the fee of a MarketCraftRow.
func (m MarketCraftRow) Fee() int32 { return m.fee }

// Recipe returns the recipe of a MarketCraftRow.
func (m MarketCraftRow) Recipe() int32 { return m.recipe }

// SetFee sets the fee of a MarketCraftRow.
func (m *MarketCraftRow) SetFee(val int32) { m.fee = val }

// SetProduct sets the product of a MarketCraftRow.
func (m *MarketCraftRow) SetProduct(val int32) { m.product = val }

// SetRecipe sets the recipe of a MarketCraftRow.
func (m *MarketCraftRow) SetRecipe(val int32) { m.recipe = val }

// MarketDemand

// Customer returns the customer of a MarketDemand.
func (m MarketDemand) Customer() int32 { return m.customer }

// MarketHandover

// At returns the at of a MarketHandover.
//
// at is where the crafter stood when it marked the hand-over ready
// (readyHandover): its store place, which its listing named until the
// claim ended the session. The customer walks there while the crafter
// is out of its sight (#921).
func (m MarketHandover) At() Point { return m.at }

// Count returns the units a customer sale hands in its one trade (#1595), at least one.
func (m MarketHandover) Count() int32 { return max(m.count, 1) }

// Crafter returns the crafter of a MarketHandover.
func (m MarketHandover) Crafter() int32 { return m.crafter }

// Crafters returns the crafters of a MarketHandover.
func (m MarketHandover) Crafters() []int32 { return m.crafters }

// Customer returns the customer of a MarketHandover.
func (m MarketHandover) Customer() int32 { return m.customer }

// Expires returns the expires of a MarketHandover: when the board drops it unless it moves on.
func (m MarketHandover) Expires() time.Time { return m.expires }

// ID returns the id of a MarketHandover.
func (m MarketHandover) ID() int { return m.id }

// Item returns the item of a MarketHandover.
func (m MarketHandover) Item() int32 { return m.item }

// Price returns the price of a MarketHandover.
func (m MarketHandover) Price() int32 { return m.price }

// Recipe returns the recipe of a MarketHandover.
func (m MarketHandover) Recipe() int32 { return m.recipe }

// Rows returns the rows of a MarketHandover.
func (m MarketHandover) Rows() []buyRow { return m.rows }

// State returns the state of a MarketHandover.
func (m MarketHandover) State() handoverState { return m.state }

// Town returns the town of a MarketHandover.
func (m MarketHandover) Town() int { return m.town }

// MarketListing

// At returns the at of a MarketListing.
func (m MarketListing) At() Point { return m.at }

// Buy returns the buy of a MarketListing.
func (m MarketListing) Buy() []MarketBuyRow { return m.buy }

// Craft returns the craft of a MarketListing.
func (m MarketListing) Craft() []MarketCraftRow { return m.craft }

// CreateItem returns the createItem of a MarketListing.
//
// createItem and maxMP are a workshop's crafter's Create Item level
// and max MP, which bound what it can make for a customer; every
// listing of a workshop carries createItem (a scroll sale reads it),
// a manufacture listing maxMP too.
func (m MarketListing) CreateItem() int32 { return m.createItem }

// Kind returns the kind of a MarketListing.
func (m MarketListing) Kind() storeKind { return m.kind }

// MaxMP returns the maxMP of a MarketListing.
//
// createItem and maxMP are a workshop's crafter's Create Item level
// and max MP, which bound what it can make for a customer; every
// listing of a workshop carries createItem (a scroll sale reads it),
// a manufacture listing maxMP too.
func (m MarketListing) MaxMP() int32 { return m.maxMP }

// Owner returns the owner of a MarketListing.
func (m MarketListing) Owner() int32 { return m.owner }

// Sell returns the sell of a MarketListing.
func (m MarketListing) Sell() []MarketSellRow { return m.sell }

// Town returns the town of a MarketListing.
func (m MarketListing) Town() int { return m.town }

// SetBuy sets the buy of a MarketListing.
func (m *MarketListing) SetBuy(val []MarketBuyRow) { m.buy = val }

// SetCraft sets the craft of a MarketListing.
func (m *MarketListing) SetCraft(val []MarketCraftRow) { m.craft = val }

// SetCreateItem sets the createItem of a MarketListing.
func (m *MarketListing) SetCreateItem(val int32) { m.createItem = val }

// SetKind sets the kind of a MarketListing.
func (m *MarketListing) SetKind(val storeKind) { m.kind = val }

// SetMaxMP sets the maxMP of a MarketListing.
func (m *MarketListing) SetMaxMP(val int32) { m.maxMP = val }

// SetName sets the name of a MarketListing.
func (m *MarketListing) SetName(val string) { m.name = val }

// SetOwner sets the owner of a MarketListing.
func (m *MarketListing) SetOwner(val int32) { m.owner = val }

// SetSell sets the sell of a MarketListing.
func (m *MarketListing) SetSell(val []MarketSellRow) { m.sell = val }

// MarketSellRow

// Count returns the count of a MarketSellRow.
func (m MarketSellRow) Count() int32 { return m.count }

// Enchant returns the enchant of a MarketSellRow.
func (m MarketSellRow) Enchant() uint16 { return m.enchant }

// Item returns the item of a MarketSellRow.
func (m MarketSellRow) Item() int32 { return m.item }

// Price returns the price of a MarketSellRow.
func (m MarketSellRow) Price() int32 { return m.price }

// SetCount sets the count of a MarketSellRow.
func (m *MarketSellRow) SetCount(val int32) { m.count = val }

// SetEnchant sets the enchant of a MarketSellRow.
func (m *MarketSellRow) SetEnchant(val uint16) { m.enchant = val }

// SetItem sets the item of a MarketSellRow.
func (m *MarketSellRow) SetItem(val int32) { m.item = val }

// SetPrice sets the price of a MarketSellRow.
func (m *MarketSellRow) SetPrice(val int32) { m.price = val }

// MarketView

// Demand returns the demand of a MarketView.
func (m *MarketView) Demand() []MarketDemand { return m.demand }

// Handovers returns the handovers of a MarketView.
func (m *MarketView) Handovers() []MarketHandover { return m.handovers }

// Listings returns the listings of a MarketView.
func (m *MarketView) Listings() []MarketListing { return m.listings }

// Roster returns the roster of a MarketView.
func (m *MarketView) Roster() []RosterEntry { return m.roster }

// Version returns the version of a MarketView.
func (m *MarketView) Version() uint64 { return m.version }

// Wants returns the wants of a MarketView.
//
// wants are the workshops' wants by owner, claims the claims on them
// by item then bot, their expiry left out.
func (m *MarketView) Wants() []marketWant { return m.wants }

// SellVersion returns the version of the board's last change of a sell
// store's listing, as of the MarketView: two views of one board with the
// same hold the same sell listings.
func (m *MarketView) SellVersion() uint64 { return m.sellVersion }

// WantOwners returns the owners of the wants of item, in the order of
// Wants, an owner once a piece; nil for none. It is shared with every
// reader of the view, which never writes to it.
func (m *MarketView) WantOwners(item int32) []int32 { return m.wantOwners[item] }

// MultisellPage

// Bypasses returns the bypasses of a MultisellPage.
func (m MultisellPage) Bypasses() []string { return m.bypasses }

// MultisellPages

// SetCache sets the cache of a MultisellPages.
func (m *MultisellPages) SetCache(val map[string]MultisellPage) { m.cache = val }

// SetHTML sets the html of a MultisellPages.
func (m *MultisellPages) SetHTML(val *sharedxml.HTML) { m.html = val }

// MultisellReach

// Bypasses returns the bypasses of a MultisellReach.
//
// bypasses are the dialog commands from the NPC's first chat page to
// the list, each sent as npc_<objectId>_<command>; the last opens it.
func (m MultisellReach) Bypasses() []string { return m.bypasses }

// NPC returns the npc of a MultisellReach.
func (m MultisellReach) NPC() int32 { return m.npc }

// MultisellSource

// Entry returns the entry of a MultisellSource.
//
// entry is the row's index in the list's file order.
func (m MultisellSource) Entry() int { return m.entry }

// List returns the list of a MultisellSource.
func (m MultisellSource) List() *multisellList { return m.list }

// Object

// Move returns the move of an Object.
func (o *Object) Move() motion { return o.move }

// Pacer

// LastSent returns the lastSent of a Pacer.
//
// lastSent is the last send of any frame; the brain started at it.
func (p *Pacer) LastSent() time.Time { return p.lastSent }

// PotionHeal

// Total returns the total of a PotionHeal.
func (h PotionHeal) Total() float64 { return h.total }

// Rate returns the rate of a PotionHeal.
func (h PotionHeal) Rate() float64 { return h.rate }

// Reagent

// Item returns the item of a Reagent.
func (r Reagent) Item() int32 { return r.item }

// Count returns the count of a Reagent.
func (r Reagent) Count() int32 { return r.count }

// RosterEntry

// Book returns the book of a RosterEntry.
func (r *RosterEntry) Book() []int32 { return r.book }

// CreateItem returns the createItem of a RosterEntry.
func (r *RosterEntry) CreateItem() int32 { return r.createItem }

// Owner returns the owner of a RosterEntry.
func (r *RosterEntry) Owner() int32 { return r.owner }

// Skip returns the skip of a RosterEntry.
func (r *RosterEntry) Skip() []int32 { return r.skip }

// Town returns the town of a RosterEntry.
func (r *RosterEntry) Town() int { return r.town }

// SetBook sets the book of a RosterEntry.
func (r *RosterEntry) SetBook(val []int32) { r.book = val }

// SetCreateItem sets the createItem of a RosterEntry.
func (r *RosterEntry) SetCreateItem(val int32) { r.createItem = val }

// SetOwner sets the owner of a RosterEntry.
func (r *RosterEntry) SetOwner(val int32) { r.owner = val }

// SetSkip sets the skip of a RosterEntry.
func (r *RosterEntry) SetSkip(val []int32) { r.skip = val }

// SetTown sets the town of a RosterEntry.
func (r *RosterEntry) SetTown(val int) { r.town = val }

// SelfState

// CastEnd returns the castEnd of a SelfState.
//
// castEnd is when the bot's own cast in progress hits, coolEnd when its
// cool time ends (zero for a cast with none), swingEnd when
// its own melee swing in progress ends, postureEnd when its own sit-down
// or stand-up ends.
func (s *SelfState) CastEnd() time.Time { return s.castEnd }

// DeathPenaltyKnown returns the deathPenaltyKnown of a SelfState.
func (s *SelfState) DeathPenaltyKnown() bool { return s.deathPenaltyKnown }

// Move returns the move of a SelfState.
func (s *SelfState) Move() motion { return s.move }

// SetAnswerLag sets the answerLag of a SelfState.
func (s *SelfState) SetAnswerLag(val time.Duration) { s.answerLag = val }

// SetCoolEnd sets the coolEnd of a SelfState.
func (s *SelfState) SetCoolEnd(val time.Time) { s.coolEnd = val }

// ShotItem

// Kind returns the kind of a ShotItem.
func (i ShotItem) Kind() datapack.EtcKind { return i.kind }

// Grade returns the grade of a ShotItem.
func (i ShotItem) Grade() int32 { return i.grade }

// Beginner returns the beginner of a ShotItem.
func (i ShotItem) Beginner() bool { return i.beginner }

// SpotRegistry

// Points returns the points of a SpotRegistry.
//
// points keeps spotPoint's answers; it has its own lock.
func (s *SpotRegistry) Points() *SpotPoints { return &s.points }

// StackEffect

// Kind returns the kind of a StackEffect.
func (s StackEffect) Kind() string { return s.kind }

// Order returns the order of a StackEffect.
func (s StackEffect) Order() float64 { return s.order }

// StockCount

// SetCount sets the count of a StockCount.
func (s *StockCount) SetCount(val int64) { s.count = val }

// SetItem sets the item of a StockCount.
func (s *StockCount) SetItem(val int32) { s.item = val }

// StoreRegistry

// Index returns the index of a StoreRegistry.
func (s *StoreRegistry) Index() *ledgerIndex { return s.index }

// Tell

// Clan returns the clan of a Tell.
func (t Tell) Clan() bool { return t.clan }

// Cmd returns the cmd of a Tell.
func (t Tell) Cmd() command { return t.cmd }

// Name returns the name of a Tell.
func (t Tell) Name() string { return t.name }

// Sender returns the sender of a Tell.
func (t Tell) Sender() int32 { return t.sender }

// SetClan sets the clan of a Tell.
func (t *Tell) SetClan(val bool) { t.clan = val }

// SetCmd sets the cmd of a Tell.
func (t *Tell) SetCmd(val command) { t.cmd = val }

// SetName sets the name of a Tell.
func (t *Tell) SetName(val string) { t.name = val }

// SetSender sets the sender of a Tell.
func (t *Tell) SetSender(val int32) { t.sender = val }

// Trade

// Added returns the added of a Trade.
func (t *Trade) Added() int { return t.added }

// CancelAt returns the cancelAt of a Trade.
func (t *Trade) CancelAt() time.Time { return t.cancelAt }

// Confirmed returns the confirmed of a Trade.
func (t *Trade) Confirmed() bool { return t.confirmed }

// Offer returns the offer of a Trade.
//
// offer is what the bot offers, picked before its first add; added
// counts the adds it sent, one per offer row, each once the one before
// it is in Own. confirmed is set once the bot sent its confirm,
// cancelAt once it sent its cancel: each goes out once a trade.
func (t *Trade) Offer() []tradeOffer { return t.offer }

// Sale returns the sale of a Trade.
func (t *Trade) Sale() int64 { return t.sale }

// Valuable returns the valuable of a Trade.
//
// valuable is set while the bot's offer is valuables
// (Brain.valuableGoods); sale is then the trade's price, fixed when the
// bot confirms, which a SendTradeDone with success counts in the
// session's valuables budget (Brain.valuableSaleEvent).
func (t *Trade) Valuable() bool { return t.valuable }

// SetAdded sets the added of a Trade.
func (t *Trade) SetAdded(val int) { t.added = val }

// SetCancelAt sets the cancelAt of a Trade.
func (t *Trade) SetCancelAt(val time.Time) { t.cancelAt = val }

// SetConfirmed sets the confirmed of a Trade.
func (t *Trade) SetConfirmed(val bool) { t.confirmed = val }

// SetOffer sets the offer of a Trade.
func (t *Trade) SetOffer(val []tradeOffer) { t.offer = val }

// SetSale sets the sale of a Trade.
func (t *Trade) SetSale(val int64) { t.sale = val }

// SetValuable sets the valuable of a Trade.
func (t *Trade) SetValuable(val bool) { t.valuable = val }

// TravelMap

// Arrows returns the arrows of a TravelMap.
//
// arrows maps each bow template to the arrow template it shoots
// (indexArrows).
func (t *TravelMap) Arrows() map[int32]int32 { return t.arrows }

// BuffPotions returns the buffPotions of a TravelMap.
//
// buffPotions are the datapack's buff potions (indexBuffPotions), and
// stacks the stack effect of every skill level that shares a stack type
// with one of them, by skill id then level: what stackOf reads the
// bot's effects with.
func (t *TravelMap) BuffPotions() map[int32]BuffPotion { return t.buffPotions }

// CastRanges returns the castRanges of a TravelMap.
//
// castRanges are the cast ranges of every skill level
// (datapack.Skill.CastRange): what the fight sizes a cast's stand
// point with (Brain.castReach).
func (t *TravelMap) CastRanges() map[datapack.SkillRef]int32 { return t.castRanges }

// Cheapest returns the cheapest of a TravelMap.
func (t *TravelMap) Cheapest() map[int32]int32 { return t.cheapest }

// Classes returns the classes of a TravelMap.
//
// classes are the class templates (datapack.Datapack.Classes), skills
// every skill level (datapack.Datapack.Skills), setSkills the skills
// armor sets grant and refMobs the reference monster of each level
// (indexRefMobs): what the gear and dye errands value gear with through
// the character model (gearModel).
func (t *TravelMap) Classes() map[int32]datapack.Class { return t.classes }

// CraftItems returns the craftItems of a TravelMap.
func (t *TravelMap) CraftItems() map[int32]bool { return t.craftItems }

// Crystals returns the crystals of a TravelMap.
//
// crystals are the gear templates the server crystallizes, with what
// a +0 one gives (indexCrystals): what the crafter weighs to
// crystallize.
func (t *TravelMap) Crystals() map[int32]crystalYield { return t.crystals }

// Drops returns the drops of a TravelMap.
//
// drops are the items of each NPC template's DROP categories with their
// expected count a kill (indexDrops): what the hunt values a spot's
// wanted drops by (huntValues, #788).
func (t *TravelMap) Drops() map[int32][]ItemDrop { return t.drops }

// DualGear returns the dualGear of a TravelMap.
//
// dualGear are the dual swords list 1001 makes, and luxuryGear the
// pieces the luxury lists make (indexExchangeGear).
func (t *TravelMap) DualGear() []int32 { return t.dualGear }

// Dyes returns the dyes of a TravelMap.
func (t *TravelMap) Dyes() map[int32]bool { return t.dyes }

// GatekeeperList returns the gatekeepers of a TravelMap.
func (t *TravelMap) GatekeeperList() []Gatekeeper { return t.gatekeepers }

// Gear returns the gear of a TravelMap.
//
// gear are the weapon and armor templates bots may wear, and shopGear
// the ones spawned merchants sell, in any town, by slot then price
// (gearCandidates ranks them by score).
func (t *TravelMap) Gear() map[int32]GearItem { return t.gear }

// Equipment returns the equipment of a TravelMap.
//
// equipment are the weapon and armor templates that sell for a price,
// whatever their kind: Gear, and the magic books, fishing rods and the like
// no class wields. The loot's last places of the bag admit them all (#1562);
// Gear stays what a class wields.
func (t *TravelMap) Equipment() map[int32]bool { return t.equipment }

// Grades returns the grades of a TravelMap.
//
// grades are the crystal grades of every item template whose
// crystal_type is D or up, whatever its type (datapack.Datapack.Grades):
// a recipe product's grade, where crystals is only the crystallizable
// gear's.
func (t *TravelMap) Grades() map[int32]int { return t.grades }

// Guards returns the guards of a TravelMap.
//
// guards are the fixed spawns of the NPCs of template type Guard: what
// a karma bot keeps karmaClear from (docs/pvp/karma.md).
func (t *TravelMap) Guards() []Point { return t.guards }

// HealSps returns the healSps of a TravelMap.
//
// healSps are the spiritshot heal corrections
// (datapack.Datapack.HealSps): what a support's charged HEAL adds in the
// gear model (gearRole).
func (t *TravelMap) HealSps() *modelskill.HealSpsTable { return t.healSps }

// Heals returns the heals of a TravelMap.
//
// heals are what each of them restores (indexPotionHeals): what the
// bot weighs a pack with (Brain.packFight).
func (t *TravelMap) Heals() map[int32]PotionHeal { return t.heals }

// Hennas returns the hennas of a TravelMap.
//
// hennas are the dye symbols by id (datapack.Datapack.Hennas): what
// the dye errand checks prices, dyes and class lists with; dyes are the
// dye templates they draw with (setHennas).
func (t *TravelMap) Hennas() map[int32]datapack.Henna { return t.hennas }

// Herbs returns the herbs of a TravelMap.
//
// herbs are the herb templates (datapack.Datapack.Herbs): a herb
// picked up takes no inventory slot (Brain.slotsNeeded).
func (t *TravelMap) Herbs() map[int32]bool { return t.herbs }

// ItemNames returns the itemNames of a TravelMap.
func (t *TravelMap) ItemNames() map[int32]string { return t.itemNames }

// Keepers returns the keepers of a TravelMap.
//
// keepers are the warehouse keeper templates with a fixed spawn whose
// pages link a warehouse (warehouseKeepers).
func (t *TravelMap) Keepers() map[int32]bool { return t.keepers }

// KillValues returns the killValues of a TravelMap.
//
// killValues are the adena a kill of each NPC template that drops
// anything is worth (indexKillValues): what the earning mode ranks
// spots by (earnRate, #527).
func (t *TravelMap) KillValues() map[int32]float64 { return t.killValues }

// LuxuryGear returns the luxuryGear of a TravelMap.
//
// dualGear are the dual swords list 1001 makes, and luxuryGear the
// pieces the luxury lists make (indexExchangeGear).
func (t *TravelMap) LuxuryGear() []int32 { return t.luxuryGear }

// NoSell returns the noSell of a TravelMap.
func (t *TravelMap) NoSell() map[int32]bool { return t.noSell }

// Prices returns the prices of a TravelMap.
//
// prices are the reference prices of the item templates a store can
// list (datapack.Datapack.Prices): the price a store's manage list shows, which
// prices the loot a bot sells by trade (Brain.tradePrice).
func (t *TravelMap) Prices() map[int32]int32 { return t.prices }

// Products returns the products of a TravelMap.
//
// products maps the lower-case name of each recipe product to its
// template (indexProductNames): what a craft order names. itemNames
// maps each such product and every priced template to its name: the
// craft order's and the valuables' labels.
func (t *TravelMap) Products() map[string]int32 { return t.products }

// Recipes returns the recipes of a TravelMap.
//
// recipes are the craft recipes by id (datapack.Datapack.Recipes), and
// craftItems every template one of them uses or makes, its scroll
// included: what the crafter plans with and deposits (Persona.Crafter).
func (t *TravelMap) Recipes() map[int32]datapack.Recipe { return t.recipes }

// ScrollSources returns the scrollSources of a TravelMap.
//
// scrollSources are the monsters each recipe scroll drops or is spoiled
// from (indexScrollSources): the workshop inspect's (#901).
func (t *TravelMap) ScrollSources() map[int32][]ScrollSource { return t.scrollSources }

// Servitors returns the servitors of a TravelMap.
//
// servitors are the NPC templates of type Servitor (indexServitors): the
// stats the model counts a servitor with (servitorModel).
func (t *TravelMap) Servitors() map[int32]datapack.NPC { return t.servitors }

// ArmorSetPieces returns the setPieces of a TravelMap.
func (t *TravelMap) ArmorSetPieces() map[int32]bool { return t.setPieces }

// ArmorSetSkills returns the setSkills of a TravelMap.
func (t *TravelMap) ArmorSetSkills() map[int32]bool { return t.setSkills }

// Sets returns the sets of a TravelMap.
//
// sets are the armor sets of gear pieces, by chest (indexSets), and
// setPieces every template one of them names.
func (t *TravelMap) Sets() map[int32]armorSet { return t.sets }

// ShadowWeapons returns the shadowWeapons of a TravelMap.
func (t *TravelMap) ShadowWeapons() map[int32]GearItem { return t.shadowWeapons }

// Shadows returns the shadows of a TravelMap.
//
// shadows are the shadow item templates (a mana Duration): never
// valuable, sold, crystallized or saved for; shadowWeapons are the
// weapons among them a class wields, the rental's (shadow.go).
func (t *TravelMap) Shadows() map[int32]bool { return t.shadows }

// ShopGear returns the shopGear of a TravelMap.
func (t *TravelMap) ShopGear() []int32 { return t.shopGear }

// Shops returns the shops of a TravelMap.
//
// shops are the buylists of each merchant NPC template a bot can open
// (servedShops), and cheapest the lowest base price of each item they
// sell. noSell are the merchants among them whose page buys nothing.
func (t *TravelMap) Shops() map[int32][]shopList { return t.shops }

// Shots returns the shots of a TravelMap.
//
// shots are the datapack's player shots (indexShots), weapons what
// each weapon template charges (indexWeapons), and spawnedSold the
// items spawned merchants sell (spawnedSold).
func (t *TravelMap) Shots() map[int32]ShotItem { return t.shots }

// Skills returns the skills of a TravelMap.
func (t *TravelMap) Skills() map[datapack.SkillRef]datapack.Skill { return t.skills }

// SpawnedSold returns the spawnedSold of a TravelMap.
func (t *TravelMap) SpawnedSold() map[int32]bool { return t.spawnedSold }

// Spawns returns the spawns of a TravelMap.
//
// spawns are the fixed spawn points of each NPC template.
func (t *TravelMap) Spawns() map[int32][]Point { return t.spawns }

// SpoilValues returns the spoilValues of a TravelMap.
//
// spoilValues are the adena a spoiled kill of each NPC template adds by
// its SPOIL categories (indexSpoilValues): what a spoiler's spot value
// weighs on top of killValues (huntValues, spotWorth, #980).
func (t *TravelMap) SpoilValues() map[int32]float64 { return t.spoilValues }

// Stackable returns the stackable of a TravelMap.
//
// stackable are the priced templates that stack: the private warehouse
// stores one row of each, not one per unit (valuables.rows).
func (t *TravelMap) Stackable() map[int32]bool { return t.stackable }

// Trainers returns the trainers of a TravelMap.
//
// trainers are the trainers of each class (indexTrainers): what the
// build learns at (Brain.build).
func (t *TravelMap) Trainers() map[int32][]int32 { return t.trainers }

// Weapons returns the weapons of a TravelMap.
func (t *TravelMap) Weapons() map[int32]weapon { return t.weapons }

// Weights returns the weights of a TravelMap.
//
// weights are the weights of every item template the datapack read, 0 for
// one that weighs nothing (a recipe scroll, a herb and a key among them,
// #1560); one it lacks weighs an unknown amount: the supplies'
// (SupplyPolicy.BuyLoad) and the junk's a town visit sheds
// (SupplyPolicy.ShedMin).
func (t *TravelMap) Weights() map[int32]int32 { return t.weights }

// Zones returns the zones of a TravelMap.
//
// zones are the zones that decide where a character may fight
// (datapack.Datapack.Zones): the PvP world model's arenas.
func (t *TravelMap) Zones() datapack.Zones { return t.zones }

// Verdict

// Ok returns the ok of a Verdict.
func (v Verdict) Ok() bool { return v.ok }

// WantPiece

// Item returns the item of a WantPiece.
func (w WantPiece) Item() int32 { return w.item }

// Price returns the price of a WantPiece.
func (w WantPiece) Price() int64 { return w.price }

// SetItem sets the item of a WantPiece.
func (w *WantPiece) SetItem(val int32) { w.item = val }

// SetPrice sets the price of a WantPiece.
func (w *WantPiece) SetPrice(val int64) { w.price = val }

// SetUnits sets the units of a WantPiece.
func (w *WantPiece) SetUnits(val int32) { w.units = val }

// Full returns the full of a WantPiece.
func (w WantPiece) Full() bool { return w.full }

// SetFull sets the full of a WantPiece.
func (w *WantPiece) SetFull(val bool) { w.full = val }

// World

// Gen returns the gen of a World.
//
// gen counts the events applied but the moves and the status and looks
// of other objects, which change nothing of the bot's own: a cache of
// values derived from the bot's character that checked its inputs at
// one count needs no check again until the next (Brain.valuer).
func (w *World) Gen() uint64 { return w.gen }

// LastHit returns the lastHit of a World.
//
// lastHit is the creature that last hit the bot this life, kept past
// attackerWindow for the death record (#853).
func (w *World) LastHit() lastHit { return w.lastHit }

// SkillReadyAt returns the skillReady of a World.
func (w *World) SkillReadyAt() map[int32]time.Time { return w.skillReady }

// SetHeldSwing sets the heldSwing of a World.
func (w *World) SetHeldSwing(val func() SwingKind) { w.heldSwing = val }

// SetSkillReady sets the skillReady of a World.
func (w *World) SetSkillReady(val map[int32]time.Time) { w.skillReady = val }

// botLink

// Board returns the board of a botLink.
func (b *botLink) Board() *statusBoard { return &b.board }

// Crafter returns the crafter of a botLink.
//
// crafter is how the crafter's last cycle ended and until when its
// breaker holds: the next session's brain resumes from it.
func (b *botLink) Crafter() craftEnded { return b.crafter }

// Duels returns the duels of a botLink.
//
// duels is the run's duel tally (Status.PvP), kept by each session's
// brain on Run's goroutine.
func (b *botLink) Duels() DuelTally { return b.duels }

// Leaders returns the leaders of a botLink.
func (b *botLink) Leaders() map[string]bool { return b.leaders }

// Listed returns the listed of a botLink.
func (b *botLink) Listed() map[string]bool { return b.listed }

// Mail returns the mail of a botLink.
func (b *botLink) Mail() chan Mail { return b.mail }

// Order returns the order of a botLink.
func (b *botLink) Order() standing { return b.order }

// Party returns the party of a botLink.
//
// party is the party slot: the latest lead or join of the panel, the
// zero Command for none (docs/parties/orders.md). leaders are the
// leaders every join of this run named (slotAnswer), listed the
// members every lead of this run listed (oust).
func (b *botLink) Party() Command { return b.party }

// PartyLeft returns the partyLeft of a botLink.
//
// partyLeft is why the brain last cleared the slot itself
// (Status.PartyLeft), "" while a slot is set or after an unparty.
func (b *botLink) PartyLeft() string { return b.partyLeft }

// WorkshopHold returns the workshopHold of a botLink.
//
// workshopHold is until when the workshop's craft breaker holds its
// craft step (tripWorkshopCraft): the next session's brain resumes it.
func (b *botLink) WorkshopHold() time.Time { return b.workshopHold }

// SetCrafter sets the crafter of a botLink.
func (b *botLink) SetCrafter(val craftEnded) { b.crafter = val }

// SetDuels sets the duels of a botLink.
func (b *botLink) SetDuels(val DuelTally) { b.duels = val }

// SetLeaders sets the leaders of a botLink.
func (b *botLink) SetLeaders(val map[string]bool) { b.leaders = val }

// SetListed sets the listed of a botLink.
func (b *botLink) SetListed(val map[string]bool) { b.listed = val }

// SetOrder sets the order of a botLink.
func (b *botLink) SetOrder(val standing) { b.order = val }

// SetParty sets the party of a botLink.
func (b *botLink) SetParty(val Command) { b.party = val }

// SetPartyLeft sets the partyLeft of a botLink.
func (b *botLink) SetPartyLeft(val string) { b.partyLeft = val }

// SetWorkshopHold sets the workshopHold of a botLink.
func (b *botLink) SetWorkshopHold(val time.Time) { b.workshopHold = val }

// line

// First returns the first of a line.
func (l line) First() int32 { return l.first }

// Second returns the second of a line.
func (l line) Second() int32 { return l.second }

// marketWant

// Owner returns the owner of a marketWant.
func (m marketWant) Owner() int32 { return m.owner }

// motion

// To returns the to of a motion.
func (m motion) To() Point { return m.to }

// multisellList

// ID returns the id of a multisellList.
func (m multisellList) ID() int32 { return m.id }

// Name returns the name of a multisellList.
//
// name is the list's file name without ".xml", what the bypass
// "multisell <name>" sends, and id its wire id
// (botwire.MultiSellListID), what MultiSellList carries and
// MultiSellChoose sends back.
func (m multisellList) Name() string { return m.name }

// Reach returns the reach of a multisellList.
//
// reach are the spawned NPCs whose dialog opens it, by NPC id.
func (m multisellList) Reach() []MultisellReach { return m.reach }

// Rows returns the rows of a multisellList.
//
// rows are its exchange rows in file order.
func (m multisellList) Rows() []datapack.MultisellRow { return m.rows }

// statusBoard

// At returns the at of a statusBoard.
//
// at is the brain's last publication, owned by the writer.
func (s *statusBoard) At() time.Time { return s.at }

// SetAt sets the at of a statusBoard.
func (s *statusBoard) SetAt(val time.Time) { s.at = val }

// valueScore

// R returns the r of a valueScore.
func (v valueScore) R() float64 { return v.r }

// Ref returns the ref of a valueScore.
func (v valueScore) Ref() int32 { return v.ref }

// V returns the v of a valueScore.
func (v valueScore) V() float64 { return v.v }

// W returns the w of a valueScore.
func (v valueScore) W() float64 { return v.w }

// wantTotal

// RoomLess is Room with less of the want's units left out of its bound.
func (w *wantTotal) RoomLess(bot, less int32) bool {
	c := *w
	c.units -= less
	return c.Room(bot)
}

// Found returns the found of a wantTotal.
func (w *wantTotal) Found() []int32 { return w.found }

// Over returns the over of a wantTotal.
func (w *wantTotal) Over() int32 { return w.over }

// Price returns the price of a wantTotal.
func (w *wantTotal) Price() int64 { return w.price }

// Worn

// Body returns the piece a Worn holds in the body slot, the zero Item for none.
func (w *Worn) Body() Item { return w[slotBody] }

// PutEquipped sets the slot of it to it when it is equipped, fits a gear
// slot, and no equipped piece of a lower object id holds that slot: a Worn
// filled with a bag's items in any order holds the first equipped piece of
// each slot by object id, as the model sees it (no score picks the earring
// or ring).
func (w *Worn) PutEquipped(it Item) {
	if !it.Equipped {
		return
	}
	if s := slotOf(it.BodySlot); s != slotNone && (w[s].ObjectID == 0 || it.ObjectID < w[s].ObjectID) {
		w[s] = it
	}
}

// Shield returns the piece a Worn holds in the shield slot, the zero Item for none.
func (w *Worn) Shield() Item { return w[slotShield] }

// Weapon returns the piece a Worn holds in the weapon slot, the zero Item for none.
func (w *Worn) Weapon() Item { return w[slotWeapon] }
