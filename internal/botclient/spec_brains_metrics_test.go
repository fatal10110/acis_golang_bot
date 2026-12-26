package botclient_test

// The brain's counters on the new brain: TestSpecBrainMetrics, which waited on the kernel's walk
// tag (docs/new-brain.md section 2) until the tag was dropped (spec_process_test.go), and the
// counters it does not move (spec_metrics_rest_test.go).
func init() {
	registerSpecs(TestSpecBrainMetrics, TestSpecMetricPaced, TestSpecMetricNavDoorReplan,
		TestSpecMetricStoreSessionBuy, TestSpecMetricStoreSessionManufacture, TestSpecMetricStoreSell,
		TestSpecMetricMarketPeek, TestSpecMetricDuels, TestSpecMetricPvPInterrupt)
}
