//declscope:core

package ledger

import "testing"

func TestLedgerPFnd01(t *testing.T) {
	t.Log("P-FND-01")
	TestFindingsJudgeNeedsGuardsThatKillTheRevert(t)
}

func TestLedgerPFnd02(t *testing.T) {
	t.Log("P-FND-02")
	TestSecondOfAKindFailsUnlessAKindWideGuardOfAKindFormKillsEveryRevertOfTheKind(t)
}

func TestLedgerPFnd03(t *testing.T) {
	t.Log("P-FND-03")
	TestClaimedIdsAndAddedIdsMustMatchOtherwiseOnlyFL3FailsWithoutRunningAnyGuard(t)
}

func TestLedgerPFnd04(t *testing.T) {
	t.Log("P-FND-04")
	TestABrokenOrWeakenedLedgerFailsBeforeAnyGuardRuns(t)
}

func TestLedgerPFnd05(t *testing.T) {
	t.Log("P-FND-05")
	TestMovingTheRevertOfAnEntryOfBaseRerunsItsGuardAgainstTheNewMutants(t)
}

func TestLedgerPFnd06(t *testing.T) {
	t.Log("P-FND-06")
	TestARevertFailsWhenItMissesTheLocationHitsATestOrAGateOrCopiesAnotherEntry(t)
}

func TestLedgerPFnd07(t *testing.T) {
	t.Log("P-FND-07")
	TestAnEntryWhoseLocationCannotCarryAGuardFailsWithFL7AndItsGuardsAreNeverRun(t)
}
