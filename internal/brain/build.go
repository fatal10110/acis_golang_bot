package brain

import "github.com/fatal10110/acis_golang_bot/internal/brain/facts"

// Build is the bot's build fact as the kernel last published it (docs/new-brain.md
// section 5, "What features take from the kernel's files"). It is computed on
// the brain's goroutine and read there only.
func (b *Brain) Build() facts.Build { return b.built }

// publishBuild refreshes the build fact before an event's lists and before a
// decision: the compile runs again only when the bot's class, level, role or
// servitor lines switch differ from the last publication's, so an event that
// changes none costs a comparison. The persona and the configuration are
// fixed for the brain's life, so the fact is a function of that key.
func (b *Brain) publishBuild() {
	s := &b.world.Self
	k := facts.BuildKey{Class: s.ClassID, Level: s.Level, Role: b.cfg.Persona.Role, ServitorLines: b.cfg.Persona.ServitorLines}
	if b.builtOK && b.built.Key == k {
		return
	}
	b.built, b.builtOK = b.build.Get(s.ClassID, s.Level, &b.cfg.Persona, &b.cfg), true
}
