//declscope:namespace figure

package metrics_test

import "testing"

func TestLedgerPMetric01(t *testing.T) {
	t.Log("P-METRIC-01")
	TestTheGapsAreExactlyTheRunEndsWithoutTokensWithOrWithoutAReasonAndTheTokensCountOnlyRealRows(t)
}

func TestLedgerPMetric02(t *testing.T) {
	t.Log("P-METRIC-02")
	TestTheFiguresDoNotDependOnTheOrderTheRowsAreGiven(t)
}

func TestLedgerPMetric05(t *testing.T) {
	t.Log("P-METRIC-05")
	TestAThemeIsUntouchedExactlyWhenNoHumanActionCameBeforeItsPullRequest(t)
}

func TestLedgerPMetric10(t *testing.T) {
	t.Log("P-METRIC-10")
	TestAnAnsweredRowWithNoTextIsNotAHumanAnswer(t)
}
