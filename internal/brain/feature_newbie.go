package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/newbie"
)

// The Newbie Guide's entry (docs/new-brain.md section 1): rule "newbie" (a row
// of the play table the karma and stays filters skip), the handler of the guide's
// page and the sent hook of the clicks and the buff link, and the visit as an
// errand of the kernel's list (a counted one: the status does not name it). It
// sets no hook, as no package below reads it, and reads nothing above it.
func init() {
	register(featureEntry{place: "newbie", feature: botclient.FeatureNewbieGuide, tags: []string{"newbie"}, wire: wireNewbie})
}

func wireNewbie(b *Brain) {
	n := valueOf(b, "newbie", func() *newbie.Newbie {
		return newbie.New(newbie.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg,
			// No Following and no Party: the guide is picked by the package's
			// own loop, which has none of Pick's gates.
			Visitor: errand.NewVisitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics), Log: b.log,
		})
	})
	b.addErrand(n.Errand())
	b.supplyRule(botclient.FeatureNewbieGuide, "newbie", rule{run: n.Rule})
	handleKind(b, "newbiePage", func(e botclient.NpcHtmlMessage, now time.Time) { n.Page(e, now) })
	b.supplySent("newbieSent", []botclient.ActionKind{botclient.ActSelect, botclient.ActTalk, botclient.ActBypass}, n.Sent)
}
