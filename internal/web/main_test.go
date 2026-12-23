package web

import (
	"os"
	"testing"

	"legkyi/internal/platform"
)

// Password hashing at the production work factor was 94 % of this package's test time. Tests that check the work
// factor itself switch it back with platform.SetTestIterations(0).
func TestMain(m *testing.M) {
	platform.SetTestIterations(2000)
	os.Exit(m.Run())
}
