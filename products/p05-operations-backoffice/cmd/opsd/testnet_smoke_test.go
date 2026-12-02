//go:build testnet

package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/commerce"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/settlement"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

// TestTestnetSettlementTargetsSmoke runs opsd's own start checks of the payment settings that
// scripts/testnet_consumer_config.py writes against a public test network. It only reads: chain ID, code, token
// texts and the GasSponsor's relay and action lists. It runs on demand (make test-settlement-testnet):
//
//	NU54_TESTNET_SMOKE=1 P05_SMOKE_RPC=https://… P05_SMOKE_TARGETS=<settlement-targets.json> \
//	  P05_SMOKE_COMMERCE_PROFILES=<commerce-profiles.json> P05_SMOKE_RELAY=<relay account> \
//	  go test ./cmd/opsd -run TestTestnetSettlementTargetsSmoke -v -count=1
//
// Deployment approvals are left out (unsigned mode): they need the signed profiles and the approval key. With them
// opsd also checks the deployment block by StableNet's hash rule and, on a node that no longer keeps that block's
// state, reads the deployment state at the finalized block (products/p07-indexer/README.md).
func TestTestnetSettlementTargetsSmoke(t *testing.T) {
	if os.Getenv("NU54_TESTNET_SMOKE") != "1" {
		t.Skip("set NU54_TESTNET_SMOKE=1 and the P05_SMOKE_* settings to read the test network")
	}
	relay := os.Getenv("P05_SMOKE_RELAY")
	if os.Getenv("P05_SMOKE_RPC") == "" || !common.IsHexAddress(relay) {
		t.Fatal("P05_SMOKE_RPC and P05_SMOKE_RELAY are required")
	}
	t.Setenv("P05_SETTLEMENT_TARGETS", os.Getenv("P05_SMOKE_TARGETS"))
	t.Setenv("P05_COMMERCE_PROFILES", os.Getenv("P05_SMOKE_COMMERCE_PROFILES"))
	for _, key := range []string{"P05_SETTLEMENT_DEPLOYMENT_APPROVAL_KEY", "P05_SETTLEMENT_DEPLOYMENT_PROFILES", "P05_SETTLEMENT_DEPLOYMENT_SIGNATURES"} {
		t.Setenv(key, "")
	}
	// The same reading as opsd: unknown fields refused, every branch checked.
	targets := map[string]settlement.Target{}
	if err := configJSON("P05_SETTLEMENT_TARGETS", &targets); err != nil || len(targets) == 0 {
		t.Fatalf("settlement targets do not load: %v", err)
	}
	raw := map[string]enrolledProfile{}
	if err := configJSON("P05_COMMERCE_PROFILES", &raw); err != nil {
		t.Fatal(err)
	}
	profiles := map[string]commerce.Profile{}
	for branch, entry := range raw {
		profile, err := entry.issuance([32]byte{1})
		if err != nil {
			t.Fatalf("commerce profile of %s: %v", branch, err)
		}
		profiles[branch] = profile
	}
	if err := matchContracts(profiles, targets); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	client, err := ethclient.DialContext(ctx, os.Getenv("P05_SMOKE_RPC"))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	active, reviews := checkSettlementDeployments(ctx, client, targets, common.HexToAddress(relay))
	for branch, target := range targets {
		if _, ok := active[branch]; !ok {
			t.Errorf("branch %s (%s) would not start: %+v", branch, target.Contract.Hex(), reviews[branch])
			continue
		}
		t.Logf("branch %s: %s %s, sponsor %s", branch, reviews[branch].Status, target.Contract.Hex(), target.Sponsor.Hex())
	}
}
