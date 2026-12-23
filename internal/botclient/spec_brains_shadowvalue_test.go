package botclient_test

// The shadow weapon's value specs (spec_shadowvalue_test.go) the new brain passes: the
// rental and the gear rule with the model's data, tagged "multisell, gear" like the
// specs of spec_brains_multisell_test.go.
func init() {
	registerSpecs(
		TestSpecShadowValueNoLoop,
		TestSpecShadowValueRental,
		TestSpecShadowValueWeaponGatedStep,
	)
}
