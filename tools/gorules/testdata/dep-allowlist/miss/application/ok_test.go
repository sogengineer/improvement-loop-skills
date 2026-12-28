package application

import (
	"testing"

	. "github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

func TestOK(t *testing.T) {
	True(t, true)
	require.True(t, true)
	_ = rapid.Check
}
