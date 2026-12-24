package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/classchange"
	"github.com/fatal10110/acis_golang_bot/internal/brain/combat"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/olympiad"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/pvp"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shots"
)

// The Olympiad's entry (docs/new-brain.md sections 1 and 5; docs/new-brain/
// olympiad.md): the rows "olympiad", "olympiad wait" and "olympiad entry" of the
// play table, the handler of the manager's page ("olympiadPage"), the sent hook of
// its clicks and links ("olympiadSent") and the match state's events as a wake
// source of pvp's world model. It holds no errand of the kernel's list: the
// present brain counts the visit in none, and the status shows it through the last
// rule.
//
// It sets what the packages below read of it: combat's InOlympiad and OlympiadFoe,
// pvp's InOlympiad and OlympiadFoe (the fight rule's rule 0) and the class
// change's NobleDue (whole of the present nobleDue, read with NobleAsked). It tells
// the shots of the ones the stadium's strip turned off (Shots.Disabled).
func init() {
	register(featureEntry{place: "olympiad", feature: botclient.FeatureOlympiad, tags: []string{"olympiad"}, wire: wireOlympiad})
}

func wireOlympiad(b *Brain) {
	or := peek[*orders.Orders](b, "orders")
	p := peek[*pvp.Pvp](b, "pvp")
	o := valueOf(b, "olympiad", func() *olympiad.Olympiad {
		return olympiad.New(olympiad.Deps{
			World: b.world, Persona: &b.cfg.Persona,
			Visitor: b.visitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics),
			Combat:   peek[*combat.Combat](b, "combat"), Pvp: p,
			ClassChange: peek[*classchange.ClassChange](b, "classchange"), Shots: peek[*shots.Shots](b, "shots"),
			Stand: b.sitStand(), Log: b.log,
		})
	})
	b.supplyRule(botclient.FeatureOlympiad, "olympiad", rule{run: o.Rule})
	b.supplyRule(botclient.FeatureOlympiad, "olympiad wait", rule{run: o.WaitRule})
	b.supplyRule(botclient.FeatureOlympiad, "olympiad entry", rule{run: o.EntryRule})
	handleKind(b, "olympiadPage", func(e botclient.NpcHtmlMessage, now time.Time) { o.Page(e, now) })
	b.supplySent("olympiadSent", []botclient.ActionKind{botclient.ActSelect, botclient.ActTalk, botclient.ActBypass}, o.Sent)
	if h := peek[*combat.Combat](b, "combat").Hooks(); h != nil {
		h.InOlympiad, h.OlympiadFoe = o.InOlympiad, o.OlympiadFoe
	}
	if h := p.Hooks(); h != nil {
		h.InOlympiad, h.OlympiadFoe = o.InOlympiad, o.OlympiadFoe
	}
	p.AddWake(o.Wake)
	if h := peek[*classchange.ClassChange](b, "classchange").Hooks(); h != nil {
		h.NobleDue = o.NobleDue
	}
}
