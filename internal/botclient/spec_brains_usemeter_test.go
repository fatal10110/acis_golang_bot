package botclient_test

// The specs of the use meter the new brain passes: those whose "Features:" tags
// are all on it with the outcome, combat and the kernel (the feature is
// internal/brain/usemeter, entered by internal/brain/feature_usemeter.go).
func init() {
	registerSpecs(
		TestSpecOutcomeRecord,
		TestSpecOrderMeterBeforeApply,
		TestSpecOrderMeterBeforeCombatState,
		TestSpecOrderMeterBeforeStayEnd,
	)
}
