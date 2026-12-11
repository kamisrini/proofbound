package cli

import "testing"

// Proofbound supports OpenSpec as fully as Spec Kit. The P9, P12 and P13 flow tests build their
// repository with one fixture (newFlowFixWith), which defaults to Spec Kit; these run the same flows
// with an OpenSpec change folder instead: openspec/changes/export with an ADDED requirement, its area
// file beside it, and commits claiming sdd:export. The P8 to P13 demos take PROOFBOUND_DEMO_KIT=openspec
// for the same check end to end.
func TestOpenSpecFlows(t *testing.T) {
	flowFixKit = "openspec"
	t.Cleanup(func() { flowFixKit = "" })
	t.Run("fast lane warranted (P9)", TestCheckCountsFastLane)
	t.Run("declared model in the warranty (P12)", TestWarrantyModelsExport)
	t.Run("behavior lock held (P13)", TestLockHeldFlow)
}
