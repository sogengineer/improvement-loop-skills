//declscope:core

package check

import "testing"

func TestLedgerPFixguard04(t *testing.T) {
	t.Log("P-FIXGUARD-04")
	TestAFailureCountsForTheRuleOnlyWhenItsNameIsInTheOutput(t)
}

func TestLedgerPFixguard05(t *testing.T) {
	t.Log("P-FIXGUARD-05")
	TestABeforeFailureCountsOnlyWhenTheRuleNamesTheRevertedCode(t)
}
