package brain

import (
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/errand"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/brain/orders"
	"github.com/fatal10110/acis_golang_bot/internal/brain/shop"
	"github.com/fatal10110/acis_golang_bot/internal/brain/spots"
	"github.com/fatal10110/acis_golang_bot/internal/brain/training"
	"github.com/fatal10110/acis_golang_bot/internal/brain/trip"
)

// The trainer's entry (docs/new-brain.md section 1 and section 5): rule "train" (a
// row of the play table the karma filter skips), the handler "train" of the
// trainer's page and the skill lists, the handler "trainWarp" of the bot's own
// warp (the gatekeeper hop lands on it), the handlers of the two derived events it
// takes (booksBought: the shop's spellbook arrived; trainClassChanged: the class
// change's end), the sent hook "trainSent" of the clicks, links and skill
// requests, and the visit as a named town errand of the kernel's list. It tells
// the shop which spellbooks a skill needs (Shop.WantBook).
//
// It sets no hook of a package below it. The hook it reads, the party's Held (the
// party needs the bot elsewhere), is set by that feature in its own wire
// (peek[*training.Training](b, "training").Hooks().Held); a nil one is the party
// off and the answer false.
func init() {
	register(featureEntry{place: "training", feature: botclient.FeatureTraining, tags: []string{"training"}, wire: wireTraining})
}

func wireTraining(b *Brain) {
	or := peek[*orders.Orders](b, "orders")
	tr := peek[*trip.Trip](b, "trip")
	sp := peek[*spots.Spots](b, "spots")
	t := valueOf(b, "training", func() *training.Training {
		return training.New(training.Deps{
			World: b.world, Persona: &b.cfg.Persona, Cfg: &b.cfg, Build: func() facts.Build { return b.built },
			Visitor: errand.NewVisitor(errand.Config{
				World: b.world, Walker: b.walker(), Cfg: &b.cfg, Stand: b.sitStand().Action,
				AppearedAt: func() time.Time { return b.appearedAt },
				Following:  func() bool { return or.Following() != 0 },
			}),
			Recorder: errand.NewRecorder(b.world, b.log, b.metrics), Walker: b.walker(),
			Trip: tr, Spots: sp, Shop: peek[*shop.Shop](b, "shop"),
			Following: func() bool { return or.Following() != 0 }, Log: b.log,
		})
	})
	b.addErrand(t.Errand())
	b.supplyRule(botclient.FeatureTraining, "train", rule{run: t.Rule})
	b.handle("train", func(ev any, now time.Time) { t.Event(ev.(botclient.Event), now) },
		botclient.NpcHtmlMessage{}, botclient.AcquireSkillList{}, botclient.AcquireSkillInfo{}, botclient.AcquireSkillDone{})
	// The gatekeeper flag is set before this runs (it is read before tripWarp
	// ends the trip): a teleport the trip asked lands the hop.
	handleKind(b, "trainWarp", func(e facts.OwnWarp, _ time.Time) {
		if !e.Fast {
			t.Teleported(b.rec.Gatekeeper)
		}
	})
	handleKind(b, "booksBought", func(facts.BookBought, time.Time) { t.BooksBought() })
	handleKind(b, "trainClassChanged", func(facts.ClassChanged, time.Time) { t.ClassChanged() })
	b.supplySent("trainSent", []botclient.ActionKind{
		botclient.ActSelect, botclient.ActTalk, botclient.ActBypass, botclient.ActSkillInfo, botclient.ActLearnSkill,
	}, t.Sent)
}
