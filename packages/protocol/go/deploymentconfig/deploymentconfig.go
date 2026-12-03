// Package deploymentconfig verifies the operator-signed order payment deployment configuration.
// The TypeScript SDK (deployment-config.ts) reads the exact same canonical payload and EIP-712
// domain; both share packages/protocol/vectors/deployment-config.vectors.json.
package deploymentconfig

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/orderescrow"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Limit bounds the signed deployment config envelope so it fits safely in one service reply.
const Limit = 24576

const (
	// DomainName is the EIP-712 domain name separating deployment config signatures from other domains.
	DomainName = "NU54 Deployment Config"
	// DomainVersion is the EIP-712 domain version.
	DomainVersion = "1"

	// SettlementABIHash matches SettlementV2 in packages/contracts-abi/abi/manifest.json.
	SettlementABIHash = "c1d469235afb4c231347d070e3c501b5d9cd5a5193477cf69d623a2f0dbe4dca"
	// OrderEscrowABIHash matches OrderEscrow in packages/contracts-abi/abi/manifest.json.
	OrderEscrowABIHash = "59373002ebf06dcdaa3ab586f32b818d6025cd9d026871ec476824769b2f144b"
	// NamedTokenABIHash is the named-token OrderEscrow ABI identifier used by commerce-payment.ts.
	NamedTokenABIHash = "a6addef8f5f881578f0f6f18646e393c4ccae7bc1db9f9ecb7ad505a731951d6"

	longestValidity = 400 * 24 * 3600
	clockAllowance  = 300
	maxSafeInteger  = 1<<53 - 1
)

// DefaultAllowedABIHashes returns a fresh copy of the ABI SHA-256 hashes known to this version.
func DefaultAllowedABIHashes() []string {
	return []string{OrderEscrowABIHash, NamedTokenABIHash, SettlementABIHash}
}

// Token describes a non-default payment token bound to the deployment contract.
type Token struct {
	Name          string `json:"name"`
	Symbol        string `json:"symbol"`
	Label         string `json:"label,omitempty"`
	Decimals      *int   `json:"decimals"`
	BoardDecimals *int   `json:"boardDecimals,omitempty"`
}

// Config is the signed deployment configuration payload for order payments.
type Config struct {
	Version   int    `json:"v"`
	IssuedAt  int64  `json:"issuedAt"`
	ExpiresAt int64  `json:"expiresAt"`
	Sequence  int64  `json:"sequence"`
	ChainID   int64  `json:"chainId"`
	Contract  string `json:"contract"`
	Asset     string `json:"asset"`
	Token     *Token `json:"token,omitempty"`
	RPC       string `json:"rpc,omitempty"`
	ABISha256 string `json:"abiSha256"`
}

// Envelope is the operator-published artifact: exact canonical payload text and ECDSA signature.
type Envelope struct {
	Payload   string `json:"payload"`
	Signature string `json:"signature"`
}

var (
	// ErrShape indicates malformed JSON, unknown fields, non-canonical encoding, or out-of-range values.
	ErrShape = errors.New("invalid deployment config")
	// ErrSignature indicates the ECDSA signature does not recover to the expected operator.
	ErrSignature = errors.New("deployment config has another signer")
	// ErrTime indicates an invalid validity window, expired config, or future-dated issuance.
	ErrTime = errors.New("deployment config is not valid now")
	// ErrRollback indicates sequence decreased relative to lastSequence.
	ErrRollback = errors.New("deployment config sequence rolled back")
	// ErrUnknownABI indicates abiSha256 is not present in the allowed ABI hash allowlist.
	ErrUnknownABI = errors.New("deployment config has unknown abiSha256")

	serverRef  = regexp.MustCompile(`^https://[A-Za-z0-9.\[\]:_-]+(?:/[A-Za-z0-9/_.-]*)?$`)
	addressRef = regexp.MustCompile(`^0x[0-9a-f]{40}$`)
	sha256Ref  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	sigHexRef  = regexp.MustCompile(`^0x[0-9a-f]{128}(1b|1c)$`)
	tokenWord  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,15}$`)
)

func text(value string) []byte { return crypto.Keccak256([]byte(value)) }

// Digest returns the EIP-712 digest of the exact payload text under domain "NU54 Deployment Config" v1.
func Digest(payload string) common.Hash {
	domain := crypto.Keccak256(
		text("EIP712Domain(string name,string version)"),
		text(DomainName),
		text(DomainVersion),
	)
	return crypto.Keccak256Hash(
		[]byte{0x19, 0x01},
		domain,
		crypto.Keccak256(text("DeploymentConfig(string payload)"), text(payload)),
	)
}

func validServer(value string) bool {
	return len(value) <= 512 && serverRef.MatchString(value)
}

func validAddress(value string) bool {
	return addressRef.MatchString(value) && common.HexToAddress(value) != (common.Address{})
}

func validToken(token *Token) bool {
	if token == nil {
		return true
	}
	if !orderescrow.ValidTokenName(token.Name) || !tokenWord.MatchString(token.Symbol) {
		return false
	}
	if token.Label != "" && !tokenWord.MatchString(token.Label) {
		return false
	}
	if token.Decimals == nil || *token.Decimals < 1 || *token.Decimals > 18 {
		return false
	}
	if token.BoardDecimals != nil {
		if *token.Decimals <= 8 || *token.BoardDecimals < 2 || *token.BoardDecimals > 8 {
			return false
		}
	}
	return true
}

func (c Config) checkShape() error {
	if c.Version != 1 ||
		c.IssuedAt <= 0 || c.IssuedAt > maxSafeInteger ||
		c.ExpiresAt <= 0 || c.ExpiresAt > maxSafeInteger ||
		c.Sequence <= 0 || c.Sequence > maxSafeInteger ||
		c.ChainID <= 0 || c.ChainID > maxSafeInteger ||
		!validAddress(c.Contract) || !validAddress(c.Asset) || c.Contract == c.Asset ||
		!validToken(c.Token) ||
		(c.RPC != "" && !validServer(c.RPC)) ||
		!sha256Ref.MatchString(c.ABISha256) {
		return ErrShape
	}
	return nil
}

func (c Config) checkWindow() error {
	if c.ExpiresAt <= c.IssuedAt || c.ExpiresAt-c.IssuedAt > longestValidity {
		return ErrTime
	}
	return nil
}

func (c Config) encodeCanonical() (string, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(c); err != nil {
		return "", err
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}

// Payload returns the canonical compact JSON form of a valid Config.
func (c Config) Payload() (string, error) {
	if err := c.checkShape(); err != nil {
		return "", err
	}
	if err := c.checkWindow(); err != nil {
		return "", err
	}
	return c.encodeCanonical()
}

// Parse decodes a Config from any JSON layout, rejecting unknown fields, trailing data,
// and invalid shapes or validity windows.
func Parse(raw []byte) (Config, error) {
	cfg, err := parseShape(raw)
	if err != nil {
		return Config{}, err
	}
	if err := cfg.checkWindow(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func parseShape(raw []byte) (Config, error) {
	if len(raw) > Limit {
		return Config{}, ErrShape
	}
	var cfg Config
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&cfg) != nil || decoder.Decode(new(any)) != io.EOF {
		return Config{}, ErrShape
	}
	if err := cfg.checkShape(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Sign encodes cfg canonically and signs its EIP-712 digest with key in r || s || v (v = 27 or 28) form.
func Sign(cfg Config, key *ecdsa.PrivateKey) (Envelope, error) {
	if key == nil {
		return Envelope{}, ErrSignature
	}
	payload, err := cfg.Payload()
	if err != nil {
		return Envelope{}, err
	}
	digest := Digest(payload)
	signature, err := crypto.Sign(digest[:], key)
	if err != nil {
		return Envelope{}, err
	}
	signature[64] += 27
	return Envelope{
		Payload:   payload,
		Signature: "0x" + hex.EncodeToString(signature),
	}, nil
}

// Read checks a published envelope against the operator address, default known ABI hash allowlist,
// current timestamp, and lastSequence (rejecting sequence < lastSequence).
func Read(raw []byte, operator common.Address, now time.Time, lastSequence int64) (Envelope, Config, error) {
	return ReadAllowed(raw, operator, DefaultAllowedABIHashes(), now, lastSequence)
}

// ReadAllowed checks a published envelope against the operator address, caller-supplied ABI hash
// allowlist, current timestamp, and lastSequence (rejecting sequence < lastSequence).
func ReadAllowed(raw []byte, operator common.Address, allowedABIHashes []string, now time.Time, lastSequence int64) (Envelope, Config, error) {
	nowUnix := now.Unix()
	if len(raw) > Limit || operator == (common.Address{}) ||
		nowUnix <= 0 || nowUnix > maxSafeInteger ||
		lastSequence < 0 || lastSequence > maxSafeInteger {
		return Envelope{}, Config{}, ErrShape
	}
	for _, hash := range allowedABIHashes {
		if !sha256Ref.MatchString(hash) {
			return Envelope{}, Config{}, ErrShape
		}
	}
	var envelope Envelope
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&envelope) != nil || decoder.Decode(new(any)) != io.EOF {
		return Envelope{}, Config{}, ErrShape
	}
	if envelope.Payload == "" || !sigHexRef.MatchString(envelope.Signature) {
		return Envelope{}, Config{}, ErrShape
	}
	signature, err := hex.DecodeString(strings.TrimPrefix(envelope.Signature, "0x"))
	if err != nil || !orderescrow.SignedBy(Digest(envelope.Payload), signature, operator) {
		return Envelope{}, Config{}, ErrSignature
	}
	cfg, err := parseShape([]byte(envelope.Payload))
	if err != nil {
		return Envelope{}, Config{}, err
	}
	canonical, err := cfg.encodeCanonical()
	if err != nil || canonical != envelope.Payload {
		return Envelope{}, Config{}, ErrShape
	}
	if !slices.Contains(allowedABIHashes, cfg.ABISha256) {
		return Envelope{}, Config{}, ErrUnknownABI
	}
	if err := cfg.checkWindow(); err != nil {
		return Envelope{}, Config{}, err
	}
	if cfg.IssuedAt > nowUnix+clockAllowance || cfg.ExpiresAt <= nowUnix {
		return Envelope{}, Config{}, ErrTime
	}
	if cfg.Sequence < lastSequence {
		return Envelope{}, Config{}, ErrRollback
	}
	return envelope, cfg, nil
}
