//declscope:core

package guardsettings

import "testing"

func TestLedgerPGuards01(t *testing.T) {
	t.Log("P-GUARDS-01")
	TestMergingTwiceAddsNothingMore(t)
	TestMergeCountsEachItemOnceInItsRightKind(t)
}

func TestLedgerPGuards02(t *testing.T) {
	t.Log("P-GUARDS-02")
	TestMergeNeverRemovesOrOverwritesAndNeverChangesItsInput(t)
}

func TestLedgerPGuards04(t *testing.T) {
	t.Log("P-GUARDS-04")
	TestValuesThatPassNeverWidenTheAllowedDirs(t)
	TestValueProblemsTable(t)
}

func TestLedgerPGuards05(t *testing.T) {
	t.Log("P-GUARDS-05")
	TestMergeCountsEachItemOnceInItsRightKind(t)
}

func TestLedgerPGuards08(t *testing.T) {
	t.Log("P-GUARDS-08")
	TestDifferingScopeValuesAlwaysBlockWithLinesToFix(t)
}
