package vault

import (
	"context"
	"testing"
)

func TestTransactionDiscardsOverflowRestrictionOnCancellation(t *testing.T) {
	v := New([]byte("test key"))
	tx := v.Stage()
	if _, err := tx.Admit([]Item{{Class: "ipv4", Real: "invalid-test-address"}}); err != nil {
		t.Fatal("unexpected staged admission failure")
	}
	if !tx.pending.noOverflow {
		t.Fatal("staged overflow pool was not disabled")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if tx.Commit(ctx) || v.noOverflow || len(v.reals) != 0 || v.Changes() != 0 {
		t.Fatal("cancelled transaction changed the shared vault")
	}
}

func TestTransactionCommitsOverflowRestriction(t *testing.T) {
	v := New([]byte("test key"))
	tx := v.Stage()
	if _, err := tx.Admit([]Item{{Class: "ipv4", Real: "invalid-test-address"}}); err != nil {
		t.Fatal("unexpected staged admission failure")
	}
	if !tx.Commit(context.Background()) || !v.noOverflow || len(v.reals) != 1 || v.Changes() != 1 {
		t.Fatal("committed transaction did not carry its reservation and overflow restriction")
	}
}
