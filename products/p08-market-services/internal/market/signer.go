package market

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// DigestSigner abstracts secp256k1 digest signing so key material can live
// behind a 0600 keyfile loader, an environment fixture, or an external HSM/KMS.
type DigestSigner interface {
	Address() common.Address
	SignHash(digest []byte) ([]byte, error)
	Close()
}

type ecdsaSigner struct {
	mu     sync.Mutex
	key    *ecdsa.PrivateKey
	addr   common.Address
	owned  bool
	closed bool
}

// NewECDSASigner wraps an ECDSA private key and takes ownership of zeroizing
// its secret scalar when Close is called.
func NewECDSASigner(key *ecdsa.PrivateKey) (DigestSigner, error) {
	if key == nil || key.D == nil {
		return nil, errors.New("valid secp256k1 private key required")
	}
	return &ecdsaSigner{
		key:   key,
		addr:  crypto.PubkeyToAddress(key.PublicKey),
		owned: true,
	}, nil
}

// newBorrowECDSASigner adapts a caller-owned *ecdsa.PrivateKey without
// zeroizing it on Close so existing test/caller fixtures remain reusable.
func newBorrowECDSASigner(key *ecdsa.PrivateKey) DigestSigner {
	if key == nil || key.D == nil {
		return nil
	}
	return &ecdsaSigner{
		key:   key,
		addr:  crypto.PubkeyToAddress(key.PublicKey),
		owned: false,
	}
}

func (s *ecdsaSigner) Address() common.Address {
	return s.addr
}

func (s *ecdsaSigner) SignHash(digest []byte) ([]byte, error) {
	if len(digest) != 32 {
		return nil, errors.New("digest must be 32 bytes")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.key == nil {
		return nil, errors.New("signer is closed")
	}
	return crypto.Sign(digest, s.key)
}

func (s *ecdsaSigner) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	if s.owned && s.key != nil {
		ZeroECDSAKey(s.key)
	}
	s.key = nil
}

// ZeroECDSAKey overwrites the private scalar words of an ECDSA private key in place.
func ZeroECDSAKey(key *ecdsa.PrivateKey) {
	if key == nil {
		return
	}
	if key.D != nil {
		words := key.D.Bits()
		for i := range words {
			words[i] = 0
		}
		key.D.SetInt64(0)
		key.D = nil
	}
	runtime.KeepAlive(key)
}

func zeroBytes(buf []byte) {
	for i := range buf {
		buf[i] = 0
	}
	runtime.KeepAlive(buf)
}

// LoadSignerFromFile reads a hex secp256k1 private key from path after verifying
// that the path is a regular, non-symlink file with owner-only permissions (0600 or 0400).
func LoadSignerFromFile(path string) (DigestSigner, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("keyfile path is required")
	}
	lstat, err := os.Lstat(path)
	if err != nil {
		return nil, fmt.Errorf("stat keyfile: %w", err)
	}
	if (lstat.Mode() & os.ModeSymlink) != 0 {
		return nil, errors.New("keyfile must not be a symbolic link")
	}
	if !lstat.Mode().IsRegular() {
		return nil, errors.New("keyfile must be a regular file")
	}
	perm := lstat.Mode().Perm()
	if perm&0o177 != 0 || perm&0o400 == 0 {
		return nil, fmt.Errorf("keyfile permissions %#o must be owner-only (0600 or 0400)", perm)
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open keyfile: %w", err)
	}
	defer file.Close()

	fstat, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("fstat keyfile: %w", err)
	}
	if !os.SameFile(lstat, fstat) || fstat.Mode().Perm() != perm {
		return nil, errors.New("keyfile changed concurrently while opening")
	}

	raw, err := io.ReadAll(io.LimitReader(file, 257))
	if err != nil {
		zeroBytes(raw)
		return nil, fmt.Errorf("read keyfile: %w", err)
	}
	defer zeroBytes(raw)
	if len(raw) > 256 {
		return nil, errors.New("keyfile exceeds maximum size")
	}
	return loadSignerFromHexBytes(raw)
}

func loadSignerFromHexBytes(raw []byte) (DigestSigner, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) >= 2 && trimmed[0] == '0' && (trimmed[1] == 'x' || trimmed[1] == 'X') {
		trimmed = trimmed[2:]
	}
	if len(trimmed) != 64 {
		return nil, errors.New("invalid secp256k1 private key length")
	}
	keyBytes := make([]byte, 32)
	defer zeroBytes(keyBytes)
	if n, err := hex.Decode(keyBytes, trimmed); err != nil || n != 32 {
		return nil, errors.New("invalid secp256k1 private key encoding")
	}
	key, err := crypto.ToECDSA(keyBytes)
	if err != nil {
		return nil, errors.New("invalid secp256k1 private key")
	}
	return NewECDSASigner(key)
}

// LoadRoleSigner loads a role signer from fileEnv when set (fail-closed), or falls
// back to the legacy raw hex key in keyEnv when fileEnv is unset.
func LoadRoleSigner(fileEnv, keyEnv string) (DigestSigner, error) {
	if keyFile := os.Getenv(fileEnv); keyFile != "" {
		return LoadSignerFromFile(keyFile)
	}
	rawHex := os.Getenv(keyEnv)
	if rawHex == "" {
		return nil, fmt.Errorf("valid %s or %s required", keyEnv, fileEnv)
	}
	buf := []byte(rawHex)
	defer zeroBytes(buf)
	signer, err := loadSignerFromHexBytes(buf)
	if err != nil {
		return nil, fmt.Errorf("valid %s required", keyEnv)
	}
	return signer, nil
}
