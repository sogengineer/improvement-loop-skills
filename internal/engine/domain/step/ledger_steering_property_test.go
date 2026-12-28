//declscope:namespace steering

package step_test

import "testing"

func TestLedgerPSteer01(t *testing.T) {
	t.Log("P-STEER-01")
	TestEverySteeringIsTakenReviewedAndAcceptedBeforePublish(t)
}

func TestLedgerPSteer02(t *testing.T) {
	t.Log("P-STEER-02")
	TestSteeringFixesNeverOutnumberTheSteeringThatArrived(t)
}

func TestLedgerPSteer03(t *testing.T) {
	t.Log("P-STEER-03")
	TestARecordWithoutSteeringIsSurveyedAsBefore(t)
}

func TestLedgerPSteer05(t *testing.T) {
	t.Log("P-STEER-05")
	TestOnlyTheSteeringAStartedRunSawBecomesACriterion(t)
}
