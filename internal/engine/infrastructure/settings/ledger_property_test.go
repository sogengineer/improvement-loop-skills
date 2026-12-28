//declscope:core

package settings

import "testing"

func TestLedgerPLau06(t *testing.T) {
	t.Log("P-LAU-06")
	TestAClaudeLaunchWithAnotherOutputFormatIsRefusedAndOtherLaunchesAreNot(t)
}

func TestLedgerPSof03(t *testing.T) {
	t.Log("P-SOF-03")
	TestTheFallbackSettingReadsAsTheModelDefaultOrOff(t)
}

func TestLedgerPSof08(t *testing.T) {
	t.Log("P-SOF-08")
	TestTheFallbackIsRefusedExactlyWhenItRunsTheSameCliAsTheIndependentReviewEvenBehindAWrapper(t)
}
