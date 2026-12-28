//declscope:core

package guards

import "testing"

func TestLedgerPGuards03(t *testing.T) {
	t.Log("P-GUARDS-03")
	TestInstallRulesHoldForAnyExistingSettings(t)
}

func TestLedgerPGuards06(t *testing.T) {
	t.Log("P-GUARDS-06")
	TestInstallRulesHoldForAnyExistingSettings(t)
}

func TestLedgerPGuards07(t *testing.T) {
	t.Log("P-GUARDS-07")
	TestInstallRulesHoldForAnyExistingSettings(t)
}

func TestLedgerPGuards10(t *testing.T) {
	t.Log("P-GUARDS-10")
	TestEveryStepOfInstallKeepsOtherWritersItems(t)
}
