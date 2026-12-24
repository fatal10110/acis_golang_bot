package botclient_test

// The recipe projects' specs (docs/new-brain.md section 2, package project):
// a bot that carries the scroll of a recipe worth making opens one project,
// replaces and abandons it, and the project outlives the session, seen from
// outside. The project is a Status field and a log record; its other effects
// are the other features' frames (the shop's sales, the warehouse's deposits).

import (
	"bytes"
	"log/slog"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain"
)

// The project specs' cast: the object ids of the scrolls and the weapon the
// bot wears, and the level of a bot a D sword is within the grade jump's
// window of.
const (
	projectScrollObj  int32 = 400
	projectScroll2Obj int32 = 401
	projectScroll3Obj int32 = 402
	projectSwordObj   int32 = 201
	projectFar        int32 = 10
	projectNear       int32 = 19
	projectRule             = "project"
)

// projectConfig is the default persona with the recipe project option on over
// ProjectGearTravel.
func projectConfig() botclient.BrainConfig {
	cfg := specConfig()
	cfg.Persona.Project = botclient.DefaultProjectPolicy()
	cfg.Travel = botclient.ProjectGearTravel()
	return cfg
}

// projectWorn is the Long Sword the bot wields, which the Falchion beats by a
// little.
func projectWorn() botclient.Item {
	return botclient.Item{ObjectID: projectSwordObj, TemplateID: botclient.ProjectLongSword, Count: 1, Equipped: true, BodySlot: botclient.RightHandSlot}
}

// projectFalchion is the Falchion the bot wields in the row it needs no upgrade.
var projectFalchion = botclient.Item{ObjectID: projectSwordObj, TemplateID: botclient.ProjectFalchion, Count: 1, Equipped: true, BodySlot: botclient.RightHandSlot}

// projectScrollItem is the scroll of template tmpl carried as obj.
func projectScrollItem(obj, tmpl int32) botclient.Item { return stack(obj, tmpl, 1) }

// projectBot enters a human fighter of level level wielding the Long Sword and
// carrying the scrolls given.
func projectBot(t *testing.T, cfg botclient.BrainConfig, level int32, scrolls ...int32) *spec {
	t.Helper()
	return projectBotWith(t, newSpec(t, cfg), level, projectWorn(), scrolls...)
}

// projectBotWith enters s wielding weapon.
func projectBotWith(t *testing.T, s *spec, level int32, weapon botclient.Item, scrolls ...int32) *spec {
	t.Helper()
	items := []botclient.Item{weapon}
	for i, tmpl := range scrolls {
		items = append(items, projectScrollItem(projectScrollObj+int32(i), tmpl))
	}
	s.enter(me(0, level, 0), botclient.ItemList{Items: items})
	return s
}

// projectOpen is the recipe of the bot's open project after it played for d:
// 0 for none.
func (s *spec) projectOpen(d time.Duration) int32 {
	s.t.Helper()
	s.framesFor(d)
	if p := s.d.Bot().Status().Project; p != nil {
		return p.Recipe
	}
	return 0
}

// Features: project.
//
// A carried scroll starts a project when its product beats what the bot wears,
// at its grade or in the grade jump's window, and before that when its chain
// leaves a margin over ProjectMinGain at reference prices; gear is preferred
// to a margin and the better piece to the worse; a piece the bot wears, a
// recipe it abandoned and the option off start none.
func TestSpecProjectStart(t *testing.T) {
	tests := []struct {
		name    string
		level   int32
		scrolls []int32
		worn    *botclient.Item
		edit    func(cfg *botclient.BrainConfig)
		want    int32
	}{
		{name: "a Falchion beats the Long Sword", level: projectFar, scrolls: []int32{botclient.ProjectFalchionScrl}, want: botclient.ProjectFalchionRcp},
		{name: "a D sword outside the jump window", level: projectFar, scrolls: []int32{botclient.ProjectArtisanScroll}},
		{name: "a D sword in the jump window", level: projectNear, scrolls: []int32{botclient.ProjectArtisanScroll}, want: botclient.ProjectArtisanRcp},
		{name: "no upgrade over the worn Falchion", level: projectFar, scrolls: []int32{botclient.ProjectFalchionScrl}, worn: &projectFalchion},
		{name: "a margin over ProjectMinGain", level: projectFar, scrolls: []int32{botclient.ProjectScroll}, want: botclient.ProjectRecipe},
		{name: "a gear piece before a margin", level: projectFar, scrolls: []int32{botclient.ProjectScroll, botclient.ProjectFalchionScrl}, want: botclient.ProjectFalchionRcp},
		{name: "the better gear piece", level: projectNear, scrolls: []int32{botclient.ProjectFalchionScrl, botclient.ProjectArtisanScroll}, want: botclient.ProjectArtisanRcp},
		{
			name: "a margin under ProjectMinGain", level: projectFar, scrolls: []int32{botclient.ProjectScroll},
			edit: func(cfg *botclient.BrainConfig) { cfg.Persona.Project.MinGain = 300000 },
		},
		{
			name: "option off", level: projectFar, scrolls: []int32{botclient.ProjectFalchionScrl},
			edit: func(cfg *botclient.BrainConfig) { cfg.Persona.Project.Enabled = false },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := projectConfig()
			if tt.edit != nil {
				tt.edit(&cfg)
			}
			weapon := projectWorn()
			if tt.worn != nil {
				weapon = *tt.worn
			}
			s := projectBotWith(t, newSpec(t, cfg), tt.level, weapon, tt.scrolls...)
			if got := s.projectOpen(5 * time.Second); got != tt.want {
				t.Fatalf("project recipe %d, want %d", got, tt.want)
			}
			if p := s.d.Bot().Status().Project; tt.want != 0 && p.Product != botclient.ProjectRecipeProduct(tt.want) {
				t.Fatalf("project %+v, want the recipe's product", p)
			}
		})
	}
}

// projectLog is the log records of a bot.
type projectLog struct{ buf *bytes.Buffer }

// has reports whether a record of msg was written whose text holds the
// fragment (an attribute such as why=max age).
func (l projectLog) has(msg, fragment string) bool {
	for _, line := range strings.Split(l.buf.String(), "\n") {
		if strings.Contains(line, `"msg":"`+msg+`"`) && strings.Contains(line, fragment) {
			return true
		}
	}
	return false
}

// projectLogged is a bot of cfg whose log is kept, and whose Bot keeps the
// open project p from an earlier session (nil for none). The new brain takes
// its logger from the configuration it is built with, which the driver gives
// the builder (newLogged).
func projectLogged(t *testing.T, cfg botclient.BrainConfig, p *botclient.Project) (*spec, projectLog) {
	t.Helper()
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewJSONHandler(buf, nil))
	keep := func(c *botclient.BotConfig) { c.Project = p }
	if onNewBrain(t) {
		return newSpecBuilt(t, cfg, func(w *botclient.World, q *botclient.Events, out botclient.Sender, clock botclient.Clock, cfg botclient.BrainConfig, _ func(botclient.Sender) botclient.Stepped) botclient.Stepped {
			cfg.SetLog(log)
			return brain.NewPartial(w, q, out, clock, cfg)
		}, keep), projectLog{buf}
	}
	return newSpecOf(t, cfg, botclient.LoggingBrain(log), keep), projectLog{buf}
}

// Features: project.
//
// A project is counted by play time: each decision adds the time since the
// one before. A bot that started one logs it, and the project is still there
// when the next session of the same bot carries the scroll: the Bot keeps it.
func TestSpecProjectPlayed(t *testing.T) {
	s, log := projectLogged(t, projectConfig(), nil)
	projectBotWith(t, s, projectFar, projectWorn(), botclient.ProjectFalchionScrl)
	if got := s.projectOpen(10 * time.Minute); got != botclient.ProjectFalchionRcp {
		t.Fatalf("project recipe %d, want the Falchion's", got)
	}
	p := s.d.Bot().Status().Project
	if p.Played < 9*time.Minute || p.Played > 10*time.Minute {
		t.Fatalf("project %+v, want about ten minutes of play", p)
	}
	if !log.has("recipe project started", `"recipe":`+strconv.Itoa(int(botclient.ProjectFalchionRcp))) {
		t.Fatalf("log %s, want the start of the Falchion's project", log.buf)
	}
}

// Features: project.
//
// A better scroll found later replaces the open project, which starts over
// (its play time is not carried); one that ranks no higher leaves it open.
func TestSpecProjectReplace(t *testing.T) {
	s := projectBot(t, projectConfig(), projectFar, botclient.ProjectScroll)
	if got := s.projectOpen(10 * time.Minute); got != botclient.ProjectRecipe {
		t.Fatalf("project recipe %d, want the margin recipe", got)
	}
	s.feed(itemGained(projectScroll2Obj, botclient.ProjectFalchionScrl, 1))
	if got := s.projectOpen(5 * time.Second); got != botclient.ProjectFalchionRcp {
		t.Fatalf("project recipe %d, want the gear piece's to replace the margin one", got)
	}
	if p := s.d.Bot().Status().Project; p.Played > 5*time.Second {
		t.Fatalf("project %+v, want it started over", p)
	}
	s.feed(itemGained(projectScroll3Obj, botclient.ProjectScroll, 1))
	if got := s.projectOpen(5 * time.Minute); got != botclient.ProjectFalchionRcp {
		t.Fatalf("project recipe %d, want the Falchion's kept against a lower rank", got)
	}
}

// Features: project.
//
// A project the Bot kept from an earlier session is the project of the next:
// it keeps its start and its play time, and goes on counting.
func TestSpecProjectRestored(t *testing.T) {
	started := specStart.Add(-48 * time.Hour)
	kept := &botclient.Project{Recipe: botclient.ProjectFalchionRcp, Product: botclient.ProjectFalchion, Started: started, Played: 3 * time.Hour}
	s, _ := projectLogged(t, projectConfig(), kept)
	projectBotWith(t, s, projectFar, projectWorn(), botclient.ProjectFalchionScrl)
	if got := s.projectOpen(10 * time.Minute); got != botclient.ProjectFalchionRcp {
		t.Fatalf("project recipe %d, want the restored one", got)
	}
	p := s.d.Bot().Status().Project
	if !p.Started.Equal(started) || p.Played < 3*time.Hour+9*time.Minute {
		t.Fatalf("project %+v, want its start kept and its play time counting on from three hours", p)
	}
}

// Features: project.
//
// A project is abandoned once its play time reaches ProjectMaxAge, and its
// recipe starts none again in this process although the scroll is carried. A
// gap between two decisions (a stalled session) counts at most a minute of
// play.
func TestSpecProjectMaxAge(t *testing.T) {
	cfg := projectConfig()
	age := cfg.Persona.Project.MaxAge
	kept := &botclient.Project{Recipe: botclient.ProjectFalchionRcp, Product: botclient.ProjectFalchion, Started: specStart.Add(-age), Played: age - 90*time.Second}
	s, log := projectLogged(t, cfg, kept)
	projectBotWith(t, s, projectFar, projectWorn(), botclient.ProjectFalchionScrl)
	s.framesFor(5 * time.Second)
	// A two hour silence counts as a minute, not as the project's end.
	s.now = s.now.Add(2 * time.Hour)
	if _, err := s.d.Wake(s.now); err != nil {
		t.Fatal(err)
	}
	if got := s.projectOpen(time.Second); got != botclient.ProjectFalchionRcp {
		t.Fatalf("project recipe %d after a stalled session, want it still open", got)
	}
	if got := s.projectOpen(2 * time.Minute); got != 0 {
		t.Fatalf("project recipe %d past its age, want none", got)
	}
	if !log.has("recipe project ended", `"why":"max age"`) {
		t.Fatalf("log %s, want the end for age", log.buf)
	}
	if got := s.projectOpen(time.Hour); got != 0 {
		t.Fatalf("project recipe %d, want none restarted from the scroll still carried", got)
	}
}

// Features: project.
//
// A GM's "abandon" ends the open project and its recipe starts none again in
// this process, the scroll still carried.
func TestSpecProjectAbandoned(t *testing.T) {
	const gm int32 = 0x10000009
	cfg := projectConfig()
	cfg.Authority = botclient.NewAuthority(botclient.AuthorityConfig{Commanders: []int32{gm}, Clock: botclient.NewFakeClock(specStart)})
	s := projectBot(t, cfg, projectFar, botclient.ProjectFalchionScrl)
	if got := s.projectOpen(5 * time.Second); got != botclient.ProjectFalchionRcp {
		t.Fatalf("project recipe %d, want the Falchion's", got)
	}
	s.feed(botclient.CreatureSay{ObjectID: gm, Type: botclient.ChatTell, Name: "GM", Text: "abandon"})
	if got := s.projectOpen(time.Hour); got != 0 {
		t.Fatalf("project recipe %d after the GM's abandon, want none and none restarted", got)
	}
}

// Features: project.
//
// The verdict on a recipe holds for five minutes: a project whose product the
// bot now wears stays open until the verdicts are judged again, then ends as
// no longer interesting (not abandoned for the process), and the margin
// scroll, still carried, opens its project instead.
func TestSpecProjectOutgrown(t *testing.T) {
	s := projectBot(t, projectConfig(), projectFar, botclient.ProjectFalchionScrl, botclient.ProjectScroll)
	if got := s.projectOpen(5 * time.Second); got != botclient.ProjectFalchionRcp {
		t.Fatalf("project recipe %d, want the Falchion's before the margin recipe", got)
	}
	// The bot swaps the Long Sword for the Falchion, as the server tells it.
	sword := projectWorn()
	sword.Equipped = false
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: sword},
		{State: botclient.ItemAdded, Item: botclient.Item{ObjectID: 210, TemplateID: botclient.ProjectFalchion, Count: 1, Equipped: true, BodySlot: botclient.RightHandSlot}},
	}})
	if got := s.projectOpen(3 * time.Minute); got != botclient.ProjectFalchionRcp {
		t.Fatalf("project recipe %d inside the verdict's five minutes, want the Falchion's", got)
	}
	if got := s.projectOpen(3 * time.Minute); got != botclient.ProjectRecipe {
		t.Fatalf("project recipe %d once judged again, want the margin recipe", got)
	}
}
