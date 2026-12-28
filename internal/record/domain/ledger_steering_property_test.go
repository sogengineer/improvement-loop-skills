//declscope:namespace steering

package domain_test

import "testing"

func TestLedgerPSteer04(t *testing.T) {
	t.Log("P-STEER-04")
	TestSteeringChangesNothingButThePublishStart(t)
}
