package datapack

import (
	"os"
	"testing"
)

// TestShippedMinionPassiveSizing sizes the spots with a passive master whose
// minion is aggressive (#1315). The shipped datapack has none: every
// template with privates is aggressive but one Folk and five raid bosses,
// which Spots leaves out, so every minion a spot spawns belongs to an
// aggressive master and is already in Spot.Minions. The test fails the day a
// datapack has one, since such a minion then draws on a bot that no fact of
// the spot counts: it would be a Mob of its own, with its aggro range, clan
// range and run speed in the pack facts. It also logs how many spawn rows,
// masters and spots there would be, and over all makers, as a neighbor
// maker's index sees them, so a zero is a finding and not a blind spot.
func TestShippedMinionPassiveSizing(t *testing.T) {
	if os.Getenv("BOT_DATAPACK_XML") == "" {
		t.Skip("BOT_DATAPACK_XML not set")
	}
	dp, err := shippedDatapack()
	if err != nil {
		t.Fatal(err)
	}
	rows, masters, spots, noMaster, withMaster, total := 0, map[int32]bool{}, 0, 0, 0, 0
	minions := map[int32]bool{}
	// Controls: the pass does see privates, so a zero above is a finding and
	// not a blind spot. Over every maker, spot or not, which is also what a
	// neighboring maker's index sees.
	passiveWithMinions, aggressiveWithMinions, aggressiveMinions, anyRows := 0, 0, 0, 0
	for _, m := range dp.Spawnlist.Makers {
		for _, sp := range m.Spawns {
			npc, ok := dp.NPCs[sp.NPCID]
			if !ok || npc.Type != "Monster" || sp.Total <= 0 {
				continue
			}
			privates := sp.Privates
			if len(privates) == 0 {
				privates = npc.Privates
			}
			has := false
			for _, pr := range privates {
				mn, ok := dp.NPCs[pr.NPCID]
				if !ok || mn.Type != "Monster" {
					continue
				}
				has = true
				if mn.AggroRange > 0 {
					aggressiveMinions++
					if npc.AggroRange <= 0 {
						anyRows++
					}
				}
			}
			switch {
			case has && npc.AggroRange > 0:
				aggressiveWithMinions++
			case has:
				passiveWithMinions++
			}
		}
	}
	tplPassive, tplAll, tplPassiveTypes := 0, 0, map[string]int{}
	for _, n := range dp.NPCs {
		if len(n.Privates) == 0 {
			continue
		}
		tplAll++
		if n.AggroRange <= 0 {
			tplPassive++
			tplPassiveTypes[n.Type]++
		}
	}
	t.Logf("templates with privates=%d, passive ones=%d by type %v", tplAll, tplPassive, tplPassiveTypes)
	t.Logf("all makers: spawn rows of passive masters with monster minions=%d, of aggressive masters=%d; aggressive minion rows=%d (of passive masters %d)",
		passiveWithMinions, aggressiveWithMinions, aggressiveMinions, anyRows)
	for _, m := range dp.Spawnlist.Makers {
		s, ok := dp.spot(m)
		if !ok {
			continue
		}
		total++
		found := false
		for _, sp := range m.Spawns {
			npc, ok := dp.NPCs[sp.NPCID]
			if !ok || npc.Type != "Monster" || npc.AggroRange > 0 || questMob(npc, sp) || sp.Total <= 0 {
				continue
			}
			privates := sp.Privates
			if len(privates) == 0 {
				privates = npc.Privates
			}
			for _, pr := range privates {
				mn, ok := dp.NPCs[pr.NPCID]
				if !ok || mn.Type != "Monster" || mn.AggroRange <= 0 {
					continue
				}
				rows++
				masters[sp.NPCID] = true
				minions[pr.NPCID] = true
				found = true
				t.Logf("maker %s: passive master %d (level %d) x%d, aggressive minion %d (level %d, aggro %d clan %d run %.0f); spot aggressive=%d aggro=%d clan=%d run=%.0f",
					m.Name, sp.NPCID, npc.Level, sp.Total, pr.NPCID, mn.Level, mn.AggroRange, mn.ClanRange, mn.RunSpeed, s.Aggressive, s.AggroRange, s.ClanRange, s.RunSpeed)
			}
		}
		if found {
			spots++
			if s.Aggressive == 0 {
				noMaster++
			} else {
				withMaster++
			}
		}
	}
	t.Logf("spots=%d with a passive master's aggressive minion=%d (rows %d, masters %d, minion kinds %d); of them no aggressive master of their own %d, aggressive masters too %d",
		total, spots, rows, len(masters), len(minions), noMaster, withMaster)
	if spots != 0 || anyRows != 0 {
		t.Errorf("the shipped datapack has a passive master with an aggressive minion (%d spots, %d rows over all makers): count such a minion as a threat of its own; see #1315", spots, anyRows)
	}
}
