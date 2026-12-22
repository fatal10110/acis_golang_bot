package loot

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// What the ground-pile line is bound by. The line only reports: it changes
// nothing the bot picks up (#1391).
const (
	// groundLogOver is the count of items in sight above which a bot logs what
	// they are: well over what a bot sees in a busy town, far under the piles a
	// region holds after a long run (16000 items, #1391).
	groundLogOver = 500
	// groundLogEvery is the least time between two lines of one bot, across its
	// sessions, so a bot that stays by a pile writes six lines an hour at most.
	groundLogEvery = 10 * time.Minute
	// groundLogTop is how many templates the line names.
	groundLogTop = 5
)

// GroundLog writes the ground-pile line at the decision at now when more than
// groundLogOver items are in sight and groundLogEvery has passed since the last
// one. It runs on the brain's goroutine once a decision, never per item event;
// under the threshold or inside the spacing it costs two comparisons, and above
// it one pass over the pile once the spacing is up. The Bot keeps the time
// (botLink.groundLogged) like the workshop's hold, so a bot that reconnects into
// the pile does not log it again inside the spacing; without a link the spacing
// is the brain's own. Off: nothing.
func (l *Loot) GroundLog(now time.Time) {
	if l == nil {
		return
	}
	if len(l.w.Ground) <= groundLogOver || !l.piled.IsZero() && now.Sub(l.piled) < groundLogEvery {
		return
	}
	l.piled = now
	if lk := l.cfg.Link(); lk != nil {
		lk.SetGroundLogged(now)
	}
	p := tallyGround(l.w.Ground, l.wearable)
	at := l.w.Self.Position(now)
	l.log.Info("ground pile in sight", "items", p.items, "adena", p.adena, "equippable", p.equippable,
		"other", p.other, "top", p.topList(groundLogTop), "at", fmt.Sprintf("%d,%d,%d", at.X, at.Y, at.Z))
}

// wearable reports whether template id is a piece a bot may wear: the travel
// map's gear table knows it.
func (l *Loot) wearable(id int32) bool {
	if t := l.cfg.Travel; t != nil {
		_, ok := t.Gear()[id]
		return ok
	}
	return false
}

// groundPile is what the items in sight are made of. Every figure counts ground
// items (objects), not the stack sizes of the items: a pile of adena is one
// item, however many adena it holds.
type groundPile struct {
	items int
	// adena are the items of the adena template, equippable the ones wearable
	// by a bot (wearable), other the rest; the three add up to items.
	adena, equippable, other int
	// byTemplate is the count of items of each template.
	byTemplate map[int32]int
}

// tallyGround counts the items of ground by template and by what they are.
// wearable says whether a template is a piece a bot may wear.
func tallyGround(ground map[int32]botclient.GroundItem, wearable func(template int32) bool) groundPile {
	p := groundPile{items: len(ground), byTemplate: make(map[int32]int)}
	for _, it := range ground {
		p.byTemplate[it.TemplateID]++
	}
	for tpl, n := range p.byTemplate {
		switch {
		case tpl == adenaID:
			p.adena += n
		case wearable(tpl):
			p.equippable += n
		default:
			p.other += n
		}
	}
	return p
}

// topList is the n templates with the most items, "template:count" each, the
// biggest first and the lower template id first among equal counts, so the
// line does not depend on the map's order.
func (p groundPile) topList(n int) string {
	type tc struct {
		tpl int32
		n   int
	}
	all := make([]tc, 0, len(p.byTemplate))
	for tpl, c := range p.byTemplate {
		all = append(all, tc{tpl, c})
	}
	slices.SortFunc(all, func(a, b tc) int { return cmp.Or(cmp.Compare(b.n, a.n), cmp.Compare(a.tpl, b.tpl)) })
	var sb strings.Builder
	for i, e := range all[:min(n, len(all))] {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, "%d:%d", e.tpl, e.n)
	}
	return sb.String()
}
