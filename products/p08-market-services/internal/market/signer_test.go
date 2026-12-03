package market

import (
	"bytes"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

const testHexKeyA = "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318"
const testHexKeyB = "59c6995e998f97a5a0044966f0945389dc9e86dae88c7a8412f4603b6b78690d"

func TestLoadSignerFromFilePermissions(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "quote.key")
	if err := os.WriteFile(keyPath, []byte("0x"+testHexKeyA+"\n"), 0600); err != nil {
		t.Fatal(err)
	}

	signer, err := LoadSignerFromFile(keyPath)
	if err != nil {
		t.Fatalf("expected 0600 keyfile to load, got error: %v", err)
	}
	defer signer.Close()

	wantKey, err := crypto.HexToECDSA(testHexKeyA)
	if err != nil {
		t.Fatal(err)
	}
	wantAddr := crypto.PubkeyToAddress(wantKey.PublicKey)
	if signer.Address() != wantAddr {
		t.Fatalf("address mismatch: got %s want %s", signer.Address(), wantAddr)
	}

	digest := crypto.Keccak256([]byte("p08-signer-test-digest"))
	sig, err := signer.SignHash(digest)
	if err != nil {
		t.Fatalf("SignHash failed: %v", err)
	}
	wantSig, err := crypto.Sign(digest, wantKey)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sig, wantSig) {
		t.Fatalf("signature mismatch: got %x want %x", sig, wantSig)
	}

	// Verify 0400 (owner read-only) is also accepted.
	roPath := filepath.Join(dir, "ro.key")
	if err := os.WriteFile(roPath, []byte(testHexKeyA), 0400); err != nil {
		t.Fatal(err)
	}
	roSigner, err := LoadSignerFromFile(roPath)
	if err != nil {
		t.Fatalf("expected 0400 keyfile to load, got error: %v", err)
	}
	roSigner.Close()

	// Verify overly permissive file modes are rejected fail-closed.
	for _, perm := range []os.FileMode{0644, 0640, 0604, 0700, 0666} {
		badPath := filepath.Join(dir, "bad-"+perm.String()+".key")
		if err := os.WriteFile(badPath, []byte(testHexKeyA), perm); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(badPath, perm); err != nil {
			t.Fatal(err)
		}
		badSigner, err := LoadSignerFromFile(badPath)
		if err == nil {
			badSigner.Close()
			t.Fatalf("expected permission %#o to be rejected fail-closed", perm)
		}
		// Never leak secret hex in error messages.
		if strings.Contains(err.Error(), testHexKeyA) {
			t.Fatalf("error message leaked private key hex")
		}
	}

	// Verify symlinks are rejected fail-closed.
	linkPath := filepath.Join(dir, "link.key")
	if err := os.Symlink(keyPath, linkPath); err != nil {
		t.Fatal(err)
	}
	if linkSigner, err := LoadSignerFromFile(linkPath); err == nil {
		linkSigner.Close()
		t.Fatal("expected symlink keyfile to be rejected fail-closed")
	}
}

func TestLoadRoleSignerPrecedenceAndFallback(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "role.key")
	if err := os.WriteFile(filePath, []byte(testHexKeyA), 0600); err != nil {
		t.Fatal(err)
	}

	keyA, _ := crypto.HexToECDSA(testHexKeyA)
	keyB, _ := crypto.HexToECDSA(testHexKeyB)
	addrA := crypto.PubkeyToAddress(keyA.PublicKey)
	addrB := crypto.PubkeyToAddress(keyB.PublicKey)

	// Precedence: keyfile MUST win over env var when both are set.
	t.Setenv("P08_QUOTE_KEY_FILE", filePath)
	t.Setenv("P08_QUOTE_KEY", testHexKeyB)
	signer, err := LoadRoleSigner("P08_QUOTE_KEY_FILE", "P08_QUOTE_KEY")
	if err != nil {
		t.Fatalf("LoadRoleSigner failed: %v", err)
	}
	if signer.Address() != addrA {
		signer.Close()
		t.Fatalf("expected keyfile address %s to take precedence over env var address %s, got %s", addrA, addrB, signer.Address())
	}
	signer.Close()

	// Fail-closed: if keyfile env var is set to an invalid 0644 file, do NOT fall back to key env var.
	badPath := filepath.Join(dir, "world.key")
	if err := os.WriteFile(badPath, []byte(testHexKeyA), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(badPath, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("P08_QUOTE_KEY_FILE", badPath)
	if badSigner, err := LoadRoleSigner("P08_QUOTE_KEY_FILE", "P08_QUOTE_KEY"); err == nil {
		badSigner.Close()
		t.Fatal("expected invalid keyfile to fail closed rather than falling back to env var")
	}

	// Legacy compatibility: when keyfile env var is unset, env key loads cleanly.
	t.Setenv("P08_QUOTE_KEY_FILE", "")
	t.Setenv("P08_QUOTE_KEY", testHexKeyB)
	envSigner, err := LoadRoleSigner("P08_QUOTE_KEY_FILE", "P08_QUOTE_KEY")
	if err != nil {
		t.Fatalf("expected env var fallback to succeed: %v", err)
	}
	defer envSigner.Close()
	if envSigner.Address() != addrB {
		t.Fatalf("expected env address %s, got %s", addrB, envSigner.Address())
	}
}

func TestSignerZeroizesKeyBytesOnClose(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "zeroize.key")
	if err := os.WriteFile(keyPath, []byte(testHexKeyA), 0600); err != nil {
		t.Fatal(err)
	}
	signer, err := LoadSignerFromFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	local, ok := signer.(*ecdsaSigner)
	if !ok {
		t.Fatalf("expected *ecdsaSigner, got %T", signer)
	}
	if local.key == nil || local.key.D == nil || local.key.D.Sign() == 0 {
		t.Fatal("expected non-zero private key before Close")
	}
	dRef := local.key.D
	words := dRef.Bits()
	if len(words) == 0 {
		t.Fatal("expected non-empty big.Word slice")
	}

	signer.Close()
	// Idempotent Close should be safe.
	signer.Close()

	for i, w := range words {
		if w != 0 {
			t.Fatalf("expected key D word[%d] to be zeroized after Close, got %x", i, w)
		}
	}
	if dRef.Sign() != 0 {
		t.Fatalf("expected big.Int D to be zero after Close")
	}
	if local.key != nil {
		t.Fatal("expected internal key pointer to be cleared on Close")
	}
	if _, err := signer.SignHash(make([]byte, 32)); err == nil {
		t.Fatal("expected SignHash to fail after Close")
	}
}

func TestDigestSignerTxSignatureParity(t *testing.T) {
	key, err := crypto.HexToECDSA(testHexKeyA)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := NewECDSASigner(key)
	if err != nil {
		t.Fatal(err)
	}
	defer signer.Close()

	to := common.HexToAddress("0x000000000000000000000000000000000000dead")
	tx := types.NewTx(&types.LegacyTx{
		Nonce:    7,
		GasPrice: big.NewInt(1_000_000_000),
		Gas:      21000,
		To:       &to,
		Data:     []byte{1, 2, 3, 4},
	})
	chainSigner := types.LatestSignerForChainID(big.NewInt(ChainID))
	sig, err := signer.SignHash(chainSigner.Hash(tx).Bytes())
	if err != nil {
		t.Fatal(err)
	}
	signedA, err := tx.WithSignature(chainSigner, sig)
	if err != nil {
		t.Fatal(err)
	}

	refKey, _ := crypto.HexToECDSA(testHexKeyA)
	signedB, err := types.SignTx(tx, chainSigner, refKey)
	if err != nil {
		t.Fatal(err)
	}
	if signedA.Hash() != signedB.Hash() {
		t.Fatalf("tx hash mismatch: %s != %s", signedA.Hash(), signedB.Hash())
	}
	sender, err := types.Sender(chainSigner, signedA)
	if err != nil || sender != signer.Address() {
		t.Fatalf("sender mismatch: %s != %s (%v)", sender, signer.Address(), err)
	}
}
