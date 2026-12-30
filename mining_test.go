// Signing seed, payout address and categories of mining errors.

package node

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"galben.org/node/internal/block"
	"galben.org/node/internal/identity"
	"galben.org/node/internal/ledger"
	"galben.org/node/internal/poas/pow"
	"galben.org/node/internal/protocol"
	"galben.org/node/internal/state"
	"galben.org/node/internal/storage/blockfile"
	"galben.org/node/internal/storage/disk"
	"galben.org/node/internal/validation"
)

func TestMiningSigner(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mining.seed")
	k, err := miningSigner(dir)
	if err != nil {
		t.Fatal(err)
	}
	again, err := miningSigner(dir)
	if err != nil || k.PublicKey() != again.PublicKey() {
		t.Fatal("signer identity was not preserved", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != identity.SeedSize {
		t.Fatal(info, err)
	}
	if runtime.GOOS != "windows" {
		if info.Mode().Perm() != 0600 {
			t.Fatal("insecure signer permissions")
		}
		if err := os.Chmod(path, 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := miningSigner(dir); err == nil {
			t.Fatal("insecure signer loaded")
		}
		if err := os.Chmod(path, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := miningSigner(dir); err == nil {
		t.Fatal("malformed seed loaded")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "other")
	if err := os.WriteFile(target, make([]byte, identity.SeedSize), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err == nil {
		if _, err := miningSigner(dir); err == nil {
			t.Fatal("symlink signer loaded")
		}
	}
}

func TestMiningAddress(t *testing.T) {
	a, err := identity.EncodeAddress(identity.Address{42})
	if err != nil || ValidateMiningAddress(a) != nil || ValidateMiningAddress("invalid") == nil {
		t.Fatal("payout validation failed", err)
	}
}

func TestMiningBuildCause(t *testing.T) {
	for _, x := range []struct {
		err    error
		cause  string
		normal bool
	}{
		{miningNotReadyError{"waiting_for_sync"}, "waiting_for_sync", true},
		{protocol.ErrBeforeParent, "before_parent_activation", false},
		{protocol.ErrTimeOverflow, "candidate_time", false},
		{protocol.ErrInvalidInterval, "candidate_time", false},
		{state.ErrContext, "candidate_context", false},
		{state.ErrParent, "candidate_context", false},
		{state.ErrStake, "invalid_stake", false},
		{state.ErrReward, "invalid_rewards", false},
		{block.ErrFormat, "candidate_format", false},
		{disk.ErrClosed, "ledger_closed", false},
		{errors.New("private detail"), "candidate_build_failed", false},
	} {
		for _, err := range []error{x.err, fmt.Errorf("private detail: %w", x.err)} {
			if cause, normal := MiningBuildCause(err); cause != x.cause || normal != x.normal {
				t.Fatal(err, cause, normal)
			}
		}
	}
}

func TestMiningFailure(t *testing.T) {
	for _, x := range []struct {
		err    error
		status MiningStatus
		cause  string
	}{
		{ledger.ErrStaleMiningJob, MiningStale, ""},
		{state.ErrParent, MiningStale, ""},
		{pow.ErrTarget, MiningInvalidSolution, ""},
		{disk.ErrClosed, MiningRejected, "ledger_closed"},
		{disk.ErrUncertain, MiningRejected, "storage_uncertain"},
		{validation.ErrCapacity, MiningRejected, "resources"},
		{disk.ErrLocalCapacity, MiningRejected, "resources"},
		{blockfile.ErrSpace, MiningRejected, "resources"},
		{errors.New("private detail"), MiningRejected, "candidate_rejected"},
	} {
		got := miningFailure(validation.Result{Err: fmt.Errorf("private detail: %w", x.err)})
		if got != (MiningResult{Status: x.status, Cause: x.cause}) {
			t.Fatal(x.err, got)
		}
	}
	if got := miningFailure(validation.Result{Status: validation.Duplicate}); got.Status != MiningRejected || got.Cause == "" {
		t.Fatal("rejection without a cause", got)
	}
}
