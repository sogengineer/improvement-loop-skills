//declscope:core

package agent

import "testing"

func TestLedgerPLau03(t *testing.T) {
	t.Log("P-LAU-03")
	TestUsageAndTheEndComeOnlyFromTheResultLineHoweverProgressLinesAreMixed(t)
	TestAnEndWithoutAResultLineIsAUsageLimitOnlyWhenTheProgressTextSaysSoNotTheReadCode(t)
}

func TestLedgerPLau04(t *testing.T) {
	t.Log("P-LAU-04")
	TestThePromptReachesTheAgentOnStandardInputAndTheModelIsPassed(t)
}

func TestLedgerPSof06(t *testing.T) {
	t.Log("P-SOF-06")
	TestTheModelIsNeverStackedOnALaunchThatNamesOneAndIsAddedOtherwise(t)
}
