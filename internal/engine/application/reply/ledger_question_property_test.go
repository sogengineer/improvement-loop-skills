//declscope:namespace question

package reply

import "testing"

func TestLedgerPQcard01(t *testing.T) {
	t.Log("P-QCARD-01")
	TestAQuestionWithASymbolInAHumanFieldIsRefusedNamingTheWordAndPlainWordsPass(t)
}

func TestLedgerPQcard02(t *testing.T) {
	t.Log("P-QCARD-02")
	TestAQuestionWithAMissingOrEmptyFieldIsRefusedNamingTheFieldAndACompleteOneIsAccepted(t)
}
