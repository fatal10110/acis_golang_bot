// Package serverpin names the server release this build of the bot is made for.
// It is the one place that does: go.mod's shared module (docs/plan.md D62) and
// docs/home.md agree with it, and the package's tests fail when they do not.
//
// A bump is one pull request that moves these two constants, the go.mod line
// (go get <shared module>@<Commit>) and the release docs/home.md names
// (docs/composition.md, section 7, SH7).
package serverpin

const (
	// Release is the tag of the pinned release of fatal10110/acis_golang.
	Release = "v0.2.15"
	// Commit is the commit Release tags. The shared module is pinned at it by
	// pseudo-version, so the server cuts no tag for its nested module. Check the
	// pair against the server repository when moving it: no test here can.
	Commit = "5e159d0b18ffbbf1000d91f3718310ca5109632a"
)
