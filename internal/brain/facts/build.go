package facts

import "github.com/fatal10110/acis_golang_bot/internal/botclient"

// BuildKey is what a compiled build is for: the bot's class and level, the
// persona's role, and its switch to the servitor lines, which changes the
// branch (Persona.ServitorLines). The account and the pinned branch the
// compile also reads are the brain's, fixed for its life.
type BuildKey struct {
	Class, Level  int32
	Role          botclient.Role
	ServitorLines bool
}

// Build is the bot's build as a fact: the kernel compiles it once per decision
// and event (kit.BuildCache) and features read it. Key is what it was
// compiled for. The zero Build is the build of a persona with no role.
type Build struct {
	botclient.Build
	Key BuildKey
}
