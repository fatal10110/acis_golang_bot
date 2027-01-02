package botclient

// The weapon of the shot stock spec (#1725): a D blunt of two soulshots.
const ShotStockWeapon int32 = 9131

// SetShotStockWeapon puts ShotStockWeapon in m's weapons.
func SetShotStockWeapon(m *TravelMap) {
	m.weapons = map[int32]weapon{ShotStockWeapon: {grade: 1, soulshots: 2, atkSpd: 379}}
}
