package botclient

// This file is the datapack's word on where a class's regeneration covers the
// drain of a combat toggle (toggleCovered). TestToggleCoverTable checks that it
// is what the budget's reference characters give (mpbudget_test.go); on a
// machine that has the datapack, rewrite it with
//
//	BOT_DATAPACK_XML=<data/xml> go test ./internal/botclient -run TestToggleCoverTable -update-toggle-cover
//
// An entry is the first level from which the class covers the toggle at every
// level of its row; a class and toggle with none are covered from the first.

// toggleCoverFrom is keyed by class and toggle skill.
var toggleCoverFrom = map[toggleKey]int32{
	{class: 1, skill: 256}:   31,
	{class: 1, skill: 312}:   40,
	{class: 2, skill: 312}:   76,
	{class: 2, skill: 424}:   76,
	{class: 3, skill: 312}:   76,
	{class: 3, skill: 422}:   76,
	{class: 3, skill: 424}:   76,
	{class: 5, skill: 322}:   76,
	{class: 6, skill: 322}:   76,
	{class: 7, skill: 256}:   31,
	{class: 7, skill: 312}:   40,
	{class: 8, skill: 312}:   76,
	{class: 9, skill: 312}:   76,
	{class: 20, skill: 288}:  76,
	{class: 20, skill: 322}:  76,
	{class: 22, skill: 256}:  31,
	{class: 22, skill: 312}:  40,
	{class: 23, skill: 312}:  76,
	{class: 24, skill: 312}:  76,
	{class: 33, skill: 288}:  76,
	{class: 33, skill: 322}:  76,
	{class: 35, skill: 256}:  31,
	{class: 35, skill: 312}:  40,
	{class: 36, skill: 312}:  76,
	{class: 37, skill: 312}:  76,
	{class: 45, skill: 256}:  31,
	{class: 45, skill: 312}:  40,
	{class: 46, skill: 312}:  76,
	{class: 46, skill: 424}:  76,
	{class: 48, skill: 424}:  76,
	{class: 49, skill: 1001}: 20,
	{class: 50, skill: 1001}: 40,
	{class: 52, skill: 1001}: 76,
	{class: 55, skill: 424}:  76,
}
