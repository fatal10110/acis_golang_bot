package botclient

import "time"

// What the new brain's inspect package takes from kept code that stays
// unexported here (docs/new-brain.md section 6): a function and a constant of
// the present brain, no logic of their own.

// WeightBand is the server's weight band for load against the weight limit
// maxLoad (weightBand, weightpenalty.go): 0 to 4, 0 while the limit is
// unknown.
func WeightBand(load, maxLoad int32) int32 { return weightBand(load, maxLoad) }

// ExpertiseSkill is the id of the Expertise skill (expertiseSkill, gear.go):
// its level is the highest crystal grade a character wears without the grade
// penalty.
const ExpertiseSkill = expertiseSkill

// InspectMail is the mailbox entry Bot.Inspect sends for an inspect with the
// deadline at, for the tests of a brain that has no Bot to ask: its reply is
// read on Mail.Inspect.
func InspectMail(at time.Time) Mail {
	return Mail{inspect: make(chan Inspection, 1), deadline: at}
}
