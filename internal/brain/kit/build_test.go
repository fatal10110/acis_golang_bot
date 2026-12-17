package kit

import (
	"reflect"
	"testing"

	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

const (
	humanFighter = int32(0)
	orcMystic    = int32(49)
	orcShaman    = int32(50)
)

// compiled is what the cache owes for class and level: the compile of the
// race, class, level and role, with the persona's overrides.
func compiled(class, level int32, p *botclient.Persona, cfg *botclient.BrainConfig) botclient.Build {
	race, _ := datapack.ClassRace(class)
	bd := botclient.CompileBuild(race, class, level, p.Role, botclient.BranchChoice{Account: cfg.Account(), Pin: cfg.Branch, ServitorLines: p.ServitorLines})
	return p.Override(bd, class)
}

// TestBuildCacheRecompiles checks the cache compiles at entry and again when
// the class, level, role or servitor lines switch changes, and only then.
func TestBuildCacheRecompiles(t *testing.T) {
	p := botclient.DefaultPersona()
	cfg := &botclient.BrainConfig{Travel: &botclient.TravelMap{}}
	var c BuildCache

	if got := c.Get(humanFighter, 1, &p, cfg); got.Role != botclient.RoleSupport || got.Race.Professions[humanFighter] == 0 {
		t.Fatalf("entry build = %+v, want the human fighter's support build", got.Build)
	}
	steps := []struct {
		class, level int32
		next         int32
		raceID       int32
	}{
		{class: orcMystic, level: 6, next: orcShaman, raceID: botclient.RaceOrc},
		{class: orcMystic, level: 7, next: orcShaman, raceID: botclient.RaceOrc},
		{class: orcShaman, level: 20, next: 52, raceID: botclient.RaceOrc},
	}
	for _, st := range steps {
		got := c.Get(st.class, st.level, &p, cfg)
		if want := compiled(st.class, st.level, &p, cfg); !reflect.DeepEqual(got.Build, want) {
			t.Errorf("class %d level %d: build differs from a fresh compile", st.class, st.level)
		}
		if got.Race.Professions[st.class] != st.next || got.Race.Race != st.raceID {
			t.Errorf("class %d level %d: next %d race %d, want %d %d", st.class, st.level, got.Race.Professions[st.class], got.Race.Race, st.next, st.raceID)
		}
		if want := (facts.BuildKey{Class: st.class, Level: st.level, Role: p.Role}); got.Key != want {
			t.Errorf("key = %+v, want %+v", got.Key, want)
		}
	}
}

// TestBuildCacheHits checks the cache compiles once for a key: the
// compiled race's table is the same map until the key changes, and the
// persona's overrides, applied at each call, still win.
func TestBuildCacheHits(t *testing.T) {
	p := botclient.DefaultPersona()
	cfg := &botclient.BrainConfig{}
	var c BuildCache
	table := func(b facts.Build) uintptr { return reflect.ValueOf(b.Race.Professions).Pointer() }

	first := c.Get(orcMystic, 7, &p, cfg)
	if again := c.Get(orcMystic, 7, &p, cfg); table(again) != table(first) {
		t.Error("the same key compiled again")
	}
	p.LearnSkills = map[int32][]int32{orcMystic: {42}}
	if got := c.Get(orcMystic, 7, &p, cfg); table(got) != table(first) || !reflect.DeepEqual(got.Kit.Skills, []int32{42}) {
		t.Errorf("an edited persona: skills %v, compiled again %v; want the override from the cached compile", got.Kit.Skills, table(got) != table(first))
	}
	if got := c.Get(orcMystic, 8, &p, cfg); table(got) == table(first) {
		t.Error("a new level did not compile again")
	}
	p.ServitorLines = true
	if got := c.Get(orcMystic, 8, &p, cfg); !got.Key.ServitorLines {
		t.Error("the servitor lines switch did not reach the key")
	}
}

// TestBuildCacheNoRole checks a persona with no role gets the zero build, as
// it does after its role is cleared.
func TestBuildCacheNoRole(t *testing.T) {
	p := botclient.DefaultPersona()
	cfg := &botclient.BrainConfig{Travel: &botclient.TravelMap{}}
	var c BuildCache
	if c.Get(orcMystic, 7, &p, cfg).Role == botclient.RoleNone {
		t.Fatal("the persona's role is none")
	}
	p.Role = botclient.RoleNone
	if got := c.Get(orcMystic, 7, &p, cfg); !reflect.DeepEqual(got.Build, botclient.Build{}) {
		t.Errorf("build after the role is cleared = %+v, want the zero Build", got.Build)
	}
}

func TestBuildCacheHunter(t *testing.T) {
	p := botclient.HunterPersona()
	cfg := &botclient.BrainConfig{Branch: 0}
	var c BuildCache
	got := c.Get(humanFighter, 1, &p, cfg)
	if want := compiled(humanFighter, 1, &p, cfg); got.Role != botclient.RoleDamage || !reflect.DeepEqual(got.Build, want) {
		t.Errorf("hunter build = role %v, want a fresh compile for the damage role", got.Role)
	}
}
