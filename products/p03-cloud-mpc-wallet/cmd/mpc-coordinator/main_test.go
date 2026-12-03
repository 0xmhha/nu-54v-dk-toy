package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func TestValidateRecoveryDelayProductionAndLab(t *testing.T) {
	// Non-lab mode requires >= 3600 seconds.
	for _, bad := range []uint64{0, 59, 60, 600, 3599, 30*24*3600 + 1} {
		if err := validateRecoveryDelay(bad, false); err == nil {
			t.Fatalf("non-lab mode unexpectedly accepted RecoveryDelaySeconds=%d", bad)
		}
	}
	for _, good := range []uint64{3600, 7200, 86400} {
		if err := validateRecoveryDelay(good, false); err != nil {
			t.Fatalf("non-lab mode rejected valid RecoveryDelaySeconds=%d: %v", good, err)
		}
	}

	// Lab mode permits 60..600 (as well as >= 3600) while still rejecting < 60.
	for _, bad := range []uint64{0, 1, 59, 601, 3599} {
		if err := validateRecoveryDelay(bad, true); err == nil {
			t.Fatalf("lab mode unexpectedly accepted RecoveryDelaySeconds=%d", bad)
		}
	}
	for _, good := range []uint64{60, 120, 600, 3600} {
		if err := validateRecoveryDelay(good, true); err != nil {
			t.Fatalf("lab mode rejected valid RecoveryDelaySeconds=%d: %v", good, err)
		}
	}
}

func TestCoordinatorConfigValidationSPKIAndDelay(t *testing.T) {
	idPub, _, _ := ed25519.GenerateKey(rand.Reader)
	appPub, _, _ := ed25519.GenerateKey(rand.Reader)
	recPub, _, _ := ed25519.GenerateKey(rand.Reader)
	sum := sha256.Sum256([]byte("test-spki"))
	validPin := base64.StdEncoding.EncodeToString(sum[:])

	baseCfg := config{
		IdentityIssuer:       "https://id.example.com",
		ProfileSubject:       "6e8a535f-ac65-482e-bfe1-0a7fe2469eff",
		IdentityKey:          idPub,
		ApprovalKey:          appPub,
		RecoveryKey:          recPub,
		RecoveryDelaySeconds: 60,
		RefusalAllowedSPKIs:  []string{validPin},
	}

	// Production default rejects 60s delay.
	if err := validateCoordinatorPolicy(baseCfg, false); err == nil {
		t.Fatal("expected production validation to reject 60s recovery delay")
	}
	// Explicit CLI lab flag permits 60s delay.
	if err := validateCoordinatorPolicy(baseCfg, true); err != nil {
		t.Fatalf("expected -allow-lab-recovery-delay to accept 60s delay: %v", err)
	}
	// Explicit config AllowLabRecoveryDelay permits 60s delay.
	labCfg := baseCfg
	labCfg.AllowLabRecoveryDelay = true
	if err := validateCoordinatorPolicy(labCfg, false); err != nil {
		t.Fatalf("expected AllowLabRecoveryDelay config to accept 60s delay: %v", err)
	}

	// Production 3600s delay succeeds without lab flag.
	prodCfg := baseCfg
	prodCfg.RecoveryDelaySeconds = 3600
	if err := validateCoordinatorPolicy(prodCfg, false); err != nil {
		t.Fatalf("expected 3600s production config to pass: %v", err)
	}

	// Malformed RefusalAllowedSPKIs fails startup validation.
	badPinCfg := prodCfg
	badPinCfg.RefusalAllowedSPKIs = []string{"bad-pin"}
	if err := validateCoordinatorPolicy(badPinCfg, false); err == nil {
		t.Fatal("expected malformed RefusalAllowedSPKIs to fail validation")
	}
}
