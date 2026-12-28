//go:build unix

//declscope:core

package enginecli

import "testing"

func TestLedgerPStop01(t *testing.T) {
	t.Log("P-STOP-01")
	TestStatusSaysWhetherTheRunnerHoldsTheLoopLock(t)
}
