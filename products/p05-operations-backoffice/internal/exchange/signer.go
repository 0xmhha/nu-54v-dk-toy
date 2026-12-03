package exchange

import (
	"context"
	"crypto/ecdsa"
	"errors"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// DigestSigner abstracts 32-byte digest signing so production deployments can isolate
// K_EXCH_QUOTER, K_EXCH_WITNESS, and K_EXCH_RELAYER behind HSM/KMS/MPC boundaries
// without holding raw ECDSA private keys directly inside exchange business logic.
// SignDigest returns a 65-byte [R || S || V] signature with V normalized to 27 or 28.
type DigestSigner interface {
	Address() common.Address
	SignDigest(ctx context.Context, digest common.Hash) ([]byte, error)
}

// LocalECDSASigner adapts an in-process *ecdsa.PrivateKey to the DigestSigner interface.
type LocalECDSASigner struct {
	key     *ecdsa.PrivateKey
	address common.Address
}

// SignerFromECDSA wraps a non-nil ECDSA private key in a LocalECDSASigner.
func SignerFromECDSA(key *ecdsa.PrivateKey) (DigestSigner, error) {
	if key == nil {
		return nil, ErrInvalidExchangeInput
	}
	return &LocalECDSASigner{
		key:     key,
		address: crypto.PubkeyToAddress(key.PublicKey),
	}, nil
}

// Address returns the Ethereum address derived from the wrapped ECDSA key.
func (s *LocalECDSASigner) Address() common.Address {
	if s == nil {
		return common.Address{}
	}
	return s.address
}

// SignDigest signs a 32-byte digest and returns a 65-byte [R || S || V] signature with V in {27, 28}.
func (s *LocalECDSASigner) SignDigest(_ context.Context, digest common.Hash) ([]byte, error) {
	if s == nil || s.key == nil {
		return nil, errors.New("exchange: signer key unavailable")
	}
	return charge.SignDigest(s.key, digest)
}

func resolveRoleSigner(signer DigestSigner, key *ecdsa.PrivateKey) (DigestSigner, error) {
	if signer != nil {
		if signer.Address() == (common.Address{}) {
			return nil, ErrInvalidExchangeInput
		}
		return signer, nil
	}
	return SignerFromECDSA(key)
}
