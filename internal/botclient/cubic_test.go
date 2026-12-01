package botclient

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// cubicReagents are the first levels of the cubic summons and the Crystal
// D each cast consumes (data/xml/skills/0000-0099.xml).
var cubicReagents = map[datapack.SkillRef]datapack.Skill{
	{ID: skillStormCubic, Level: 1}:    {ItemConsumeID: crystalD, ItemConsumeCount: 5},
	{ID: skillLifeCubic, Level: 1}:     {ItemConsumeID: crystalD, ItemConsumeCount: 6},
	{ID: skillPhantomCubic, Level: 1}:  {ItemConsumeID: crystalD, ItemConsumeCount: 2},
	{ID: skillVampiricCubic, Level: 1}: {ItemConsumeID: crystalD, ItemConsumeCount: 6},
}

// cubicBrain is a knight of class at level out of combat, knowing skills
// (Cubic Mastery from 43, as the trainer teaches it), carrying crystals
// Crystal D, with the cubics active; its log goes to the returned buffer.
func cubicBrain(t *testing.T, class, level, crystals int32, cubics []int32, skills ...int32) (*Brain, *bytes.Buffer) {
	t.Helper()
	if level >= 43 {
		skills = append(skills, skillCubicMastery)
	}
	b := rowBrain(t, class, level, "SWORD", skills...)
	b.cfg.Travel.reagents = indexReagents(cubicReagents)
	items := []Item{{ObjectID: rowWeapon, TemplateID: rowWeaponID, Count: 1, Equipped: true, BodySlot: partRHand}}
	if crystals > 0 {
		items = append(items, reagentStack(crystalD, crystals))
	}
	b.world.Apply(ItemList{Items: items}, t0)
	b.world.Self.InCombat = false
	b.world.Self.Cubics = cubics
	b.world.Target = selfID // the select before a buff is castOn's
	var log bytes.Buffer
	b.log = slog.New(slog.NewTextHandler(&log, nil))
	return b, &log
}

// selfCubics applies a UserInfo of the bot listing ids as its cubics.
func selfCubics(b *Brain, ids ...int32) {
	s := &b.world.Self
	b.world.Apply(UserInfo{
		ObjectID: s.ObjectID, Name: s.Name, Level: s.Level, ClassID: s.ClassID, BaseClass: s.BaseClass,
		HP: s.HP, MaxHP: s.MaxHP, MP: s.MP, MaxMP: s.MaxMP, RunSpeed: s.RunSpeed, Cubics: ids,
	}, t0)
}

// TestCubicRebuff checks the knights keep their cubics up out of combat:
// TK summons Storm Cubic, then Life Cubic from 43, SK Phantom Cubic, then
// Vampiric Cubic from 43, each while UserInfo does not list its cubic;
// neither with both listed, in combat, past the cubic cap (no Cubic
// Mastery), or without Crystal D.
func TestCubicRebuff(t *testing.T) {
	now := at(time.Minute)
	tk := []int32{skillStormCubic, skillLifeCubic}
	sk := []int32{skillPhantomCubic, skillVampiricCubic}
	for _, tt := range []struct {
		name     string
		class    int32
		level    int32
		crystals int32
		cubics   []int32
		skills   []int32
		edit     func(b *Brain)
		want     int32 // 0: no cast
	}{
		{"TK storm first", classTempleKnight, 43, 100, nil, tk, nil, skillStormCubic},
		{"TK life after storm", classTempleKnight, 43, 100, []int32{cubicStorm}, tk, nil, skillLifeCubic},
		{"TK both up", classTempleKnight, 43, 100, []int32{cubicStorm, cubicLife}, tk, nil, 0},
		{"TK storm again after it expired", classTempleKnight, 43, 100, []int32{cubicLife}, tk, nil, skillStormCubic},
		{"TK storm at 40", classTempleKnight, 40, 100, nil, tk[:1], nil, skillStormCubic},
		{"TK never life at 42", classTempleKnight, 42, 100, []int32{cubicStorm}, tk, nil, 0},
		{"TK life past the cap without Cubic Mastery", classTempleKnight, 43, 100, []int32{cubicStorm}, tk, func(b *Brain) {
			delete(b.world.Skills, skillCubicMastery)
		}, 0},
		{"TK no crystals", classTempleKnight, 43, 0, nil, tk, nil, 0},
		{"TK too few crystals for life", classTempleKnight, 43, 5, []int32{cubicStorm}, tk, nil, 0},
		{"TK in combat", classTempleKnight, 43, 100, nil, tk, func(b *Brain) { b.world.Self.InCombat = true }, 0},
		{"SK phantom first", classShillienKnight, 43, 100, nil, sk, nil, skillPhantomCubic},
		{"SK vampiric after phantom", classShillienKnight, 43, 100, []int32{cubicPhantom}, sk, nil, skillVampiricCubic},
		{"SK both up", classShillienKnight, 43, 100, []int32{cubicPhantom, cubicVampiric}, sk, nil, 0},
		{"SK phantom again after it expired", classShillienKnight, 43, 100, []int32{cubicVampiric}, sk, nil, skillPhantomCubic},
		{"SK never vampiric at 42", classShillienKnight, 42, 100, []int32{cubicPhantom}, sk, nil, 0},
		{"SK no crystals", classShillienKnight, 43, 0, nil, sk, nil, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := cubicBrain(t, tt.class, tt.level, tt.crystals, tt.cubics, tt.skills...)
			if tt.edit != nil {
				tt.edit(b)
			}
			a, ok := b.ruleRebuff(now)
			if ok != (tt.want != 0) {
				t.Fatalf("ruleRebuff = %v kind %d skill %d, want a cast of %d", ok, a.kind, a.skill, tt.want)
			}
			if ok {
				wantCast(t, a, tt.want, selfID)
			}
		})
	}
}

// TestCubicSequence plays a TK at 43 through UserInfo frames: Storm Cubic,
// then Life Cubic once UserInfo lists Storm, a Life summon the server never
// answers again only after buffRetry, neither with both listed, Life again
// once a UserInfo drops it; its own death clears the list.
func TestCubicSequence(t *testing.T) {
	b, _ := cubicBrain(t, classTempleKnight, 43, 100, nil, skillStormCubic, skillLifeCubic)
	now := at(time.Minute)
	step := func(want int32) {
		t.Helper()
		a, ok := b.ruleRebuff(now)
		if ok != (want != 0) {
			t.Fatalf("at %v ruleRebuff = %v kind %d skill %d, want a cast of %d", now.Sub(t0), ok, a.kind, a.skill, want)
		}
		if ok {
			wantCast(t, a, want, selfID)
			b.buffSent(a, now)
		}
	}
	step(skillStormCubic)
	selfCubics(b, cubicStorm)
	now = now.Add(10 * time.Second)
	step(skillLifeCubic)
	now = now.Add(10 * time.Second)
	step(0) // unanswered: buffRetry
	now = now.Add(buffRetry)
	step(skillLifeCubic)
	selfCubics(b, cubicStorm, cubicLife)
	now = now.Add(15 * time.Minute)
	step(0)
	selfCubics(b, cubicStorm)
	step(skillLifeCubic)
	selfCubics(b, cubicStorm, cubicLife)
	b.world.Apply(Die{ObjectID: selfID}, now)
	if len(b.world.Self.Cubics) != 0 {
		t.Fatalf("cubics after death = %v, want none", b.world.Self.Cubics)
	}
}

// TestCubicStarvedLogsOnce checks a cubic skipped for want of Crystal D is
// logged once while the bot carries none, and again after it carried
// some and ran out.
func TestCubicStarvedLogsOnce(t *testing.T) {
	b, log := cubicBrain(t, classTempleKnight, 40, 0, nil, skillStormCubic)
	now := at(time.Minute)
	logged := func() int { return strings.Count(log.String(), "cubic skipped") }
	for range 3 {
		if a, ok := b.ruleRebuff(now); ok {
			t.Fatalf("ruleRebuff = kind %d skill %d without crystals, want none", a.kind, a.skill)
		}
	}
	if n := logged(); n != 1 {
		t.Fatalf("logged %d times, want once:\n%s", n, log)
	}
	carrying(b, reagentStack(crystalD, 50))
	if a, ok := b.ruleRebuff(now); !ok || a.skill != skillStormCubic {
		t.Fatalf("ruleRebuff = %v skill %d with crystals, want Storm Cubic", ok, a.skill)
	}
	carrying(b)
	b.ruleRebuff(now)
	if n := logged(); n != 2 {
		t.Fatalf("logged %d times after running out again, want twice", n)
	}
}

// TestCubicWants checks the market errand buys the cubic summons' Crystal
// D from stores in the supplies tier, up to the ReagentCastsMax sum once
// fewer than the ReagentCastsMin sum are carried, and never a Crystal D a
// non-cubic buff consumes.
func TestCubicWants(t *testing.T) {
	tk := ClassKit{Buffs: templeKnightCubics}
	for _, tt := range []struct {
		name  string
		kit   ClassKit
		have  int32
		want  []buyRow
		known []KnownSkill
	}{
		// Min 20 x (5 + 6) = 220, max 100 x 11 = 1100.
		{"none carried", tk, 0, []buyRow{{Item: crystalD, Count: 1100}}, nil},
		{"under the min", tk, 219, []buyRow{{Item: crystalD, Count: 881}}, nil},
		{"at the min", tk, 220, nil, nil},
		{"storm only", tk, 0, []buyRow{{Item: crystalD, Count: 500}}, []KnownSkill{{ID: skillStormCubic, Level: 1}}},
		{"not a cubic buff", ClassKit{Buffs: []Buff{{Skill: skillStormCubic}}}, 0, nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var items []Item
			if tt.have > 0 {
				items = append(items, reagentStack(crystalD, tt.have))
			}
			b := newGearBrain(t, 0, append([]Item{adenaStack(1_000_000)}, items...)...)
			b.persona.Gear.Buy = false
			b.cfg.Travel = reagentTravel()
			b.cfg.Travel.reagents = indexReagents(cubicReagents)
			withKit(b, tt.kit)
			known := tt.known
			if known == nil {
				known = []KnownSkill{{ID: skillStormCubic, Level: 1}, {ID: skillLifeCubic, Level: 1}}
			}
			b.world.Apply(SkillList{Skills: known}, t0)
			if got := b.cubicWants(); !slices.Equal(got, tt.want) {
				t.Fatalf("cubicWants = %v, want %v", got, tt.want)
			}
			for _, r := range tt.want {
				if !slices.Contains(b.marketWants(), want{buyRow: r, tier: tierSupplies}) {
					t.Errorf("marketWants = %v, want %v in the supplies tier", b.marketWants(), r)
				}
			}
			if got := b.shopWants(false); slices.ContainsFunc(got, func(r buyRow) bool { return r.Item == crystalD }) {
				t.Errorf("shopWants = %v, want no Crystal D from a merchant", got)
			}
		})
	}
}
