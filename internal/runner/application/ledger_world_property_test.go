//declscope:namespace world

package application_test

import "testing"

func TestLedgerPSof19(t *testing.T) {
	t.Log("P-SOF-19")
	TestNoRunStartsWhileItsLaneWaitsForTheUsageLimitOrTheLoopIsStopped(t)
}

func TestLedgerPStop02(t *testing.T) {
	t.Log("P-STOP-02")
	TestRunnerFinishesOnlyWhenTheEngineIsOverAndNoNumberIsOpen(t)
}

func TestLedgerPStop03(t *testing.T) {
	t.Log("P-STOP-03")
	TestAHaltAtAnyMomentEndsTheRunnerOnlyAfterEveryNumberIsClosedAndThenAlways(t)
}

func TestLedgerPStop04(t *testing.T) {
	t.Log("P-STOP-04")
	TestARetriedLaneIsNotEscalatedAgainBeforeItRunsAgain(t)
}

func TestLedgerPStop06(t *testing.T) {
	t.Log("P-STOP-06")
	TestRunnerNotifiesEachYourTurnLineOnceAcrossRestarts(t)
}

func TestLedgerPStop08(t *testing.T) {
	t.Log("P-STOP-08")
	TestRunnerNotifiesEachYourTurnLineOnceAcrossRestarts(t)
}

func TestLedgerPStop12(t *testing.T) {
	t.Log("P-STOP-12")
	TestAReplyAfterTheLeaseReachesTheRecordWithoutAHuman(t)
}

func TestLedgerPStop24(t *testing.T) {
	t.Log("P-STOP-24")
	TestIssueUsesTheStepLease(t)
}
