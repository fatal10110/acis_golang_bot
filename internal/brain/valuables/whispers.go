package valuables

import (
	"slices"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/chat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/view"
)

// whisperWait is a whisper waiting for its reply, composed when it goes out.
type whisperWait struct {
	to   int32
	name string
	text string
	at   time.Time
	// wake brings a decision forward to at until one runs there, as the canned reply's alarm.
	wake bool
}

// whisperOut is the reply Whisper decided and its effect on the deal it answers, applied once it is
// sent (WhisperSent). to is 0 for none, deal's partner 0 for a reply that sets no price.
type whisperOut struct {
	to    int32
	deal  botclient.WhisperDeal
	price int64
	// counter is set when the reply used a counter, agreed when it agreed to price.
	counter, agreed bool
}

// queue is the responder's queue, owned by the brain goroutine: one reply per partner, any number
// of partners, ended with the session.
type queue struct {
	waits []whisperWait
}

// put queues w, replacing the partner's waiting reply.
func (q *queue) put(w whisperWait) {
	for i := range q.waits {
		if q.waits[i].to == w.to {
			q.waits[i] = w
			return
		}
	}
	q.waits = append(q.waits, w)
}

// drop removes the partner's waiting reply.
func (q *queue) drop(partner int32) {
	q.waits = slices.DeleteFunc(q.waits, func(w whisperWait) bool { return w.to == partner })
}

// due is the index of the earliest reply due at now, -1 for none.
func (q *queue) due(now time.Time) int {
	i := -1
	for j, w := range q.waits {
		if !now.Before(w.at) && (i < 0 || w.at.Before(q.waits[i].at)) {
			i = j
		}
	}
	return i
}

// wakeAt is the earliest reply a decision is brought forward to.
func (q *queue) wakeAt() (time.Time, bool) {
	var t time.Time
	for _, w := range q.waits {
		if w.wake && (t.IsZero() || w.at.Before(t)) {
			t = w.at
		}
	}
	return t, !t.IsZero()
}

// spendWake clears the wake of every reply due at now.
func (q *queue) spendWake(now time.Time) {
	for i := range q.waits {
		if !now.Before(q.waits[i].at) {
			q.waits[i].wake = false
		}
	}
}

// Due is when the earliest reply that brings a decision forward is due: the kernel's wake source.
// Off: none.
func (v *Valuables) Due() (time.Time, bool) {
	if v == nil {
		return time.Time{}, false
	}
	return v.queue.wakeAt()
}

// Spend clears the wake of every reply due at now.
func (v *Valuables) Spend(now time.Time) {
	if v != nil {
		v.queue.spendWake(now)
	}
}

// answering reports whether now lies within AnswerAfter of the latest round's end
// (docs/valuables/whispers.md "After a round").
func (v *Valuables) answering(now time.Time) bool {
	ended := v.d.Book.Talk().Ended()
	return !ended.IsZero() && now.Sub(ended) < v.policy().AnswerAfter
}

// delay is a uniform delay in the chat policy's DelayMin-DelayMax.
func (v *Valuables) delay() time.Duration {
	if v.d.Rand == nil {
		return v.d.Persona.Chat.DelayMin
	}
	return view.ChatDelay(v.d.Rand, v.d.Persona)
}

// Heard takes a whisper that is no command for the valuables responder and reports whether it did
// (orders' Hooks.WhisperHeard): every one while a round is open, and within AnswerAfter of its end
// one naming a held entry or asking a price; the canned reply (chat's Heard) gets the others. It
// queues the reply the chat delay later, none to a marked name or past the round's caps. Off:
// false.
func (v *Valuables) Heard(e botclient.CreatureSay, now time.Time) bool {
	if !v.armed() {
		return false
	}
	switch {
	case v.d.Book.Round().Open():
	case v.answering(now):
		named, _ := v.travel().WhisperNames(e.Text, v.whisperKeys(true))
		if len(named) == 0 && !botclient.AskingPrice(e.Text) {
			return false
		}
	default:
		return false
	}
	if e.Name == "" || v.d.Cfg.Markers().Marks(e.Name) || !v.d.Book.Talk().Allows(e.ObjectID, *v.policy()) {
		return true
	}
	v.queue.put(whisperWait{to: e.ObjectID, name: e.Name, text: e.Text, at: now.Add(v.delay()), wake: true})
	return true
}

// Whisper decides the earliest due responder reply at now, composed now, and drops the ones with
// nothing to say: past the caps, past AnswerAfter, no entry to name. A canned reply due earlier
// (canned, zero for none) goes first (chat's responder). Off: none.
func (v *Valuables) Whisper(now, canned time.Time) (Action, bool) {
	if v == nil {
		return Action{}, false
	}
	v.out = whisperOut{}
	if !v.on() {
		return Action{}, false
	}
	for {
		i := v.queue.due(now)
		if i < 0 || !canned.IsZero() && canned.Before(v.queue.waits[i].at) {
			return Action{}, false
		}
		w := v.queue.waits[i]
		text, out, ok := v.compose(w, now)
		if !ok {
			v.queue.drop(w.to)
			continue
		}
		out.to = w.to
		v.out = out
		return chat.Reply(w.name, text), true
	}
}

// WhisperSent counts the reply the last Whisper wrote once sent, frees its partner's slot and moves
// its deal, and reports whether the reply was the responder's (chat's responder); the canned reply
// is the chat's own. Off: false.
func (v *Valuables) WhisperSent(now time.Time) bool {
	if !v.on() || v.out.to == 0 {
		return false
	}
	o := v.out
	t := v.d.Book.Talk()
	v.queue.drop(o.to)
	v.out = whisperOut{}
	t.SetReplies(t.Replies() + 1)
	v.d.Metrics.ValuablesReply()
	to := t.To()
	if to == nil {
		to = make(map[int32]int)
		t.SetTo(to)
	}
	to[o.to]++
	if o.deal.Partner() == 0 {
		return true
	}
	deals := t.Deals()
	if deals == nil {
		deals = make(map[botclient.WhisperDeal]botclient.WhisperPrice)
		t.SetDeals(deals)
	}
	d := deals[o.deal]
	counters, agreed := d.Counters(), d.Agreed()
	if o.counter {
		counters++
	}
	switch {
	case o.agreed:
		agreed = true
	case o.counter:
		agreed = false
	}
	deals[o.deal] = botclient.NewWhisperPrice(o.price, counters, agreed)
	return true
}

// compose is the reply to w at now: in a round the haggle's, within AnswerAfter the after-round
// one; false when there is none to send.
func (v *Valuables) compose(w whisperWait, now time.Time) (string, whisperOut, bool) {
	if !v.d.Book.Talk().Allows(w.to, *v.policy()) {
		return "", whisperOut{}, false
	}
	var text string
	var out whisperOut
	switch {
	case v.d.Book.Round().Open():
		text, out = v.roundReply(w)
	case v.answering(now):
		text = v.afterReply(w)
	}
	if text == "" {
		return "", whisperOut{}, false
	}
	return botclient.SafeLead(text), out, true
}

// deal is where partner's haggle over k stands: the current price (the entry's ask until countered)
// and the counters used.
func (v *Valuables) deal(partner int32, k Key) botclient.WhisperPrice {
	if d, ok := v.d.Book.Talk().Deals()[botclient.NewWhisperDeal(partner, k)]; ok {
		return d
	}
	return botclient.NewWhisperPrice(v.d.Book.Entry(k).Ask(), 0, false)
}

// roundReply is the reply to w in a round (docs/valuables/whispers.md "Replies in a round") and its
// effect on the deal it answers.
func (v *Valuables) roundReply(w whisperWait) (string, whisperOut) {
	keys := v.whisperKeys(false)
	if len(keys) == 0 {
		return "", whisperOut{}
	}
	m, p := v.travel(), v.policy()
	named, rest := m.WhisperNames(w.text, keys)
	if len(named) > 1 {
		return v.listReply(w.to, named, false, ", which?"), whisperOut{}
	}
	if offer, ok := botclient.LinePrice(rest); ok {
		k := keys[0]
		if len(named) == 1 {
			k = named[0]
		}
		d, floor := v.deal(w.to, k), v.floor(k)
		dl := botclient.NewWhisperDeal(w.to, k)
		if 2*offer >= floor {
			switch {
			case offer >= d.Current():
				return "ok " + botclient.PriceText(d.Current()) + ", trade me", whisperOut{deal: dl, price: d.Current(), agreed: true}
			case d.Counters() < p.Counters:
				c := min(d.Current(), botclient.CeilDiv(max(floor, (offer+d.Current())/2), 1000)*1000)
				return botclient.PriceText(c) + " lowest", whisperOut{deal: dl, price: c, counter: true}
			case offer >= floor:
				return "ok " + botclient.PriceText(offer) + ", trade me", whisperOut{deal: dl, price: offer, agreed: true}
			default:
				return "sorry, no", whisperOut{}
			}
		}
		if len(named) == 1 {
			return m.ItemLabel(k, 1, d.Current()) + ", trade me", whisperOut{deal: dl, price: d.Current()}
		}
		return m.ItemLabel(k, 1, d.Current()) + ", trade me", whisperOut{}
	}
	if len(named) == 1 {
		// The named entry's deal, for the trade's goods (Goods).
		d := v.deal(w.to, named[0])
		return m.ItemLabel(named[0], 1, d.Current()) + ", trade me", whisperOut{deal: botclient.NewWhisperDeal(w.to, named[0]), price: d.Current()}
	}
	return v.listReply(w.to, keys, false, ", trade me"), whisperOut{}
}

// afterReply is the reply to w within AnswerAfter of a round's end (docs/valuables/whispers.md
// "After a round"): no offer, no trade. A released entry listed in the open store gets its store
// price; any other named entry "not now". A price question naming none lists the entries not
// released, which a later round offers.
func (v *Valuables) afterReply(w whisperWait) string {
	keys := v.whisperKeys(true)
	if len(keys) == 0 {
		return ""
	}
	m := v.travel()
	if named, _ := m.WhisperNames(w.text, keys); len(named) == 1 {
		if price, ok := v.storeListed(named[0]); ok {
			return m.ItemName(named[0]) + " in my store " + botclient.PriceText(price)
		}
		return m.ItemName(named[0]) + " not now, wts again soon"
	}
	keys = slices.DeleteFunc(keys, v.d.Book.Released)
	if len(keys) == 0 {
		return ""
	}
	return v.listReply(w.to, keys, true, " again soon")
}

func (v *Valuables) storeListed(k Key) (int64, bool) {
	if f := v.hooks.StoreListed; f != nil {
		return f(k)
	}
	return 0, false
}

// listReply is "WTS " and the labels of keys that fit, whole and in order, then tail: carried units
// at the partner's current price in a round, held units at the ask after it. A first label too long
// alone is cut by the chat line's clip.
func (v *Valuables) listReply(partner int32, keys []Key, after bool, tail string) string {
	labels := make([]string, len(keys))
	for i, k := range keys {
		e := v.d.Book.Entry(k)
		if after {
			labels[i] = v.travel().ItemLabel(k, e.Carried()+e.Stored(), e.Ask())
		} else {
			labels[i] = v.travel().ItemLabel(k, e.Carried(), v.deal(partner, k).Current())
		}
	}
	text, n := botclient.ListText(botclient.AdHead, tail, labels)
	if n == 0 {
		return botclient.ClipChat(botclient.AdHead + labels[0] + tail)
	}
	return text
}

// whisperKeys are the entries a whisper may name, by score highest first: those not released
// carried in a round, every one carried or stored after it (held), released or not.
func (v *Valuables) whisperKeys(held bool) []Key {
	if !held {
		return v.adEntries()
	}
	return v.byScore(func(e *botclient.ValuableEntry) bool { return e.Carried() > 0 || e.Stored() > 0 })
}
