package kit

import (
	"github.com/fatal10110/acis_golang_bot/internal/botclient"
	"github.com/fatal10110/acis_golang_bot/internal/brain/facts"
	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

// BuildCache compiles the bot's build and keeps the last compile: the kernel
// owns one and publishes what Get returns as the build fact once per decision
// and event. It is unsynchronized: the brain goroutine owns it. The zero
// BuildCache compiles on its first Get.
type BuildCache struct {
	built botclient.Build
	key   facts.BuildKey
	ok    bool
}

// Get is the bot's build now, with the class's trainers from the travel map
// and the persona's overrides. CompileBuild runs again whenever the bot's
// class, level, role or servitor lines switch differs from the last compile's
// (the account and the pinned branch it draws the line from are the brain's,
// fixed for its life), so at entry and on every UserInfo that changed its
// class or level. The overrides are applied at each call, so a persona edited
// between compiles still wins. class and level are the bot's own
// (World.Self.ClassID and Level).
func (c *BuildCache) Get(class, level int32, p *botclient.Persona, cfg *botclient.BrainConfig) facts.Build {
	k := facts.BuildKey{Class: class, Level: level, Role: p.Role, ServitorLines: p.ServitorLines}
	if !c.ok || c.key != k {
		race, _ := datapack.ClassRace(class)
		choice := botclient.BranchChoice{Account: cfg.Account(), Pin: cfg.Branch, ServitorLines: k.ServitorLines}
		c.built, c.key, c.ok = botclient.CompileBuild(race, class, level, k.Role, choice), k, true
	}
	bd := c.built
	if m := cfg.Travel; m != nil && k.Role != botclient.RoleNone {
		bd.Kit.Trainers = m.Trainers()[class]
	}
	return facts.Build{Build: p.Override(bd, class), Key: k}
}
