package main

import "fmt"

// checkBrains refuses a share above 0 for a switch only the new brain reads
// (-demand-worn-grade-share, -demand-near-level-share, -attack-order-share) when no bot of the run
// can play the new brain: it would be a switch that changes nothing, in a run
// whose `switches=` names it (brainChoice.anyNew). Both commands call it at
// start, where the preset of a panel bot is not known; the panel after its
// saved settings, which may name a preset's brain.
//
// The presets play the new brain, so a switch takes its share of all bots:
// less those of a preset named present, and under -brain-new-share S of S
// times that many (the two draws are independent).
func (s restShares) checkBrains(c brainChoice) error {
	name := s.newOnlyOn()
	if name == "" || c.anyNew() {
		return nil
	}
	return fmt.Errorf("-%s-share above 0 needs bots on the new brain, and -brain %s, -brain-new-share 0 or a preset_brains naming every preset %s leaves none: the present brain does not read it", name, brainPresent, brainPresent)
}
