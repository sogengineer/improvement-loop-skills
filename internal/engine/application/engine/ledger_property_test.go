//declscope:core

package engine

import "testing"

func TestLedgerPSof01(t *testing.T) {
	t.Log("P-SOF-01")
	TestAReviewAtTheLimitMovesToTheFallbackSeatAtOnceAndBackToTheIndependentSeatAfterAWait(t)
}

func TestLedgerPSof02(t *testing.T) {
	t.Log("P-SOF-02")
	TestAReviewAtTheLimitMovesToTheFallbackSeatAtOnceAndBackToTheIndependentSeatAfterAWait(t)
}

func TestLedgerPSof04(t *testing.T) {
	t.Log("P-SOF-04")
	TestThePullNameTheFallbackOnlyWhenThisThemeActuallyRanAReviewThereThisRound(t)
}

func TestLedgerPSof05(t *testing.T) {
	t.Log("P-SOF-05")
	TestOnlyTheReviewStepEverGetsTheFallbackSeatAndModel(t)
}

func TestLedgerPSof11(t *testing.T) {
	t.Log("P-SOF-11")
	TestThePullNameTheFallbackOnlyWhenThisThemeActuallyRanAReviewThereThisRound(t)
}

func TestLedgerPSlice10(t *testing.T) {
	t.Log("P-SLICE-10")
	TestTheImplementBriefNamesEveryConflictedFileAndHasNoSectionWithoutOne(t)
}

func TestLedgerPSlice11(t *testing.T) {
	t.Log("P-SLICE-11")
	TestTheBriefCopiesTheHumanAnswerFromTheRecordAndNeverARowWithNoAnswerText(t)
}
