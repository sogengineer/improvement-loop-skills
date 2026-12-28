//declscope:core

package wrap

import "testing"

func TestLedgerPFixguard01(t *testing.T) {
	t.Log("P-FIXGUARD-01")
	TestAHighFixCountsOnlyWithAGuardThatFailsBeforeAndPassesAfter(t)
}

func TestLedgerPFixguard02(t *testing.T) {
	t.Log("P-FIXGUARD-02")
	TestAHighFixCountsOnlyWithAGuardThatFailsBeforeAndPassesAfter(t)
}

func TestLedgerPFixguard03(t *testing.T) {
	t.Log("P-FIXGUARD-03")
	TestALintGuardCountsOnlyWhenTheRuleFiresBeforeAndPassesAfter(t)
}
