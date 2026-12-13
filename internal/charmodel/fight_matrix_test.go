package charmodel

import (
	"testing"
	"time"

	"github.com/fatal10110/acis_golang_bot/internal/datapack"
)

var (
	matrixSquire14 = Profile{MaxHP: 520, MaxMP: 100, PAtk: 7, PAtkSpd: 416, MAtkSpd: 333, Accuracy: 46, Evasion: 46, PDef: 99, RunSpeed: 100}
	matrixWolves   = []datapack.Mob{
		{Level: 10, Count: 5, Combat: datapack.Combat{HP: 163, PAtk: 21, PDef: 55, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}},
		{Level: 12, Count: 5, Combat: datapack.Combat{HP: 199, PAtk: 25.2, PDef: 60, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}},
	}
	matrixHurt14 = Profile{MaxHP: 385, MaxMP: 100, PAtk: 7, PAtkSpd: 416, MAtkSpd: 333, Accuracy: 46, Evasion: 46, PDef: 86, RunSpeed: 100}
	matrixOrcs   = []datapack.Mob{
		{Level: 8, Count: 3, Combat: datapack.Combat{HP: 125, PAtk: 15.12, PDef: 55, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}},
		{Level: 10, Count: 4, Combat: datapack.Combat{HP: 163, PAtk: 18.48, PDef: 61, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}},
		{Level: 11, Count: 4, Combat: datapack.Combat{HP: 185, PAtk: 19.32, PDef: 70, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}},
	}
	matrixSquire6 = Profile{MaxHP: 221, MaxMP: 100, PAtk: 6, PAtkSpd: 416, MAtkSpd: 333, Accuracy: 38, Evasion: 38, PDef: 79, RunSpeed: 100}
	matrixToads27 = []datapack.Mob{
		{Level: 5, Count: 5, Combat: datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}},
	}
	matrixWeak6   = Profile{MaxHP: 221, MaxMP: 100, PAtk: 2, PAtkSpd: 170, MAtkSpd: 333, Accuracy: -1, Evasion: -1, PDef: 42, RunSpeed: 100}
	matrixToads28 = []datapack.Mob{
		{Level: 5, Count: 4, Combat: datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}},
	}
	matrixMystic1  = Profile{MaxHP: 98, MaxMP: 100, PAtk: 3, PAtkSpd: 333, MAtkSpd: 333, Accuracy: 29, Evasion: 29, PDef: 54, RunSpeed: 100}
	matrixToadsLow = []datapack.Mob{
		{Level: 2, Count: 5, Combat: datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}},
	}
	matrixPhysical          = Attack{Power: 1200, HitTime: 2 * time.Second, Reuse: 13 * time.Second, MPCost: 44}
	matrixSquire14MAtk6     = Profile{MaxHP: 520, MaxMP: 100, PAtk: 7, MAtk: 6, PAtkSpd: 416, MAtkSpd: 333, Accuracy: 46, Evasion: 46, PDef: 99, RunSpeed: 100}
	matrixNuke              = Attack{Magic: true, Power: 52, HitTime: 4 * time.Second, Reuse: 6 * time.Second, MPCost: 35}
	matrixSquire14MAtk300   = Profile{MaxHP: 520, MaxMP: 100, PAtk: 7, MAtk: 300, PAtkSpd: 416, MAtkSpd: 333, Accuracy: 46, Evasion: 46, PDef: 99, RunSpeed: 100}
	matrixZero              = Profile{MaxMP: 100, MAtkSpd: 333, RunSpeed: 100}
	matrixWolvesAndUnjudged = []datapack.Mob{
		{Level: 10, Count: 5, Combat: datapack.Combat{HP: 163, PAtk: 21, PDef: 55, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}},
		{Level: 12, Count: 5, Combat: datapack.Combat{HP: 199, PAtk: 25.2, PDef: 60, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}},
		{Level: 10, Combat: datapack.Combat{HP: 163, PAtk: 21, PDef: 55, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}},
		{Level: 10, Count: 3, Combat: datapack.Combat{PAtk: 10, PDef: 40}},
		{Level: 10, Count: 3, Combat: datapack.Combat{HP: 100, PAtk: 10}},
	}
	matrixHarmless = []datapack.Mob{
		{Level: 10, Count: 4, Combat: datapack.Combat{HP: 163, PDef: 55, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}},
	}
	matrixUnjudged = []datapack.Mob{
		{Level: 10, Combat: datapack.Combat{HP: 163, PAtk: 21, PDef: 55, AtkSpd: 247.42, Crit: 1, STR: 40, CON: 43, DEX: 30}},
		{Level: 10, Count: 3, Combat: datapack.Combat{PAtk: 10, PDef: 40}},
		{Level: 10, Count: 3, Combat: datapack.Combat{HP: 100, PAtk: 10}},
	}
	matrixKai           = Profile{MaxHP: 1100, PAtk: 260, MAtk: 152, PAtkSpd: 300, MAtkSpd: 333, Critical: 44, Accuracy: 74, Evasion: 74, PDef: 210, MDef: 202}
	matrixSummonedKai   = Profile{MaxHP: 1660, PAtk: 311, MAtk: 152, PAtkSpd: 278, MAtkSpd: 333, Critical: 44, Accuracy: 74, Evasion: 74, PDef: 215, MDef: 202}
	matrixIdleKai       = Profile{MaxHP: 1100, MAtk: 152, PAtkSpd: 300, MAtkSpd: 333, Critical: 44, Accuracy: 74, Evasion: 74, PDef: 210, MDef: 202}
	matrixHurt14MAtk300 = Profile{MaxHP: 385, MaxMP: 100, PAtk: 7, MAtk: 300, PAtkSpd: 416, MAtkSpd: 333, Accuracy: 46, Evasion: 46, PDef: 86, RunSpeed: 100}
	matrixHealerMember  = Profile{MaxHP: 296, PAtk: 1, MAtk: 9, PAtkSpd: 303, MAtkSpd: 333, Critical: 40, Accuracy: 41, Evasion: 41, PDef: 55, MDef: 62, RunSpeed: 121.2, WeightLimit: 67620, STR: 22, DEX: 21}
	matrixPackToads     = []datapack.Mob{
		{NPCID: 20121, Level: 7, Count: 5, Combat: datapack.Combat{HP: 80, PAtk: 10.92, PDef: 48, AtkSpd: 247.42, Crit: 8, STR: 40, CON: 43, DEX: 30}},
	}
	matrixFighterMember = Profile{MaxHP: 201, PAtk: 4, MAtk: 1, PAtkSpd: 330, MAtkSpd: 213, Critical: 44, Accuracy: 37, Evasion: 37, PDef: 67, MDef: 56, RunSpeed: 126.50000000000001, WeightLimit: 109020, STR: 40, DEX: 30}
	matrixBrutes        = []datapack.Mob{
		{NPCID: 20121, Level: 7, Count: 5, Combat: datapack.Combat{HP: 1500, PAtk: 60, PDef: 90, AtkSpd: 247.42, Crit: 4, STR: 40, CON: 43, DEX: 30}},
	}
	matrixSorcererMember   = Profile{MaxHP: 691, MaxMP: 520, PAtk: 2, MAtk: 14, PAtkSpd: 303, MAtkSpd: 333, Critical: 40, Accuracy: 67, Evasion: 67, PDef: 69, MDef: 78, RunSpeed: 121.2, WeightLimit: 67620, STR: 22, DEX: 21}
	matrixShamanMember     = Profile{MaxHP: 466, PAtk: 3, MAtk: 6, PAtkSpd: 312, MAtkSpd: 259, Critical: 41, Accuracy: 49, Evasion: 49, PDef: 58, MDef: 67, RunSpeed: 125.84, WeightLimit: 75900, STR: 27, DEX: 24}
	matrixNoHPMember       = Profile{PAtk: 8, MAtk: 3, PAtkSpd: 330, MAtkSpd: 213, Critical: 44, Accuracy: 113, Evasion: 113, PDef: 122, MDef: 102, RunSpeed: 126.50000000000001, WeightLimit: 109020, STR: 40, DEX: 30}
	matrixShortTableMember = Profile{PAtk: 4, MAtk: 1, PAtkSpd: 330, MAtkSpd: 213, Critical: 44, Accuracy: 38, Evasion: 38, PDef: 68, MDef: 57, RunSpeed: 126.50000000000001, WeightLimit: 109020, STR: 40, DEX: 30}
	matrixFighter          = CrewAttacker{Profile: Profile{PAtk: 4, MAtk: 1, PAtkSpd: 330, MAtkSpd: 213, Critical: 44, Accuracy: 46, Evasion: 46, PDef: 74, MDef: 61, RunSpeed: 126.50000000000001, WeightLimit: 109020, STR: 40, DEX: 30}}
	matrixCaster           = CrewAttacker{Profile: Profile{MaxHP: 490, MaxMP: 520, PAtk: 2, MAtk: 14, PAtkSpd: 303, MAtkSpd: 333, Critical: 40, Accuracy: 67, Evasion: 67, PDef: 69, MDef: 78, RunSpeed: 121.2, WeightLimit: 67620, STR: 22, DEX: 21}, Step: Attack{Magic: true, Power: 52, HitTime: 4 * time.Second, Reuse: 6 * time.Second, MPCost: 35}}
)

// matrixHealer is the crews' healer, a human mystic, with mp left.
func matrixHealer(mp float64) CrewHealer {
	return CrewHealer{
		Profile: Profile{PAtk: 1, MAtk: 9, PAtkSpd: 303, MAtkSpd: 333, Critical: 40, Accuracy: 41, Evasion: 41, PDef: 55, MDef: 62, RunSpeed: 121.2, WeightLimit: 67620, STR: 22, DEX: 21},
		Heals: []Heal{
			{Power: 83, MAtk: true, HitTime: 5 * time.Second, Reuse: 10 * time.Second, MPCost: 17},
		},
		MP: mp,
	}
}

// matrixShaman is the crews' Orc Shaman, with mp left.
func matrixShaman(mp float64) CrewHealer {
	return CrewHealer{
		Profile: Profile{PAtk: 3, MAtk: 6, PAtkSpd: 312, MAtkSpd: 259, Critical: 41, Accuracy: 49, Evasion: 49, PDef: 58, MDef: 67, RunSpeed: 125.84, WeightLimit: 75900, STR: 27, DEX: 24},
		Heals: []Heal{
			{Power: 180, HitTime: 7 * time.Second, Reuse: 20 * time.Second, MPCost: 59},
		},
		MP: mp,
	}
}

// TestPackFightMatrix holds PackFight to the numbers the fit gave before it
// was a function of its own. Its rows are cases picked from the matrices of
// spots, bot profiles, kill steps, margins, crews, servitors and potions that
// #1099 and #1100 compared the old bodies of botclient's packFight and
// memberDie over, and each kill, die and ok is what the old body gave, bit
// for bit. memberDie returned no kill time, so a member row's kill is what
// PackFight gave when its old body was deleted. The last rows are members, as
// memberDie judges them: no margin, potions or crew.
func TestPackFightMatrix(t *testing.T) {
	fighters := []CrewAttacker{matrixFighter}
	casters := []CrewAttacker{matrixCaster}
	healers := []CrewHealer{matrixHealer(300)}
	spent := []CrewHealer{matrixHealer(0)}
	shamans := []CrewHealer{matrixShaman(400)}
	// The full crew: all its Damage members and healers.
	attackers := []CrewAttacker{matrixFighter, matrixCaster, matrixFighter}
	allHealers := []CrewHealer{matrixHealer(300), matrixShaman(137), matrixHealer(61)}
	tests := []struct {
		name      string
		in        FightInput
		kill, die float64
		ok        bool
	}{
		{name: "melee on the wolves", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694}, kill: 38.074706138500005, die: 53.4504916325, ok: true},
		{name: "a hurt bot on the orcs", in: FightInput{Self: matrixHurt14, Targets: matrixOrcs, Threats: matrixOrcs, Margin: 2, Fights: 4.502868730164552}, kill: 36.444800891545455, die: 45.08999649453198, ok: true},
		{name: "a level 6 on the toads", in: FightInput{Self: matrixSquire6, Targets: matrixToads27, Threats: matrixToads27, Margin: 1, Fights: 5}, kill: 16.007905138, die: 36.272821047, ok: true},
		{name: "a weak level 6 on the toads", in: FightInput{Self: matrixWeak6, Targets: matrixToads28, Threats: matrixToads28, Margin: 2, Fights: 4}, kill: 360.818181818, die: 17.316500463, ok: true},
		{name: "a level 1 mystic on the low toads", in: FightInput{Self: matrixMystic1, Targets: matrixToadsLow, Threats: matrixToadsLow, Margin: 2, Fights: 2}, kill: 43.977272727, die: 10.770279186000002, ok: true},
		{name: "a physical skill", in: FightInput{Self: matrixSquire14, Step: matrixPhysical, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694}, kill: 1.7599727214999998, die: 53.4504916325, ok: true},
		{name: "a weak nuke", in: FightInput{Self: matrixSquire14MAtk6, Step: matrixNuke, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694}, kill: 0.147787261, die: 53.4504916325, ok: true},
		{name: "a strong nuke", in: FightInput{Self: matrixSquire14MAtk300, Step: matrixNuke, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694}, kill: 0.020900274500000003, die: 53.4504916325, ok: true},
		{name: "no travel map, no skill known", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694}, kill: 38.074706138500005, die: 53.4504916325, ok: true},
		{name: "a skill the bot cannot price", in: FightInput{Self: matrixSquire14, Unpriced: true, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694}},
		{name: "no stats yet", in: FightInput{Self: matrixZero, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694}},
		{name: "unjudged monsters among the wolves", in: FightInput{Self: matrixSquire14, Targets: matrixWolvesAndUnjudged, Threats: matrixWolvesAndUnjudged, Margin: 2, Fights: 4.916010726450694}, kill: 38.074706138500005, die: 53.4504916325, ok: true},
		{name: "monsters of no P.Atk, which the server holds at 1", in: FightInput{Self: matrixSquire14, Targets: matrixHarmless, Threats: matrixHarmless, Margin: 2, Fights: 4.916010726450694}, kill: 31.527772519, die: 1152.879303273, ok: true},
		{name: "only monsters to judge nothing by", in: FightInput{Self: matrixSquire14, Targets: matrixUnjudged, Threats: matrixUnjudged, Margin: 2, Fights: 4.916010726450694}},
		{name: "no monsters", in: FightInput{Self: matrixSquire14, Margin: 2, Fights: 4.916010726450694}},
		{name: "Kai out", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, Servitor: &matrixKai}, kill: 1.2856334485, die: 53.4504916325, ok: true},
		{name: "Kai summonable", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, Servitor: &matrixSummonedKai}, kill: 1.163807571, die: 53.4504916325, ok: true},
		{name: "Kai out, dealing no damage", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, Servitor: &matrixIdleKai}, kill: 38.074706137999996, die: 53.4504916325, ok: true},
		{name: "3 potions", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, PotionHP: 672.7, PotionRate: 24.3}, kill: 38.074706138500005, die: 67.51604964830209, ok: true},
		{name: "500 potions", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, PotionHP: 111892.2, PotionRate: 24.3}, kill: 38.074706138500005, die: 243.65516783764892, ok: true},
		{name: "500 potions, margin 0", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Fights: 4.916010726450694, PotionHP: 111892.2, PotionRate: 24.3}, kill: 38.074706138500005, die: 53.4504916325, ok: true},
		{name: "500 potions, margin 1", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 1, Fights: 4.916010726450694, PotionHP: 111892.2, PotionRate: 24.3}, kill: 38.074706138500005, die: 148.55282973507445, ok: true},
		{name: "500 potions, margin 3.5", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 3.5, Fights: 4.916010726450694, PotionHP: 111892.2, PotionRate: 24.3}, kill: 38.074706138500005, die: 386.3086749915106, ok: true},
		{name: "potions over a sparse pack", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 10, PotionHP: 672.7, PotionRate: 24.3}, kill: 38.074706138500005, die: 60.36513504041976, ok: true},
		{name: "potions with no aggressive monster kept", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, PotionHP: 672.7, PotionRate: 24.3}, kill: 38.074706138500005, die: 122.5969257116976, ok: true},
		{name: "a healer", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, Healers: healers}, kill: 38.074706138500005, die: 84.01960984136375, ok: true},
		{name: "a healer with no MP", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, Healers: spent}, kill: 38.074706138500005, die: 53.4504916325, ok: true},
		{name: "a Damage fighter", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, Attackers: fighters}, kill: 25.851147762, die: 53.4504916325, ok: true},
		{name: "a Damage caster", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, Attackers: casters}, kill: 0.0965029425, die: 53.4504916325, ok: true},
		{name: "an Orc Shaman", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, Healers: shamans}, kill: 38.074706138500005, die: 76.03232998104504, ok: true},
		{name: "a full crew", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 2, Fights: 4.916010726450694, Attackers: attackers, Healers: allHealers}, kill: 0.0962709625, die: 53.92944191287093, ok: true},
		{name: "a full crew, potions over a sparse pack", in: FightInput{Self: matrixSquire14, Targets: matrixWolves, Threats: matrixWolves, Margin: 3.5, Fights: 10, Attackers: attackers, Healers: allHealers, PotionHP: 672.7, PotionRate: 24.3}, kill: 0.0962709625, die: 55.13027839225737, ok: true},
		{name: "a strong nuke, Kai, potions and a full crew", in: FightInput{Self: matrixHurt14MAtk300, Step: matrixNuke, Targets: matrixOrcs, Threats: matrixOrcs, Margin: 3.5, Fights: 4.502868730164552, Servitor: &matrixKai, Attackers: attackers, Healers: allHealers, PotionHP: 111892.2, PotionRate: 24.3}, kill: 0.015066777545454546, die: 45.3895333923059, ok: true},
		{name: "a physical skill, Kai, potions and a full crew", in: FightInput{Self: matrixSquire14, Step: matrixPhysical, Targets: matrixToads27, Threats: matrixToads27, Margin: 1, Fights: 5, Servitor: &matrixKai, Attackers: attackers, Healers: allHealers, PotionHP: 672.7, PotionRate: 24.3}, kill: 0.036626457, die: 131.16916654190788, ok: true},
		{name: "a member healer on the toads", in: FightInput{Self: matrixHealerMember, Targets: matrixPackToads, Threats: matrixPackToads}, kill: 127.045826513, die: 34.609919549, ok: true},
		{name: "a member fighter on the brutes", in: FightInput{Self: matrixFighterMember, Targets: matrixBrutes, Threats: matrixBrutes}, kill: 1115.894163307, die: 4.747316633, ok: true},
		{name: "a member sorcerer on the wolves", in: FightInput{Self: matrixSorcererMember, Targets: matrixWolves, Threats: matrixWolves}, kill: 171.973116169, die: 98.74745536552908, ok: true},
		{name: "a member Orc Shaman on the orcs", in: FightInput{Self: matrixShamanMember, Targets: matrixOrcs, Threats: matrixOrcs}, kill: 108.00168537472727, die: 39.71552891772103, ok: true},
		{name: "a member past its class HP table", in: FightInput{Self: matrixNoHPMember, Targets: matrixWolves, Threats: matrixWolves}},
		{name: "a member past a short HP table", in: FightInput{Self: matrixShortTableMember, Targets: matrixPackToads, Threats: matrixPackToads}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, ok := PackFight(tt.in)
			if ok != tt.ok || f.Kill != tt.kill || f.Die != tt.die {
				t.Errorf("PackFight = %v, %v, %v; want %v, %v, %v", f.Kill, f.Die, ok, tt.kill, tt.die, tt.ok)
			}
		})
	}
}
