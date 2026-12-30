// Setup shared by the tests of this package.

package node

import (
	"os"
	"testing"
)

// The tests must not depend on the home directory of the account that runs
// them. Child processes inherit the same environment.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "galben-node-test-*")
	if err != nil {
		panic(err)
	}
	for _, name := range []string{"HOME", "USERPROFILE", "LOCALAPPDATA"} {
		if err := os.Setenv(name, dir); err != nil {
			panic(err)
		}
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
