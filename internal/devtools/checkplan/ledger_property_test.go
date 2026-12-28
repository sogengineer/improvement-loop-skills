//declscope:core

package checkplan

import "testing"

func TestLedgerPCache01(t *testing.T) {
	t.Log("P-CACHE-01")
	TestDecideRunsAgainWhenAnyOneInputChangesAndSkipsWhenNothingChanged(t)
}

func TestLedgerPCache02(t *testing.T) {
	t.Log("P-CACHE-02")
	TestPassedUnitsAreKeptButFailedOrMovedUnitsAreNeverKept(t)
}

func TestLedgerPCache04(t *testing.T) {
	t.Log("P-CACHE-04")
	TestSpecInputsFollowExtendsInstanceAndTheConfigurationTransitively(t)
}

func TestLedgerPCache05(t *testing.T) {
	t.Log("P-CACHE-05")
	TestLintNamesExactlyTheInputsThatDoNotSelectTheHeavyCheck(t)
}

func TestLedgerPCache07(t *testing.T) {
	t.Log("P-CACHE-07")
	TestTreeUnitRunsAgainWhenAnyOneOfItsInputsChanges(t)
}

func TestLedgerPCache08(t *testing.T) {
	t.Log("P-CACHE-08")
	TestForcedAllOnlyForAnEmptyDiffAnAllGroupOrAChangeOfTheTableShape(t)
}

func TestLedgerPCache09(t *testing.T) {
	t.Log("P-CACHE-09")
	TestTreeDecisionsRunWhatARunningCheckNeedsBuiltOrInstalled(t)
}

func TestLedgerPCache10(t *testing.T) {
	t.Log("P-CACHE-10")
	TestUsedCachesSurviveThePruneWhileUnusedOldOnesAreRemoved(t)
	TestRunsLogKeepsOnlyTheNewestLines(t)
}

func TestLedgerPCache11(t *testing.T) {
	t.Log("P-CACHE-11")
	TestSelectedChecksAreClosedUnderRequiresAndTheInstallerOfUsedDependencies(t)
}

func TestLedgerPImpact01(t *testing.T) {
	t.Log("P-IMPACT-01")
	TestRealTableNamesTheFilesWithoutARowExactlyAndSelectsTheImpactCheckForAnyDiff(t)
}

func TestLedgerPImpact02(t *testing.T) {
	t.Log("P-IMPACT-02")
	TestRealTableSelectsTheImpactAndQuarantineChecksFirstAndLosesNoRowOrTrigger(t)
}

func TestLedgerPImpact03(t *testing.T) {
	t.Log("P-IMPACT-03")
	TestQuarantineNeverPassesOrGrowsBeyondItsLimits(t)
}
