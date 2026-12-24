package crafting

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/craftplan"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// chatMaxText is the longest line the server takes, in UTF-16 units: it drops a longer one
// whole (handler/chat/chat.go MaxTextLength, Admit). A second copy of botclient's.
const chatMaxText = 100

// HeardClan takes a clan chat line at now (orders' Hooks.HeardClan): only a craft order,
// only by a crafter, and only by the first crafter of the clan to hear it (CraftBoard.Heard),
// so a line answers once. Off: nothing.
func (c *Crafting) HeardClan(e botclient.CreatureSay, now time.Time) {
	if !c.plays() {
		return
	}
	t, ok := botclient.ParseTell(e.ObjectID, e.Name, e.Text)
	if !ok || t.Cmd().Kind() != botclient.WhisperCraft || !c.d.Cfg.CraftBoard.Heard(c.d.World.Clan.ID, e.Name, e.Text, now) {
		return
	}
	t.SetClan(true)
	c.HeardCraft(t, now)
}

// HeardCraft routes a craft order at now (orders' Hooks.HeardCraft): none unless the bot
// crafts in a clan; the clan leader's is taken at once (D20), anyone else's goes to the
// authority, which grants a GM's (D3). The leader reaches no other command. Off: nothing.
func (c *Crafting) HeardCraft(t botclient.Tell, now time.Time) {
	if !c.plays() || c.d.World.Clan.ID == 0 {
		return
	}
	if l := c.d.World.Clan.Leader; l != "" && t.Name() == l {
		c.order(t, botclient.OrderByLeader, now)
		return
	}
	if c.d.Ask != nil {
		c.d.Ask(t, now)
	}
}

// CraftOrder places the craft order t of a GM the authority granted (orders'
// Hooks.CraftOrder) on the board and answers it. Off: nothing.
func (c *Crafting) CraftOrder(t botclient.Tell, now time.Time) {
	c.order(t, botclient.OrderByGM, now)
}

// order places the craft order t of the clan leader or a GM (by) on the board and answers
// it once, at now.
func (c *Crafting) order(t botclient.Tell, by botclient.OrderSource, now time.Time) {
	if !c.plays() || c.d.World.Clan.ID == 0 {
		return
	}
	cmd := t.Cmd()
	c.answerOrder(t, c.placeOrder(cmd.Item(), cmd.Count(), by, t.Name(), now), now)
	if c.d.React != nil {
		c.d.React(now)
	}
}

// placeOrder posts the craft order of count of the item named item by name (by) for the
// clan when a crafter of the clan can make it, and returns the answer: the plan, or why not
// (an unknown item, the recipe out of the book, Create Item too low, materials missing, too
// many orders open). The bot judges the materials from what it knows: the last warehouse
// list and what it carries; it opens no warehouse to answer.
func (c *Crafting) placeOrder(item string, count int64, by botclient.OrderSource, name string, now time.Time) string {
	m := c.d.Cfg.Travel
	switch {
	case item == "":
		return "say: craft <item> [count]"
	case count <= 0:
		return fmt.Sprintf("count 1 to %d", botclient.CraftMaxCount)
	}
	product, ok := m.Products()[strings.ToLower(item)]
	if !ok {
		return "no recipe makes " + item
	}
	label := m.ItemNames()[product]
	crafter, ok := c.orderCrafter(product)
	if !ok {
		return c.cannotMake(product, label)
	}
	made, judged := count, false
	if crafter == "" {
		made, judged = c.orderCovers(product, count, now)
		if judged && made <= 0 {
			return "materials missing for " + label
		}
	}
	if _, ok := c.d.Cfg.CraftBoard.PostCommand(c.d.World.Clan.ID, by, name, product, count); !ok {
		return "too many orders open"
	}
	switch {
	case crafter != "":
		return fmt.Sprintf("queued %d %s for %s", count, label, crafter)
	case made >= count:
		return fmt.Sprintf("crafting %d %s", count, label)
	case !judged:
		return fmt.Sprintf("queued %d %s, warehouse not checked yet", count, label)
	}
	return fmt.Sprintf("crafting %d of %d %s, materials missing for the rest", made, count, label)
}

// orderCrafter is who of the clan can make product: "" for the bot, else the name of
// another crafter whose published book holds a recipe for it; false for none.
func (c *Crafting) orderCrafter(product int32) (string, bool) {
	if c.canMake(product) {
		return "", true
	}
	recipes := c.d.Cfg.Travel.Recipes()
	for _, e := range c.d.Cfg.CraftBoard.Crafters(c.d.World.Clan.ID) {
		if e.Bot == c.d.World.Self.ObjectID {
			continue
		}
		for _, id := range e.Recipes {
			if r, ok := recipes[id]; ok && r.Product.ItemID == product {
				return e.Name, true
			}
		}
	}
	return "", false
}

// cannotMake is why the bot cannot make product, named label, with no recipe for it in its
// book: its craft level is under the lowest recipe's, or the recipe is not in the book.
func (c *Crafting) cannotMake(product int32, label string) string {
	var low *datapack.Recipe
	for _, r := range c.d.Cfg.Travel.Recipes() {
		if r.Product.ItemID == product && (low == nil || r.Level < low.Level || r.Level == low.Level && r.ID < low.ID) {
			low = &r
		}
	}
	if low != nil {
		skill, what := skillCreateItem, "Create Item"
		if !low.Dwarven {
			skill, what = skillCommonCraft, "Common Craft"
		}
		if c.d.World.Skills[skill].Level < low.Level {
			return fmt.Sprintf("my %s is too low for %s (needs %d)", what, label, low.Level)
		}
	}
	return "no recipe for " + label + " in my book"
}

// orderCovers is how many of count units of product a plan of the order alone makes from
// the bot's stock and, once it knows one, the last warehouse list; judged reports the list
// was known.
func (c *Crafting) orderCovers(product int32, count int64, now time.Time) (made int64, judged bool) {
	known := c.clan().Known
	in := c.input(nil, known, now)
	in.Orders = []craftplan.Order{{Product: product, Count: count}}
	cfg := c.d.Persona.Crafter.Plan
	cfg.MaxChains = 0
	for _, ch := range craftplan.Build(in, cfg).Chains {
		if ch.Order == 0 {
			made += ch.Count
		}
	}
	return min(made, count), known
}

// answerOrder queues text as the one answer to the craft order t, on the channel it came by:
// a whisper back, or a clan chat line. It joins the queue of craft order lines (rule
// "announce"), so answers to orders inside one chat gap go out in turn and never replace a
// command's reply. None to a name with the bot marker, none with CraftCommandCap lines
// queued, none past the ChatPolicy's Total; the answer counts in it. It is no reply to a
// whisper, so PerSender does not hold it back.
func (c *Crafting) answerOrder(t botclient.Tell, text string, now time.Time) {
	if text == "" || c.d.Cfg.Markers().Marks(t.Name()) || !c.lineOK(now) {
		return
	}
	text = clipChat(text)
	payload := botwire.EncodeSay2(text, botclient.ChatClan)
	if !t.Clan() {
		payload = botwire.EncodeSay2Tell(t.Name(), text)
	}
	var a Action
	a.SetKind(botclient.ActAnswer)
	a.SetPayload(payload)
	c.announce = append(c.announce, a)
}

// announceOrder queues the one clan chat line that says GM order o was delivered at now:
// none for a name with the bot marker, none past the ChatPolicy's Total, in which it counts.
func (c *Crafting) announceOrder(o botclient.CraftOrder, now time.Time) {
	if o.By != botclient.OrderByGM || o.Count <= 0 || c.d.Cfg.Markers().Marks(o.Member) || !c.lineOK(now) {
		return
	}
	label := c.d.Cfg.Travel.ItemNames()[o.Product]
	if label == "" {
		label = fmt.Sprintf("item %d", o.Product)
	}
	text := clipChat(fmt.Sprintf("crafted %d %s for %s, in the clan warehouse", o.Count, label, o.Member))
	var a Action
	a.SetKind(botclient.ActAnnounce)
	a.SetPayload(botwire.EncodeSay2(text, botclient.ChatClan))
	c.announce = append(c.announce, a)
}

// lineOK reports whether a line may be queued at now and counts it in the ChatPolicy's
// Total: the queue holds fewer than CraftCommandCap lines and the Total is not reached.
func (c *Crafting) lineOK(now time.Time) bool {
	p, log := &c.d.Persona.Chat, c.d.Cfg.Chat()
	if len(c.announce) >= botclient.CraftCommandCap || log == nil || log.Full(now, p) {
		return false
	}
	log.Count(now, p)
	return true
}

// Announce is rule "announce": it says the first queued craft order line (an order's
// answer, or a finished GM order's clan chat line) once the chat gate lets it go (clan chat
// and whispers have no server flood gate), and passes until then. Off: no match.
func (c *Crafting) Announce(now time.Time) (Action, bool) {
	if !c.on() || len(c.announce) == 0 || c.d.Allow == nil || !c.d.Allow(c.announce[0], now) {
		return Action{}, false
	}
	return c.announce[0], true
}

// AnnounceSent takes the head of the queue off once its frame is out (the kernel's send
// hook "announceSent", for ActAnswer and ActAnnounce). Off: nothing.
func (c *Crafting) AnnounceSent(a Action, _ time.Time) {
	if c.on() && len(c.announce) > 0 && (a.Kind() == botclient.ActAnswer || a.Kind() == botclient.ActAnnounce) {
		c.announce = c.announce[1:]
	}
}

// clipChat cuts text to chatMaxText UTF-16 units, on a rune.
func clipChat(text string) string {
	n := 0
	for i, r := range text {
		if n += max(utf16.RuneLen(r), 1); n > chatMaxText {
			return text[:i]
		}
	}
	return text
}

// cancelUnplanned drops the leader and GM orders the cycle claimed that its plan, from a
// fresh warehouse list and not cut short, cannot start: the pool holds none of their
// materials, and an open order would bring a check back each time its claim lapses.
func (c *Crafting) cancelUnplanned() {
	y := &c.c
	for i, o := range y.orders {
		if o.By == botclient.OrderByMember || slices.ContainsFunc(y.plan.Chains, func(ch craftplan.Chain) bool { return ch.Order == i }) {
			continue
		}
		c.d.Cfg.CraftBoard.Cancel(c.d.World.Clan.ID, o.ID, c.d.World.Self.ObjectID)
	}
}
