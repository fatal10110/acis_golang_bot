package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/classchange"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
)

// The class change's entry (docs/new-brain.md section 1): rule "classchange"
// (a row of the play table the karma filter skips), the handler of the master's
// page, the sent hook of the clicks and links, and the visit as a named town
// errand of the kernel's list. It emits the derived event facts.ClassChanged
// when the class changed under its visit, which the trainer takes. The hook it
// reads, the olympiad's nobleDue, is set by that feature in its own wire
// (peek[*classchange.ClassChange](b, "classchange").Hooks().NobleDue); a nil one
// is the olympiad off and no noblesse is asked.
func init() {
	register(featureEntry{place: "classchange", feature: botclient.FeatureClassChange, tags: []string{"classchange"}, wire: wireClassChange})
}

func wireClassChange(b *Brain) {
	or := peek[*orders.Orders](b, "orders")
	c := valueOf(b, "classchange", func() *classchange.ClassChange {
		return classchange.New(classchange.Deps{
			World: b.world, Persona: &b.cfg.Persona, Build: func() facts.Build { return b.built },
			Visitor: errand.NewVisitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics),
			Changed:  func(now time.Time) { b.emit(facts.ClassChanged{}, now) },
			Log:      b.log,
		})
	})
	b.addErrand(c.Errand())
	b.supplyRule(botclient.FeatureClassChange, "classchange", rule{run: c.Rule})
	handleKind(b, "classPage", func(e botclient.NpcHtmlMessage, now time.Time) { c.Page(e, now) })
	b.supplySent("classSent", []botclient.ActionKind{botclient.ActSelect, botclient.ActTalk, botclient.ActBypass}, c.Sent)
}
