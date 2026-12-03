package main

import (
	"context"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

func writeTempECDSAKeyFile(t *testing.T, dir, name string) string {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(hex.EncodeToString(crypto.FromECDSA(key))), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadExchangeEngineRejectsPlaceholderAndMalformedEnvAddresses(t *testing.T) {
	dir := t.TempDir()
	qPath := writeTempECDSAKeyFile(t, dir, "quoter.key")
	wPath := writeTempECDSAKeyFile(t, dir, "witness.key")
	rPath := writeTempECDSAKeyFile(t, dir, "relayer.key")

	setBaseEnv := func(t *testing.T) {
		t.Helper()
		t.Setenv("P05_EXCHANGE_ENABLED", "1")
		t.Setenv("P05_EXCHANGE_QUOTER_KEY_FILE", qPath)
		t.Setenv("P05_EXCHANGE_WITNESS_KEY_FILE", wPath)
		t.Setenv("P05_EXCHANGE_RELAYER_KEY_FILE", rPath)
		t.Setenv("P05_EXCHANGE_DATABASE_URL", "")
		t.Setenv("P05_SEPOLIA_RPC_URL", "http://127.0.0.1:1")
		t.Setenv("P05_STABLENET_RPC_URL", "http://127.0.0.1:2")
		t.Setenv("P05_EXCHANGE_RETURN_VAULT", "")
		t.Setenv("P05_EXCHANGE_WON_REDEEM", "")
		t.Setenv("P05_EXCHANGE_CHARGE_DEPOSIT", "")
		t.Setenv("P05_EXCHANGE_WON_POOL", "")
		t.Setenv("P05_EXCHANGE_RATE_PROVIDER", "")
	}

	cases := []struct {
		name   string
		envKey string
		envVal string
	}{
		{
			name:   "placeholder_return_vault",
			envKey: "P05_EXCHANGE_RETURN_VAULT",
			envVal: "0x0000000000000000000000000000000000008283",
		},
		{
			name:   "placeholder_won_redeem",
			envKey: "P05_EXCHANGE_WON_REDEEM",
			envVal: "0x0000000000000000000000000000000000011155",
		},
		{
			name:   "zero_return_vault",
			envKey: "P05_EXCHANGE_RETURN_VAULT",
			envVal: "0x0000000000000000000000000000000000000000",
		},
		{
			name:   "malformed_return_vault",
			envKey: "P05_EXCHANGE_RETURN_VAULT",
			envVal: "not-an-address",
		},
		{
			name:   "malformed_charge_deposit",
			envKey: "P05_EXCHANGE_CHARGE_DEPOSIT",
			envVal: "0x1234",
		},
		{
			name:   "malformed_won_pool",
			envKey: "P05_EXCHANGE_WON_POOL",
			envVal: "0xzzzz",
		},
		{
			name:   "malformed_rate_provider",
			envKey: "P05_EXCHANGE_RATE_PROVIDER",
			envVal: "bad-rate-addr",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBaseEnv(t)
			t.Setenv(tc.envKey, tc.envVal)
			eng, _, cleanup, err := loadExchangeEngine(context.Background(), context.Background(), "")
			if cleanup != nil {
				cleanup()
			}
			if err == nil || eng != nil {
				t.Fatalf("expected fail-closed error for %s=%q, got eng=%v err=%v", tc.envKey, tc.envVal, eng, err)
			}
			if strings.Contains(err.Error(), "rpc dial failed") {
				t.Fatalf("expected config validation error before RPC dial, got: %v", err)
			}
		})
	}
}
