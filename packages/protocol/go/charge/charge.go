// Package charge implements EIP-712 types, digests, rounding math, and signature
// verification matching ChargeTypes.sol, ChargeDeposit.sol, WonPool.sol,
// RedeemTypes.sol, WonReturnVault.sol, and WonRedeem.sol byte-for-byte.
package charge

import (
	"crypto/ecdsa"
	"encoding/binary"
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const (
	// MethodAuthorization is ChargeTypes.METHOD_AUTHORIZATION (EIP-3009 receiveWithAuthorization).
	MethodAuthorization uint8 = 1
	// PayWindow is ChargeTypes.PAY_WINDOW (2 hours in seconds).
	PayWindow uint64 = 2 * 3600
	// RedeemWindow is WonRedeem.REDEEM_WINDOW / WonReturnVault.REDEEM_WINDOW (2 hours in seconds).
	RedeemWindow uint64 = 2 * 3600
	// WonDecimals is ChargeTypes.WON_DECIMALS (amounts count 0.01 won).
	WonDecimals uint8 = 2
	// USDCUnit is 10^6 (1 whole USDC in base units).
	USDCUnit uint64 = 1_000_000

	// ChargeDomainName matches ChargeTypes.domain().
	ChargeDomainName = "NU54 Charge"
	// RedeemDomainName matches RedeemTypes.domain().
	RedeemDomainName = "NU54 Redeem"
	// DomainVersion matches both ChargeTypes and RedeemTypes version "1".
	DomainVersion = "1"
)

var (
	usdcUnitBig = big.NewInt(int64(USDCUnit))
	oneBig      = big.NewInt(1)

	// DomainTypeHash matches EIP712Domain(string name,string version,uint256 chainId,address verifyingContract).
	DomainTypeHash = crypto.Keccak256Hash([]byte("EIP712Domain(string name,string version,uint256 chainId,address verifyingContract)"))
	// QuoteTypeHash matches ChargeTypes.QUOTE_TYPEHASH.
	QuoteTypeHash = crypto.Keccak256Hash([]byte("ChargeQuote(uint8 method,address usdc,address payer,uint256 usdcAmount,uint256 wonChainId,address pool,address won,address board,uint256 wonAmount,uint256 rate,uint256 feeWon,uint64 expiresAt,uint64 payBy,bytes32 number)"))
	// ActionTypeHash matches ChargeTypes.ACTION_TYPEHASH.
	ActionTypeHash = crypto.Keccak256Hash([]byte("Action(bytes32 kind,bytes32 subject,uint256 round,uint256 until)"))
	// ConfirmationTypeHash matches ChargeTypes.CONFIRMATION_TYPEHASH.
	ConfirmationTypeHash = crypto.Keccak256Hash([]byte("DepositConfirmation(bytes32 depositId,bytes32 sourceBlockHash,bool fast,uint256 until)"))
	// PaidTypeHash matches ChargeTypes.PAID_TYPEHASH.
	PaidTypeHash = crypto.Keccak256Hash([]byte("PaidRecord(bytes32 depositId,bytes32 wonBlockHash,uint256 round,uint256 until)"))
	// ContestTypeHash matches ChargeTypes.CONTEST_TYPEHASH.
	ContestTypeHash = crypto.Keccak256Hash([]byte("Contest(bytes32 depositId,uint256 round,uint256 until)"))
	// RedeemQuoteTypeHash matches RedeemTypes.REDEEM_QUOTE_TYPEHASH.
	RedeemQuoteTypeHash = crypto.Keccak256Hash([]byte("RedeemOrderQuote(bytes32 originDepositId,address board,address beneficiary,uint256 wonAmount,uint256 usdcAmount,uint256 rate,uint64 quoteExpiry,bytes32 salt)"))
	// WitnessAttestationTypeHash matches RedeemTypes.WITNESS_ATTESTATION_TYPEHASH.
	WitnessAttestationTypeHash = crypto.Keccak256Hash([]byte("WitnessAttestation(bytes32 redeemId,uint256 sourceChainId,address vaultContract,bytes32 sourceBlockHash,uint64 sourceBlockNumber,uint64 validUntil)"))
	// RedeemCompleteTypeHash matches RedeemTypes.REDEEM_COMPLETE_TYPEHASH.
	RedeemCompleteTypeHash = crypto.Keccak256Hash([]byte("RedeemComplete(bytes32 redeemId,bytes32 sepoliaBlockHash,uint256 round,uint256 until)"))

	receiveWithAuthTypeHash  = crypto.Keccak256Hash([]byte("ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"))
	transferWithAuthTypeHash = crypto.Keccak256Hash([]byte("TransferWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"))

	ErrInvalidInput     = errors.New("charge: invalid input")
	ErrInvalidRate      = errors.New("charge: invalid rate")
	ErrInvalidSignature = errors.New("charge: invalid signature")
)

// Quote mirrors ChargeTypes.Quote in ChargeTypes.sol.
type Quote struct {
	Method     uint8          `json:"method"`
	USDC       common.Address `json:"usdc"`
	Payer      common.Address `json:"payer"`
	USDCAmount *big.Int       `json:"usdcAmount"`
	WonChainID *big.Int       `json:"wonChainId"`
	Pool       common.Address `json:"pool"`
	Won        common.Address `json:"won"`
	Board      common.Address `json:"board"`
	WonAmount  *big.Int       `json:"wonAmount"`
	Rate       *big.Int       `json:"rate"`
	FeeWon     *big.Int       `json:"feeWon"`
	ExpiresAt  uint64         `json:"expiresAt"`
	PayBy      uint64         `json:"payBy"`
	Number     common.Hash    `json:"number"`
}

// RedeemOrderQuote mirrors RedeemTypes.RedeemOrderQuote in RedeemTypes.sol.
type RedeemOrderQuote struct {
	OriginDepositID common.Hash    `json:"originDepositId"`
	Board           common.Address `json:"board"`
	Beneficiary     common.Address `json:"beneficiary"`
	WonAmount       *big.Int       `json:"wonAmount"`
	USDCAmount      *big.Int       `json:"usdcAmount"`
	Rate            *big.Int       `json:"rate"`
	QuoteExpiry     uint64         `json:"quoteExpiry"`
	Salt            common.Hash    `json:"salt"`
}

// WitnessAttestation mirrors RedeemTypes.WitnessAttestation in RedeemTypes.sol.
type WitnessAttestation struct {
	RedeemID          common.Hash    `json:"redeemId"`
	SourceChainID     *big.Int       `json:"sourceChainId"`
	VaultContract     common.Address `json:"vaultContract"`
	SourceBlockHash   common.Hash    `json:"sourceBlockHash"`
	SourceBlockNumber uint64         `json:"sourceBlockNumber"`
	ValidUntil        uint64         `json:"validUntil"`
}

func padUint256(v *big.Int) ([]byte, error) {
	if v == nil || v.Sign() < 0 || v.BitLen() > 256 {
		return nil, ErrInvalidInput
	}
	out := make([]byte, 32)
	v.FillBytes(out)
	return out, nil
}

func padUint64(v uint64) []byte {
	out := make([]byte, 32)
	binary.BigEndian.PutUint64(out[24:], v)
	return out
}

func padUint8(v uint8) []byte {
	out := make([]byte, 32)
	out[31] = v
	return out
}

func padBool(v bool) []byte {
	out := make([]byte, 32)
	if v {
		out[31] = 1
	}
	return out
}

func padAddress(a common.Address) []byte {
	out := make([]byte, 32)
	copy(out[12:], a[:])
	return out
}

// DomainWithName computes an EIP-712 domain separator for arbitrary name/version.
func DomainWithName(name, version string, chainID *big.Int, verifyingContract common.Address) (common.Hash, error) {
	if name == "" || version == "" || chainID == nil || chainID.Sign() <= 0 || chainID.BitLen() > 256 || verifyingContract == (common.Address{}) {
		return common.Hash{}, ErrInvalidInput
	}
	chainWord, err := padUint256(chainID)
	if err != nil {
		return common.Hash{}, err
	}
	nameHash := crypto.Keccak256Hash([]byte(name))
	versionHash := crypto.Keccak256Hash([]byte(version))
	return crypto.Keccak256Hash(
		DomainTypeHash[:],
		nameHash[:],
		versionHash[:],
		chainWord,
		padAddress(verifyingContract),
	), nil
}

// Domain computes ChargeTypes.domain(chainId, verifyingContract) ("NU54 Charge", "1").
func Domain(chainID *big.Int, verifyingContract common.Address) (common.Hash, error) {
	return DomainWithName(ChargeDomainName, DomainVersion, chainID, verifyingContract)
}

// RedeemDomain computes RedeemTypes.domain(chainId, verifyingContract) ("NU54 Redeem", "1").
func RedeemDomain(chainID *big.Int, verifyingContract common.Address) (common.Hash, error) {
	return DomainWithName(RedeemDomainName, DomainVersion, chainID, verifyingContract)
}

// Digest computes EIP-712 keccak256("\x19\x01" || separator || structHash).
func Digest(separator, structHash common.Hash) common.Hash {
	return crypto.Keccak256Hash([]byte{0x19, 0x01}, separator[:], structHash[:])
}

// QuoteStructHash computes keccak256(abi.encode(QUOTE_TYPEHASH, quote)).
func QuoteStructHash(q Quote) (common.Hash, error) {
	usdcAmt, err := padUint256(q.USDCAmount)
	if err != nil {
		return common.Hash{}, err
	}
	wonChain, err := padUint256(q.WonChainID)
	if err != nil {
		return common.Hash{}, err
	}
	wonAmt, err := padUint256(q.WonAmount)
	if err != nil {
		return common.Hash{}, err
	}
	rate, err := padUint256(q.Rate)
	if err != nil {
		return common.Hash{}, err
	}
	fee := q.FeeWon
	if fee == nil {
		fee = new(big.Int)
	}
	feeWord, err := padUint256(fee)
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(
		QuoteTypeHash[:],
		padUint8(q.Method),
		padAddress(q.USDC),
		padAddress(q.Payer),
		usdcAmt,
		wonChain,
		padAddress(q.Pool),
		padAddress(q.Won),
		padAddress(q.Board),
		wonAmt,
		rate,
		feeWord,
		padUint64(q.ExpiresAt),
		padUint64(q.PayBy),
		q.Number[:],
	), nil
}

// QuoteDigest computes ChargeTypes.quoteDigest(separator, quote).
// When separator is ChargeTypes.domain(sourceChainId, chargeDeposit), this equals the canonical depositId.
func QuoteDigest(separator common.Hash, q Quote) (common.Hash, error) {
	if separator == (common.Hash{}) {
		return common.Hash{}, ErrInvalidInput
	}
	structHash, err := QuoteStructHash(q)
	if err != nil {
		return common.Hash{}, err
	}
	return Digest(separator, structHash), nil
}

// ConfirmationDigest computes WonPool.confirmationDigest(depositId, sourceBlockHash, fast, until).
// poolDomain must be Domain(wonChainId, wonPool).
func ConfirmationDigest(poolDomain, depositID, sourceBlockHash common.Hash, fast bool, until *big.Int) (common.Hash, error) {
	if poolDomain == (common.Hash{}) || depositID == (common.Hash{}) || sourceBlockHash == (common.Hash{}) {
		return common.Hash{}, ErrInvalidInput
	}
	untilWord, err := padUint256(until)
	if err != nil {
		return common.Hash{}, err
	}
	structHash := crypto.Keccak256Hash(
		ConfirmationTypeHash[:],
		depositID[:],
		sourceBlockHash[:],
		padBool(fast),
		untilWord,
	)
	return Digest(poolDomain, structHash), nil
}

// PaidDigest computes ChargeDeposit.paidDigest(depositId, wonBlockHash, round, until).
// depositDomain must be Domain(sourceChainId, chargeDeposit).
func PaidDigest(depositDomain, depositID, wonBlockHash common.Hash, round, until *big.Int) (common.Hash, error) {
	if depositDomain == (common.Hash{}) || depositID == (common.Hash{}) || wonBlockHash == (common.Hash{}) {
		return common.Hash{}, ErrInvalidInput
	}
	roundWord, err := padUint256(round)
	if err != nil {
		return common.Hash{}, err
	}
	untilWord, err := padUint256(until)
	if err != nil {
		return common.Hash{}, err
	}
	structHash := crypto.Keccak256Hash(
		PaidTypeHash[:],
		depositID[:],
		wonBlockHash[:],
		roundWord,
		untilWord,
	)
	return Digest(depositDomain, structHash), nil
}

// ContestDigest computes ChargeDeposit.contestDigest(depositId, round, until).
func ContestDigest(depositDomain, depositID common.Hash, round, until *big.Int) (common.Hash, error) {
	if depositDomain == (common.Hash{}) || depositID == (common.Hash{}) {
		return common.Hash{}, ErrInvalidInput
	}
	roundWord, err := padUint256(round)
	if err != nil {
		return common.Hash{}, err
	}
	untilWord, err := padUint256(until)
	if err != nil {
		return common.Hash{}, err
	}
	structHash := crypto.Keccak256Hash(
		ContestTypeHash[:],
		depositID[:],
		roundWord,
		untilWord,
	)
	return Digest(depositDomain, structHash), nil
}

// ActionDigest computes ChargeGovernance.actionDigest(kind, subject, round, until).
func ActionDigest(domainSeparator, kind, subject common.Hash, round, until *big.Int) (common.Hash, error) {
	if domainSeparator == (common.Hash{}) {
		return common.Hash{}, ErrInvalidInput
	}
	roundWord, err := padUint256(round)
	if err != nil {
		return common.Hash{}, err
	}
	untilWord, err := padUint256(until)
	if err != nil {
		return common.Hash{}, err
	}
	structHash := crypto.Keccak256Hash(
		ActionTypeHash[:],
		kind[:],
		subject[:],
		roundWord,
		untilWord,
	)
	return Digest(domainSeparator, structHash), nil
}

// RedeemQuoteStructHash computes RedeemTypes.quoteStructHash(quote).
func RedeemQuoteStructHash(q RedeemOrderQuote) (common.Hash, error) {
	wonAmt, err := padUint256(q.WonAmount)
	if err != nil {
		return common.Hash{}, err
	}
	usdcAmt, err := padUint256(q.USDCAmount)
	if err != nil {
		return common.Hash{}, err
	}
	rate, err := padUint256(q.Rate)
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(
		RedeemQuoteTypeHash[:],
		q.OriginDepositID[:],
		padAddress(q.Board),
		padAddress(q.Beneficiary),
		wonAmt,
		usdcAmt,
		rate,
		padUint64(q.QuoteExpiry),
		q.Salt[:],
	), nil
}

// RedeemQuoteDigest computes RedeemTypes.quoteDigest(vaultDomain, quote).
// vaultDomain must be RedeemDomain(sourceChainId /* 8283 */, wonReturnVault).
func RedeemQuoteDigest(vaultDomain common.Hash, q RedeemOrderQuote) (common.Hash, error) {
	if vaultDomain == (common.Hash{}) {
		return common.Hash{}, ErrInvalidInput
	}
	structHash, err := RedeemQuoteStructHash(q)
	if err != nil {
		return common.Hash{}, err
	}
	return Digest(vaultDomain, structHash), nil
}

// WitnessStructHash computes RedeemTypes.attestationStructHash(att).
func WitnessStructHash(att WitnessAttestation) (common.Hash, error) {
	sourceChain, err := padUint256(att.SourceChainID)
	if err != nil {
		return common.Hash{}, err
	}
	return crypto.Keccak256Hash(
		WitnessAttestationTypeHash[:],
		att.RedeemID[:],
		sourceChain,
		padAddress(att.VaultContract),
		att.SourceBlockHash[:],
		padUint64(att.SourceBlockNumber),
		padUint64(att.ValidUntil),
	), nil
}

// WitnessDigest computes RedeemTypes.attestationDigest(redeemDomain, att).
// redeemDomain must be RedeemDomain(destChainId /* 11155111 */, wonRedeem).
func WitnessDigest(redeemDomain common.Hash, att WitnessAttestation) (common.Hash, error) {
	if redeemDomain == (common.Hash{}) || att.RedeemID == (common.Hash{}) || att.SourceBlockHash == (common.Hash{}) {
		return common.Hash{}, ErrInvalidInput
	}
	structHash, err := WitnessStructHash(att)
	if err != nil {
		return common.Hash{}, err
	}
	return Digest(redeemDomain, structHash), nil
}

// RedeemCompleteDigest computes WonReturnVault.completeDigest(redeemId, sepoliaBlockHash, round, until).
func RedeemCompleteDigest(vaultDomain, redeemID, sepoliaBlockHash common.Hash, round, until *big.Int) (common.Hash, error) {
	if vaultDomain == (common.Hash{}) || redeemID == (common.Hash{}) || sepoliaBlockHash == (common.Hash{}) {
		return common.Hash{}, ErrInvalidInput
	}
	roundWord, err := padUint256(round)
	if err != nil {
		return common.Hash{}, err
	}
	untilWord, err := padUint256(until)
	if err != nil {
		return common.Hash{}, err
	}
	structHash := crypto.Keccak256Hash(
		RedeemCompleteTypeHash[:],
		redeemID[:],
		sepoliaBlockHash[:],
		roundWord,
		untilWord,
	)
	return Digest(vaultDomain, structHash), nil
}

// WonFor computes ChargeTypes.wonFor(usdcAmount, rate) = floor(usdcAmount * rate / 1e6).
// Returns amount in 0.01 won units.
func WonFor(usdcAmount, rate *big.Int) (*big.Int, error) {
	if usdcAmount == nil || rate == nil || usdcAmount.Sign() < 0 || rate.Sign() <= 0 || usdcAmount.BitLen() > 256 || rate.BitLen() > 256 {
		return nil, ErrInvalidRate
	}
	prod := new(big.Int).Mul(usdcAmount, rate)
	return prod.Quo(prod, usdcUnitBig), nil
}

// UsdcFor computes ChargeTypes.usdcFor(wonAmount, rate) = ceil(wonAmount * 1e6 / rate).
// Used for forward top-ups so the pool never gives more won than paid for.
func UsdcFor(wonAmount, rate *big.Int) (*big.Int, error) {
	if wonAmount == nil || rate == nil || wonAmount.Sign() < 0 || rate.Sign() <= 0 || wonAmount.BitLen() > 256 || rate.BitLen() > 256 {
		return nil, ErrInvalidRate
	}
	if wonAmount.Sign() == 0 {
		return new(big.Int), nil
	}
	num := new(big.Int).Mul(wonAmount, usdcUnitBig)
	num.Add(num, rate)
	num.Sub(num, oneBig)
	return num.Quo(num, rate), nil
}

// RedeemUsdcFor computes RedeemTypes.usdcFor(wonAmount, rate) = floor(wonAmount * 1e6 / rate).
// Used for reverse redemptions so the vault never pays out more USDC than returned won is worth.
func RedeemUsdcFor(wonAmount, rate *big.Int) (*big.Int, error) {
	if wonAmount == nil || rate == nil || wonAmount.Sign() < 0 || rate.Sign() <= 0 || wonAmount.BitLen() > 256 || rate.BitLen() > 256 {
		return nil, ErrInvalidRate
	}
	num := new(big.Int).Mul(wonAmount, usdcUnitBig)
	return num.Quo(num, rate), nil
}

// ReceiveWithAuthorizationDigest computes the EIP-3009 ReceiveWithAuthorization digest.
func ReceiveWithAuthorizationDigest(tokenName, tokenVersion string, chainID *big.Int, token, from, to common.Address, value, validAfter, validBefore *big.Int, nonce common.Hash) (common.Hash, error) {
	return eip3009Digest(receiveWithAuthTypeHash, tokenName, tokenVersion, chainID, token, from, to, value, validAfter, validBefore, nonce)
}

// TransferWithAuthorizationDigest computes the EIP-3009 TransferWithAuthorization digest.
func TransferWithAuthorizationDigest(tokenName, tokenVersion string, chainID *big.Int, token, from, to common.Address, value, validAfter, validBefore *big.Int, nonce common.Hash) (common.Hash, error) {
	return eip3009Digest(transferWithAuthTypeHash, tokenName, tokenVersion, chainID, token, from, to, value, validAfter, validBefore, nonce)
}

func eip3009Digest(typeHash common.Hash, tokenName, tokenVersion string, chainID *big.Int, token, from, to common.Address, value, validAfter, validBefore *big.Int, nonce common.Hash) (common.Hash, error) {
	sep, err := DomainWithName(tokenName, tokenVersion, chainID, token)
	if err != nil {
		return common.Hash{}, err
	}
	if from == (common.Address{}) || to == (common.Address{}) {
		return common.Hash{}, ErrInvalidInput
	}
	valWord, err := padUint256(value)
	if err != nil {
		return common.Hash{}, err
	}
	if validAfter == nil {
		validAfter = new(big.Int)
	}
	afterWord, err := padUint256(validAfter)
	if err != nil {
		return common.Hash{}, err
	}
	beforeWord, err := padUint256(validBefore)
	if err != nil {
		return common.Hash{}, err
	}
	structHash := crypto.Keccak256Hash(
		typeHash[:],
		padAddress(from),
		padAddress(to),
		valWord,
		afterWord,
		beforeWord,
		nonce[:],
	)
	return Digest(sep, structHash), nil
}

// SignDigest signs an EIP-712 digest with secp256k1 and returns a 65-byte low-s signature with v in {27, 28}.
func SignDigest(key *ecdsa.PrivateKey, digest common.Hash) ([]byte, error) {
	if key == nil {
		return nil, ErrInvalidSignature
	}
	sig, err := crypto.Sign(digest[:], key)
	if err != nil || len(sig) != 65 {
		return nil, ErrInvalidSignature
	}
	sig[64] += 27
	return sig, nil
}

// RecoverSigner mirrors ChargeTypes.recover / RedeemTypes.recover: enforces 65 bytes, v in {27, 28}, low-s, and non-zero signer.
func RecoverSigner(digest common.Hash, signature []byte) (common.Address, error) {
	if len(signature) != 65 {
		return common.Address{}, ErrInvalidSignature
	}
	v := signature[64]
	if v != 27 && v != 28 {
		return common.Address{}, ErrInvalidSignature
	}
	raw := make([]byte, 65)
	copy(raw, signature)
	raw[64] = v - 27
	r := new(big.Int).SetBytes(raw[:32])
	s := new(big.Int).SetBytes(raw[32:64])
	if !crypto.ValidateSignatureValues(raw[64], r, s, true) {
		return common.Address{}, ErrInvalidSignature
	}
	pub, err := crypto.SigToPub(digest[:], raw)
	if err != nil {
		return common.Address{}, ErrInvalidSignature
	}
	addr := crypto.PubkeyToAddress(*pub)
	if addr == (common.Address{}) {
		return common.Address{}, ErrInvalidSignature
	}
	return addr, nil
}

// VerifySignature returns true iff RecoverSigner(digest, signature) equals expected (non-zero).
func VerifySignature(digest common.Hash, signature []byte, expected common.Address) bool {
	if expected == (common.Address{}) {
		return false
	}
	signer, err := RecoverSigner(digest, signature)
	return err == nil && signer == expected
}
