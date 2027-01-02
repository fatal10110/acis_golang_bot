package botclient_test

// What the rest of the process reads from a brain besides its Status
// (spec_process_status_test.go): the rule a frame or a hold is attributed
// to, the panel's Inspection, the outcome records, the metric names and the
// log records (docs/composition.md section 1, BT4). A second brain writes
// the same ones, so each is pinned by name.

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/botmetrics"
	"github.com/fatal10110/acis_golang_bot/internal/botwire"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	processWolf   int32 = 20001
	botclientPath       = "github.com/fatal10110/acis_golang_bot/internal/botclient"
)

// Features: status.
//
// The Status fields with rows (spec_process_status_test.go) are the ones the
// code outside the brain reads: each selector on a botclient.Status in every
// package of the module that imports botclient.
func TestSpecStatusReaders(t *testing.T) {
	read := statusReaders(t)
	var rows []string
	for _, r := range statusRows {
		rows = append(rows, r.field)
	}
	slices.Sort(rows)
	rows = slices.Compact(rows)
	for _, f := range rows {
		if len(read[f]) == 0 {
			t.Errorf("Status.%s has rows and nothing outside the brain reads it", f)
		}
	}
	for f, by := range read {
		if !slices.Contains(rows, f) {
			t.Errorf("Status.%s is read by %v and has no row", f, by)
		}
	}
}

// statusReaders maps each Status field selected outside botclient to the
// packages that select it, from the type-checked sources.
func statusReaders(t *testing.T) map[string][]string {
	t.Helper()
	// Go's test cache does not see what the go command below reads. Walking
	// the directories ./... matches makes their files inputs of this test, so
	// a new reader of Status, in a new directory too, runs it again.
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && path != root && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Dir,GoFiles,Imports,Export,Module", "./...")
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	type pkg struct {
		ImportPath, Dir, Export string
		GoFiles, Imports        []string
		Module                  *struct{ Main bool }
	}
	exports := map[string]string{}
	var readers []pkg
	for dec := json.NewDecoder(strings.NewReader(string(out))); ; {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		exports[p.ImportPath] = p.Export
		if p.Module != nil && p.Module.Main && slices.Contains(p.Imports, botclientPath) {
			readers = append(readers, p)
		}
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })
	read := map[string][]string{}
	for _, p := range readers {
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
		if _, err := (&types.Config{Importer: imp}).Check(p.ImportPath, fset, files, info); err != nil {
			t.Fatal(err)
		}
		for _, sel := range info.Selections {
			recv := sel.Recv()
			if ptr, ok := recv.(*types.Pointer); ok {
				recv = ptr.Elem()
			}
			named, ok := recv.(*types.Named)
			if !ok || sel.Kind() != types.FieldVal || named.Obj().Name() != "Status" || named.Obj().Pkg().Path() != botclientPath {
				continue
			}
			if by := read[sel.Obj().Name()]; !slices.Contains(by, p.ImportPath) {
				read[sel.Obj().Name()] = append(by, p.ImportPath)
			}
		}
	}
	return read
}

// processRules are the rules a decision is attributed to: the panel shows the
// name (Status.Rule), the counters count by it, the live scenarios read it.
var processRules = []string{
	"announce", "arena", "arena fight", "arena leave", "assist", "attacked", "buff reach", "buffpotion",
	"challenge", "channel", "chat", "classchange", "combat rebuff", "command", "corpse", "craft", "craftgive",
	"critical", "dead", "duel", "dyes", "enchant", "escape", "exchange", "fare", "farm", "follow", "gear",
	"goal", "guard", "handover", "heal", "hunt", "idle", "leader", "loot", "market", "member", "newbie",
	"olympiad", "olympiad entry", "olympiad wait", "outnumbered", "overweight", "overweight hold", "party",
	"party buff", "party fight", "prompt", "pull", "raise", "rebuff", "recipe", "recover", "rest", "rooms",
	"servitor", "shadow", "shop", "shots", "siege", "siege fight", "siege leave", "signs", "spot", "stay",
	"store", "summon", "supply", "sweep", "train", "travel", "valuables", "warehouse", "workshop",
}

// Features: kernel.
//
// The rule names are part of the surface: a renamed, added or dropped one
// fails here.
func TestSpecRuleNames(t *testing.T) {
	got := botclient.RuleNames()
	slices.Sort(got)
	if !slices.Equal(got, processRules) {
		t.Fatalf("rule names %q, want %q", got, processRules)
	}
}

// Features: kernel, rest, status.
//
// Every decision is counted by the rule that made it, a hold that sends
// nothing included, and a frame carries the rule of its decision. The bot's
// status holds the latest one: the status feature publishes it.
func TestSpecRuleAttribution(t *testing.T) {
	reg := botmetrics.NewRegistry(botclient.RuleNames()...)
	cfg := specConfig()
	cfg.Metrics = reg.NewBot()
	s := newSpec(t, cfg)
	var frames []botclient.Sent
	s.d.Observe(func(f botclient.Sent) { frames = append(frames, f) })
	s.enter(me(0, 20, 0))
	s.feed(vitals(10, 100))
	decided, holds, sat := map[string]uint64{}, 0, false
	for deadline := s.now.Add(30 * time.Second); !s.d.Due().After(deadline); {
		s.now = s.d.Due()
		before := len(frames)
		rule, err := s.d.Wake(s.now)
		if err != nil {
			t.Fatal(err)
		}
		if rule != "" {
			decided[rule]++
		}
		for _, f := range frames[before:] {
			if f.Rule != rule {
				t.Fatalf("a frame of rule %q in a decision of rule %q", f.Rule, rule)
			}
		}
		switch {
		case len(frames) == before && rule == "rest":
			holds++
		case rule == "rest" && !sat:
			sat = true
			s.feed(botclient.ChangeWaitType{ObjectID: selfID, Type: botclient.WaitSitting})
		}
	}
	if !sat || holds == 0 {
		t.Fatalf("sat down %v, %d holds of rule rest, want the sit and holds after it", sat, holds)
	}
	counted := reg.Collect(s.now).Rules
	maps.DeleteFunc(counted, func(_ string, n uint64) bool { return n == 0 })
	if !maps.Equal(counted, decided) {
		t.Fatalf("rule counters %v, decisions %v", counted, decided)
	}
	if got := s.d.Bot().Status().Rule; got != "rest" {
		t.Fatalf("Status.Rule = %q, want the latest decision's", got)
	}
}

// processInspect asks the panel's inspect and hands the brain the mail.
func processInspect(s *spec) <-chan botclient.Inspection {
	s.t.Helper()
	ch, err := s.d.Bot().Inspect(3 * time.Second)
	if err != nil {
		s.t.Fatal(err)
	}
	if err := s.d.Mail(s.now); err != nil {
		s.t.Fatal(err)
	}
	return ch
}

// processInspection is the answer on ch.
func processInspection(t *testing.T, ch <-chan botclient.Inspection) botclient.Inspection {
	t.Helper()
	select {
	case in := <-ch:
		return in
	default:
		t.Fatal("no inspection")
		return botclient.Inspection{}
	}
}

// inspectionRows are the Inspection's fields, each with what a history that
// sets it expects. at is the instant of the answer.
var inspectionRows = map[string]func(in botclient.Inspection, at time.Time) (got, want any){
	"At":    func(in botclient.Inspection, at time.Time) (any, any) { return in.At, at },
	"Stale": func(in botclient.Inspection, _ time.Time) (any, any) { return in.Stale, false },
	"Items": func(in botclient.Inspection, _ time.Time) (any, any) {
		var ids []int32
		for _, it := range in.Items {
			ids = append(ids, it.ObjectID)
		}
		return ids, []int32{statusSword, statusSword + 1}
	},
	"Effects": func(in botclient.Inspection, _ time.Time) (any, any) {
		var ids []int32
		for _, e := range in.Effects {
			ids = append(ids, e.SkillID)
		}
		return ids, []int32{botclient.SkillShield, botclient.SkillMight}
	},
	"ClassID":       func(in botclient.Inspection, _ time.Time) (any, any) { return in.ClassID, botclient.SorcererID },
	"Level":         func(in botclient.Inspection, _ time.Time) (any, any) { return in.Level, int32(41) },
	"HP":            func(in botclient.Inspection, _ time.Time) (any, any) { return in.HP, int32(90) },
	"MaxHP":         func(in botclient.Inspection, _ time.Time) (any, any) { return in.MaxHP, int32(100) },
	"MP":            func(in botclient.Inspection, _ time.Time) (any, any) { return in.MP, int32(80) },
	"MaxMP":         func(in botclient.Inspection, _ time.Time) (any, any) { return in.MaxMP, int32(100) },
	"CP":            func(in botclient.Inspection, _ time.Time) (any, any) { return in.CP, int32(50) },
	"MaxCP":         func(in botclient.Inspection, _ time.Time) (any, any) { return in.MaxCP, int32(60) },
	"Load":          func(in botclient.Inspection, _ time.Time) (any, any) { return in.Load, int32(600) },
	"MaxLoad":       func(in botclient.Inspection, _ time.Time) (any, any) { return in.MaxLoad, int32(1000) },
	"WeightPenalty": func(in botclient.Inspection, _ time.Time) (any, any) { return in.WeightPenalty, int32(1) },
	"GradePenalty":  func(in botclient.Inspection, _ time.Time) (any, any) { return in.GradePenalty, false },
	"Expertise":     func(in botclient.Inspection, _ time.Time) (any, any) { return in.Expertise, int32(1) },
	"DeathPenalty":  func(in botclient.Inspection, _ time.Time) (any, any) { return in.DeathPenalty, int32(2) },
	"RunSpeed":      func(in botclient.Inspection, _ time.Time) (any, any) { return in.RunSpeed, int32(100) },
	"Valuables": func(in botclient.Inspection, _ time.Time) (any, any) {
		var ids []int32
		for _, v := range in.Valuables {
			ids = append(ids, v.TemplateID)
		}
		return ids, []int32{botclient.ValuableSword}
	},
	"Workshop": func(in botclient.Inspection, _ time.Time) (any, any) { return in.Workshop != nil, true },
	"Project": func(in botclient.Inspection, _ time.Time) (any, any) {
		if in.Project == nil {
			return nil, statusRecipe
		}
		return in.Project.Recipe, statusRecipe
	},
	"Shadow": func(in botclient.Inspection, _ time.Time) (any, any) {
		return in.Shadow, (*botclient.ShadowInspection)(nil)
	},
}

// Features: inspect, kernel, valuables, workshop, project.
//
// The panel's inspect asks the server for the item list outside any rule and
// is answered with the model once the list is applied.
func TestSpecInspection(t *testing.T) {
	const expertise = 239
	cfg := specConfig()
	cfg.Persona.Valuables = botclient.DefaultValuablePolicy()
	cfg.Persona.Workshop = botclient.WorkshopPersona().Workshop
	cfg.Travel = botclient.FixtureRound()
	s := newSpecBuilt(t, cfg, specPlain, func(c *botclient.BotConfig) { c.Project = &botclient.Project{Recipe: statusRecipe} })
	self := me(botclient.SorcererID, 41, 0)
	self.HP, self.MP, self.CP, self.MaxCP, self.Load, self.MaxLoad = 90, 80, 50, 60, 600, 1000
	items := botclient.ItemList{Items: []botclient.Item{
		{ObjectID: statusSword, TemplateID: botclient.ValuableSword, Count: 1, BodySlot: botclient.RightHandSlot},
		{ObjectID: statusSword + 1, TemplateID: 57, Count: 900},
	}}
	s.enter(self, items, knows(expertise),
		botclient.AbnormalStatusUpdate{Effects: []botclient.Effect{{SkillID: botclient.SkillMight, Level: 1, Left: time.Minute}, {SkillID: botclient.SkillShield, Level: 1, Permanent: true}}},
		botclient.EtcStatusUpdate{DeathPenalty: 2})
	s.framesFor(5 * time.Second)

	ch := processInspect(s)
	if rule, p := s.next(time.Second); rule != "" || p != botwire.ClientPacket(botwire.ClientRequestItemList{}) {
		t.Fatalf("frame of the inspect = rule %q %#v, want RequestItemList of no rule", rule, p)
	}
	s.feed(items)
	in := processInspection(t, ch)
	for f := range reflect.TypeFor[botclient.Inspection]().Fields() {
		row, ok := inspectionRows[f.Name]
		if !ok {
			t.Errorf("Inspection.%s has no row", f.Name)
			continue
		}
		if got, want := row(in, s.now); !reflect.DeepEqual(got, want) {
			t.Errorf("Inspection.%s = %v, want %v", f.Name, got, want)
		}
	}
	if n, want := len(inspectionRows), reflect.TypeFor[botclient.Inspection]().NumField(); n != want {
		t.Errorf("%d rows for %d fields", n, want)
	}

	// With no ItemList the deadline answers it, stale.
	ch = processInspect(s)
	asked := s.now
	s.framesFor(5 * time.Second)
	if in := processInspection(t, ch); !in.Stale || in.At.Sub(asked) != 3*time.Second || len(in.Items) != 2 {
		t.Fatalf("unanswered inspect: stale %v after %s with %d items, want stale at the 3s deadline", in.Stale, in.At.Sub(asked), len(in.Items))
	}

	// Between sessions there is no model to read.
	s.d.End(s.now)
	if _, err := s.d.Bot().Inspect(time.Second); !errors.Is(err, botclient.ErrOffline) {
		t.Fatalf("inspect between sessions: %v, want ErrOffline", err)
	}
}

// processTags are the JSON names of t's exported fields, in order.
func processTags(t reflect.Type) []string {
	var tags []string
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		tags = append(tags, name)
	}
	return tags
}

// Features: outcome.
//
// The outcome record's JSON names are the file format of the outcome log.
func TestSpecOutcomeRecordNames(t *testing.T) {
	want := strings.Fields(`start spot x y class level role margin party minutes combat_minutes exp adena deaths
		hp_lost hp_per_combat_minute hp_potions kills kills_shared kill_seconds solo_kill_seconds
		model_kill_seconds model_die_seconds beside earning lower brain`)
	if got := processTags(reflect.TypeFor[botclient.Outcome]()); !slices.Equal(got, want) {
		t.Fatalf("outcome record names %q, want %q", got, want)
	}
}

// Features: outcome, usemeter.
//
// One record is written when the bot gives its spot up, with what the stay
// gained and lost.
func TestSpecOutcomeRecord(t *testing.T) {
	const potion, adena, wolf int32 = 0x30000001, 0x30000002, firstWolf
	s, q := stayed(t)
	started := s.now
	s.feed(itemGained(potion, botclient.LesserPotion, 5), itemGained(adena, 57, 100))
	s.feed(monster(wolf, processWolf, botclient.Point{X: 30}))
	s.feed(fightStart)
	s.feed(botclient.Attack{AttackerID: selfID, Hits: []botclient.AttackHit{{TargetID: wolf, Damage: 5}}})
	s.framesFor(time.Minute)
	s.feed(vitals(70, 100))
	s.feed(botclient.InventoryUpdate{Changes: []botclient.ItemChange{
		{State: botclient.ItemModified, Item: botclient.Item{ObjectID: potion, TemplateID: botclient.LesserPotion, Count: 4}},
		{State: botclient.ItemModified, Item: botclient.Item{ObjectID: adena, TemplateID: 57, Count: 150}},
	}})
	s.feed(botclient.Die{ObjectID: wolf})
	self := me(0, 20, 0)
	self.Exp = 500
	s.feed(self)
	select {
	case o := <-q.Records():
		t.Fatalf("a record %+v before the bot gave its spot up", o)
	default:
	}
	s.feed(selfDie)
	o := stayRecord(t, q)
	select {
	case o := <-q.Records():
		t.Fatalf("a second record %+v", o)
	default:
	}
	if o.Start.IsZero() || o.Start.After(started) || o.Minutes < 1 || o.Combat < 0.9 || o.KillSeconds < 59 || o.HPPerCombatMinute <= 0 {
		t.Errorf("start %v, %.2f minutes, %.2f combat, kill in %.1fs, %.1f HP a combat minute", o.Start, o.Minutes, o.Combat, o.KillSeconds, o.HPPerCombatMinute)
	}
	o.Start, o.Minutes, o.Combat, o.KillSeconds, o.SoloKillSeconds, o.HPPerCombatMinute = time.Time{}, 0, 0, 0, 0, 0
	// The record names the brain the bot plays, from its constructor.
	brainName := "present"
	if onNewBrain(t) {
		brainName = "new"
	}
	want := botclient.Outcome{
		Spot: hereSpot, Class: 0, Level: 20, Role: "support", Margin: o.Margin, Party: 1, Brain: brainName,
		Exp: 500, Adena: 150, Deaths: 1, HPLost: 30, Potions: 1, Kills: 1,
		ModelKill: o.ModelKill, ModelDie: o.ModelDie,
	}
	if !reflect.DeepEqual(o, want) {
		t.Errorf("record %+v\nwant %+v", o, want)
	}
}

// processMetricNames are the names a metrics snapshot is read by.
var processMetricNames = strings.Fields(`at bots events sent paced reconnects aborts panics_total
	decode_errors_total nav_blocked_total nav_desync_total nav_door_replan_total nav_follow_water_total nav_segments_total
	breaker_open login_accept_closed_total rules rules_by_preset errand_giveups_total exchange_blocked_total rest_causes rest_causes_by_preset queue_depth wake_lag_us wake_stalls runtime nav_walk_idle_ms
	nav_walk_efficiency_permille nav_plans_total nav_plan_causes_total nav_plan_us nav_locate_total nav_lru_bytes nav_places
	valuables_ads_total valuables_replies_total valuables_sold_total valuables_deposits_total
	valuables_released_total valuables_held parties_formed_total parties_broken_total
	party_buffs_lapsed_total pvp_fights_total pvp_deaths_total duels_total pvp_interrupts_total
	loot_total loot_scrolls_total loot_wanted_total
	market_store_sessions_total market_orders_total market_store_sells_total market_peeks_total
	send_limit_breaches_total send_limit_stops_total`)

// processLabels are the labels of the labeled metrics a brain counts.
var processLabels = map[string]string{
	"valuables_sold_total":        "store trade",
	"pvp_fights_total":            "arena duel fight_back flagged olympiad pk siege war",
	"pvp_deaths_total":            "arena fight_back flagged olympiad pk siege unfought war",
	"duels_total":                 "lost tie won",
	"pvp_interrupts_total":        "cast landed too_late",
	"loot_total":                  "dropped left mate picked queued timed_out",
	"loot_scrolls_total":          "dropped left mate picked queued timed_out",
	"loot_wanted_total":           "dropped left mate picked queued timed_out",
	"market_store_sessions_total": "buy manufacture sell",
	"market_orders_total":         "failed made missing no_adena no_mp silent",
	"nav_plans_total":             "blocked budget door isolated no_nav no_route ok",
	"nav_plan_causes_total":       "after_click new_goal new_slot other refused_again watchdog",
	"send_limit_breaches_total":   "bypass chat craft drop emote frames multisell",
	"send_limit_stops_total":      "bypass chat craft drop emote frames multisell",
}

// Features: kernel.
//
// A renamed metric or label fails here.
func TestSpecMetricNames(t *testing.T) {
	reg := botmetrics.NewRegistry(botclient.RuleNames()...)
	reg.NewBot()
	b, err := json.Marshal(reg.Collect(specStart))
	if err != nil {
		t.Fatal(err)
	}
	var snap map[string]any
	if err := json.Unmarshal(b, &snap); err != nil {
		t.Fatal(err)
	}
	want := slices.Sorted(slices.Values(processMetricNames))
	if got := slices.Sorted(maps.Keys(snap)); !slices.Equal(got, want) {
		t.Fatalf("metric names %q, want %q", got, want)
	}
	for name, labels := range processLabels {
		m, ok := snap[name].(map[string]any)
		if got := strings.Join(slices.Sorted(maps.Keys(m)), " "); !ok || got != labels {
			t.Errorf("%s labels %q, want %q", name, got, labels)
		}
	}
	rules, _ := snap["rules"].(map[string]any)
	// "other" counts a name the registry was not given.
	if got := slices.Sorted(maps.Keys(rules)); !slices.Equal(got, slices.Sorted(slices.Values(append(slices.Clone(processRules), "other")))) {
		t.Errorf("rule labels %q, want the rule names and other", got)
	}
}

// processCounted is a spec of cfg whose brain counts into its own registry.
func processCounted(t *testing.T, cfg botclient.BrainConfig) (*spec, func() *botmetrics.Snapshot) {
	t.Helper()
	reg := botmetrics.NewRegistry(botclient.RuleNames()...)
	cfg.Metrics = reg.NewBot()
	s := newSpec(t, cfg)
	return s, func() *botmetrics.Snapshot { return reg.Collect(s.now) }
}

// processMoved fails the spec for each of counts that is 0.
func processMoved(t *testing.T, counts map[string]uint64) {
	t.Helper()
	for name, n := range counts {
		if n == 0 {
			t.Errorf("%s did not count", name)
		}
	}
}

// Features: kernel, rest, spots, prompts, party, partybuffer, valuables, pvp.
//
// walk was a tag of this spec: it is a package of the kernel, not a feature (docs/new-brain.md
// section 2), so the spec could never be covered; it is retagged without it (the Features line
// only, no assertion), as the arena's and the supply trip's walk specs were.
//
// A brain counts what it does under those names: each history moves the
// counters its row names.
func TestSpecBrainMetrics(t *testing.T) {
	t.Run("decisions", func(t *testing.T) {
		s, snap := processCounted(t, specConfig())
		s.enter(me(0, 20, 0))
		s.feed(vitals(10, 100))
		s.framesFor(10 * time.Second)
		s.now = s.d.Due().Add(50 * time.Millisecond) // the timer fires late
		if _, err := s.d.OffSchedule().Wake(s.now); err != nil {
			t.Fatal(err)
		}
		if err := s.d.Skipped(s.now, []byte{0x0e, 1}); err != nil {
			t.Fatal(err)
		}
		m := snap()
		var decodes uint64
		for _, n := range m.DecodeErrors {
			decodes += n
		}
		processMoved(t, map[string]uint64{
			"events": m.Events, "sent": m.Sent, "rules": m.Rules["rest"], "queue_depth": m.QueueDepth.Count,
			"wake_lag_us": uint64(max(m.WakeLagMicros.Sum, 0)), "decode_errors_total": decodes,
		})
	})

	// A spot 3,000 away, the server answering each walk as asked.
	walking := func(t *testing.T) (*spec, func() *botmetrics.Snapshot) {
		cfg := specConfig()
		cfg.Nav = botclient.FixtureNav(t)
		there := datapack.Spot{Maker: "there", Center: datapack.Point{X: 3000}, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3}
		cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{there}, 1)
		s, snap := processCounted(t, cfg)
		s.enter(me(0, 20, 0))
		return s, snap
	}
	walk := botwire.ClientMoveBackwardToLocation{}
	t.Run("walk", func(t *testing.T) {
		s, snap := walking(t)
		s.walksTo(walk, func(at botclient.Point) bool { return at.X > 2500 })
		s.framesFor(time.Minute)
		m := snap()
		processMoved(t, map[string]uint64{
			"nav_segments_total": m.NavSegments, "nav_plans_total": m.NavPlans["ok"], "nav_plan_us": m.NavPlanMicros.Count,
			"nav_walk_idle_ms": m.NavWalkIdleMillis.Count, "nav_walk_efficiency_permille": m.NavWalkEfficiency.Count,
		})
	})
	t.Run("blocked stop", func(t *testing.T) {
		s, snap := walking(t)
		p := s.until(time.Minute, walk).(botwire.ClientMoveBackwardToLocation)
		from := botclient.Point(p.Origin)
		// A move from where the bot stands to there: the server stopped it.
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: from, Dest: from})
		processMoved(t, map[string]uint64{"nav_blocked_total": snap().NavBlocked})
	})
	t.Run("another destination", func(t *testing.T) {
		s, snap := walking(t)
		p := s.until(time.Minute, walk).(botwire.ClientMoveBackwardToLocation)
		s.feed(botclient.MoveToLocation{ObjectID: selfID, Origin: botclient.Point(p.Origin), Dest: botclient.Point{X: p.To.X, Y: 500}})
		processMoved(t, map[string]uint64{"nav_desync_total": snap().NavDesync})
	})
	t.Run("lapsed buffs", func(t *testing.T) {
		s, snap := processCounted(t, specConfig())
		s.enter(me(15, 40, 0), leader, knows(botclient.SkillMight))
		s.feed(botclient.AskJoinParty{Requester: leaderName})
		s.framesFor(3 * time.Second)
		s.feed(joinedBy)
		s.feed(botclient.PartySpelled{ObjectID: leaderID, Effects: []botclient.Effect{{SkillID: botclient.SkillMight, Left: time.Hour}}})
		s.feed(botclient.PartySpelled{ObjectID: leaderID})
		s.framesFor(3 * time.Second)
		processMoved(t, map[string]uint64{"party_buffs_lapsed_total": snap().PartyBuffsLapsed})
	})
	t.Run("valuables held", func(t *testing.T) {
		cfg := specConfig()
		cfg.Persona.Valuables = botclient.DefaultValuablePolicy()
		cfg.Travel = botclient.FixtureRound()
		s, snap := processCounted(t, cfg)
		s.enter(me(0, 20, 0), botclient.ItemList{Items: []botclient.Item{{
			ObjectID: statusSword, TemplateID: botclient.ValuableSword, Count: 1, BodySlot: botclient.RightHandSlot,
		}}})
		s.framesFor(3 * time.Second)
		processMoved(t, map[string]uint64{"valuables_held": uint64(snap().ValuablesHeld)})
	})
	t.Run("a player's attack", func(t *testing.T) {
		const foe int32 = 0x10000005
		s, snap := processCounted(t, specConfig())
		s.enter(me(0, 20, 0))
		s.settle()
		s.feed(botclient.CharInfo{ObjectID: foe, Name: "Foe", PvPFlag: 1, Pos: botclient.Point{X: 30}})
		s.feed(hitBy(foe)...)
		s.framesFor(3 * time.Second)
		s.feed(botclient.MyTargetSelected{ObjectID: foe})
		s.framesFor(5 * time.Second)
		s.feed(selfDie)
		m := snap()
		processMoved(t, map[string]uint64{
			"pvp_fights_total": m.PvPFights["fight_back"], "pvp_deaths_total": m.PvPDeaths["fight_back"],
		})
	})
}

// processKeys are the keys of a log record besides slog's time and msg.
// slog's own level key is among them: a record's attribute of that name
// (the trainer's) lands on it.
func processKeys(r map[string]any) []string {
	keys := slices.Sorted(maps.Keys(r))
	return slices.DeleteFunc(keys, func(k string) bool { return k == "time" || k == "msg" })
}

// Features: death, deathpenalty.
//
// The death record is what the owner's measurements read of a death: the
// killer's template and the spot's flags among it.
func TestSpecDeathRecord(t *testing.T) {
	var l *logged
	cfg := specConfig()
	cfg.Spots = botclient.NewSpotRegistry([]datapack.Spot{{
		Maker: hereSpot, MinLevel: 18, MaxLevel: 22, MaximumNPCs: 3,
		Monsters: []datapack.Mob{{NPCID: processWolf, Level: 19, Count: 3}},
	}}, 1)
	cfg.Nav = botclient.FixtureNav(t)
	l = newLogged(t, cfg)
	l.enter(me(0, 20, 0))
	l.framesFor(10 * time.Second)
	l.feed(monster(firstWolf, processWolf, botclient.Point{X: 30}))
	l.feed(hitBy(firstWolf)...)
	l.feed(botclient.EtcStatusUpdate{})
	l.feed(selfDie)

	r := l.record("bot: died")
	want := strings.Fields(`level character char_level class death_penalty debuffs earning entered_dead hp_trail in_combat
		last_attacker last_attacker_ago last_attacker_npc last_rule last_rule_ago moving npc npc_aggro npc_level
		npc_of_spot player rule spot x y z z_drop`)
	if onNewBrain(t) {
		// The walk the death fell on (#1690), which the present brain does not name.
		want = append(want, "errand", "walk_rule", "walk_rule_ago")
	}
	slices.Sort(want)
	if got := processKeys(r); !slices.Equal(got, want) {
		t.Fatalf("death record keys %q, want %q", got, want)
	}
	for k, v := range map[string]any{
		"character": "bot1", "char_level": 20.0, "class": 0.0, "spot": hereSpot, "earning": false,
		"npc": float64(processWolf), "npc_level": 19.0, "npc_of_spot": true, "npc_aggro": false,
		"entered_dead": false, "death_penalty": 0.0,
	} {
		if r[k] != v {
			t.Errorf("death record %s = %v, want %v", k, r[k], v)
		}
	}

	l.feed(botclient.EtcStatusUpdate{}, botclient.SystemMessage{ID: 1916, Number: 1})
	want = strings.Fields("char_level character death_penalty from level")
	if got := processKeys(l.record("bot: death penalty raised")); !slices.Equal(got, want) {
		t.Fatalf("penalty record keys %q, want %q", got, want)
	}
}

// Features: training.
//
// The trainer's give-up line is what #1051 waits for: a bot whose trainer's
// page never opens logs why once, five minutes into the errand.
func TestSpecTrainerGiveUpRecord(t *testing.T) {
	l := newLogged(t, trainerConfig())
	l.enter(me(botclient.ClassHumanMystic, 15, 200), trainerInSight)
	l.want(10*time.Second, "train", botwire.ClientAction{ObjectID: trainerID})
	l.feed(botclient.MyTargetSelected{ObjectID: trainerID})
	l.framesFor(20 * time.Minute)

	r := l.record("trainer: giving up until the next level")
	// level is the bot's: it takes the key of slog's own level.
	// Every trainer it tried is shunned by now, so the line names none.
	want := strings.Fields("after class level sp why x y z")
	if got := processKeys(r); !slices.Equal(got, want) {
		t.Fatalf("give-up record keys %q, want %q", got, want)
	}
	if r["level"] != 15.0 || r["why"] != "each trainer it tried failed it" || r["sp"] != 200.0 || time.Duration(r["after"].(float64)) < 5*time.Minute {
		t.Fatalf("give-up record %v", r)
	}
}

// Features: training.
//
// The errands' give-up line is what the owner's measurements read of an
// errand that stopped: here the trainer's, its page never opening.
func TestSpecErrandGiveUpRecord(t *testing.T) {
	l := newLogged(t, trainerConfig())
	l.enter(me(botclient.ClassHumanMystic, 15, 200), trainerInSight)
	l.want(10*time.Second, "train", botwire.ClientAction{ObjectID: trainerID})
	l.feed(botclient.MyTargetSelected{ObjectID: trainerID})
	l.framesFor(2 * time.Minute)

	r := l.record("errand: gave up")
	// level is slog's own.
	want := strings.Fields("char_level character errand level reason step")
	if got := processKeys(r); !slices.Equal(got, want) {
		t.Fatalf("give-up record keys %q, want %q", got, want)
	}
	for k, v := range map[string]any{"errand": "trainer", "step": "talk", "reason": "clicks", "character": "bot1", "char_level": 15.0, "level": "INFO"} {
		if r[k] != v {
			t.Errorf("give-up record %s = %v, want %v", k, r[k], v)
		}
	}
}
