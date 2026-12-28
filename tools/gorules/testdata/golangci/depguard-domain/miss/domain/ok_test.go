package domain

import (
	"os"
	"testing"
)

func TestOs(t *testing.T) { _ = os.Getpid() }
