//declscope:core

package stepcli

import "testing"

func TestLedgerPLau01(t *testing.T) {
	t.Log("P-LAU-01")
	TestALaunchThatIsNotClaudeKeepsItsWordsUnchanged(t)
	TestAClaudeLaunchAlwaysEndsWithStreamJsonAndOneVerboseWhateverTheCommandAlreadyWrites(t)
}
