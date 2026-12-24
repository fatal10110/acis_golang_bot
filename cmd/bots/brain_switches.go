package main

import "fmt"

// checkBrains refuses a share above 0 for a switch only the new brain reads
// (-demand-worn-grade-share, -demand-near-level-share) when no bot of the run
// can play the new brain: it would be a switch that changes nothing, in a run
// whose `switches=` names it. A bot can play the new brain under -brain new
// and under -brain-new-share above 0; no preset names its own brain yet
// (preset.brainName), so those two settings are every way there is. Both
// commands call it at start, where the preset of a panel bot is not known.
//
// Under -brain-new-share S a bot has the switch with the share S times the
// switch's own: the two draws are independent.
func (s restShares) checkBrains(c brainChoice) error {
	name := s.newOnlyOn()
	if name == "" || c.flag == brainNew || c.share > 0 {
		return nil
	}
	return fmt.Errorf("-%s-share above 0 needs bots on the new brain (-brain %s or -brain-new-share above 0): the present brain does not read it", name, brainNew)
}
