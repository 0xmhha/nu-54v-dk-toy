package settlement

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p05-operations-backoffice/internal/exchange"
	"github.com/ethereum/go-ethereum/common"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	opcodeModeLifecycle     byte = 0x8d
	subOpZeroizeReset       byte = 0x04
	deviceModeFactory       byte = 0x00
	wipeAttestationBytes         = 128
	modeAttestDomainSize         = 24
	modeAttestNonceSize          = 32
	modeAttestBodySize           = 64
	modeAttestPreimageSize       = modeAttestDomainSize + modeAttestNonceSize + modeAttestBodySize // 120
	modeAttestDomain             = "NU54 mode attest v2"
	rentalWipeAuthDomain         = "NU54 wipe rental v1\x00"
	rentalWipeAuthInputSize      = 76 // 20 (domain) + 16 (hwUid) + 8 (be64 gen) + 32 (wipeNonce)
	defaultWipeAuthTTL           = 15 * time.Minute
	maxPendingWipeAuths          = 4096
)

var (
	uuidV4Regexp = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	ErrOpenOrdersRemaining      = errors.New("rental redeem-wipe: device board still has open orders")
	ErrResidualBalanceRemaining = errors.New("rental wipe-authorization: residual KRWC balance remains on board")
	ErrWipeAuthNotConfigured    = errors.New("rental wipe-authorization: operator signing key not configured")
	ErrInvalidWipeAttestation   = errors.New("rental redeem-wipe: invalid 0x8d wipe attestation")
	ErrWipeAttestationReplay    = errors.New("rental redeem-wipe: wipe attestation or nonce already consumed")
	ErrInvalidRedeemWipeInput   = errors.New("rental redeem-wipe: invalid request")
	ErrRedeemRecordNotFound     = errors.New("rental redeem-wipe: record not found")
	ErrResidualBalanceMismatch  = errors.New("rental redeem: client residualWonAmount does not match authoritative on-chain balance")
)

// ParsedWipeAttestation decodes the 128-byte 0x8d NU54_MODE_LIFECYCLE_OP reply (Design v3 §3.2).
type ParsedWipeAttestation struct {
	Opcode         byte
	SubOp          byte
	DeviceMode     byte
	ZeroizedFlag   byte
	HwUID          [16]byte
	PrevSeedDigest [32]byte
	RentalGen      uint64
	FWVersion      uint32
	Signature      [64]byte
	Digest         [32]byte
}

func isAllZero(b []byte) bool {
	var acc byte
	for _, v := range b {
		acc |= v
	}
	return acc == 0
}

func parseWipeNonce(hexNonce string) ([]byte, error) {
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hexNonce)), "0x")
	if len(clean) != modeAttestNonceSize*2 {
		return nil, fmt.Errorf("%w: wipeNonce must be 32 bytes hex", ErrInvalidWipeAttestation)
	}
	raw, err := hex.DecodeString(clean)
	if err != nil || len(raw) != modeAttestNonceSize {
		return nil, fmt.Errorf("%w: invalid wipeNonce hex", ErrInvalidWipeAttestation)
	}
	if isAllZero(raw) {
		return nil, fmt.Errorf("%w: wipeNonce must be non-zero", ErrInvalidWipeAttestation)
	}
	return raw, nil
}

// RentalWipeAuthDigest computes the canonical Contract C operator wipe authorization digest:
// SHA-256("NU54 wipe rental v1\0" (20B) || hwUid (16B) || be64(generation) (8B) || wipeNonce (32B)).
func RentalWipeAuthDigest(hwUID [16]byte, generation uint64, wipeNonce [32]byte) ([32]byte, error) {
	if generation == 0 || isAllZero(hwUID[:]) || isAllZero(wipeNonce[:]) {
		return [32]byte{}, ErrInvalidRedeemWipeInput
	}
	var input [rentalWipeAuthInputSize]byte
	copy(input[0:20], rentalWipeAuthDomain)
	copy(input[20:36], hwUID[:])
	binary.BigEndian.PutUint64(input[36:44], generation)
	copy(input[44:76], wipeNonce[:])
	return sha256.Sum256(input[:]), nil
}

func parseHwUID16(raw string) ([16]byte, error) {
	var out [16]byte
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "0x")
	if len(clean) != 32 {
		return out, fmt.Errorf("%w: hwUidHex must be 16 bytes hex", ErrInvalidRedeemWipeInput)
	}
	decoded, err := hex.DecodeString(clean)
	if err != nil || len(decoded) != 16 || isAllZero(decoded) {
		return out, fmt.Errorf("%w: hwUidHex must be non-zero 16 bytes hex", ErrInvalidRedeemWipeInput)
	}
	copy(out[:], decoded)
	return out, nil
}

func generateNonZeroNonce32() ([32]byte, error) {
	var out [32]byte
	for i := 0; i < 8; i++ {
		if _, err := rand.Read(out[:]); err != nil {
			return [32]byte{}, err
		}
		if !isAllZero(out[:]) {
			return out, nil
		}
	}
	return [32]byte{}, errors.New("rental wipe-authorization: failed generating non-zero wipeNonce")
}

// ModeAttestationPreimageV2 constructs the canonical 120-byte Design v3.1 signing preimage:
// domain[24] ("NU54 mode attest v2\0\0\0\0\0") || wipeNonce[32] || body[64].
func ModeAttestationPreimageV2(body []byte, wipeNonce []byte) ([modeAttestPreimageSize]byte, error) {
	var out [modeAttestPreimageSize]byte
	if len(body) != modeAttestBodySize {
		return out, fmt.Errorf("%w: attestation body must be 64 bytes", ErrInvalidWipeAttestation)
	}
	if len(wipeNonce) != modeAttestNonceSize || isAllZero(wipeNonce) {
		return out, fmt.Errorf("%w: non-zero 32-byte wipeNonce required", ErrInvalidWipeAttestation)
	}
	copy(out[0:modeAttestDomainSize], modeAttestDomain)
	copy(out[modeAttestDomainSize:modeAttestDomainSize+modeAttestNonceSize], wipeNonce)
	copy(out[modeAttestDomainSize+modeAttestNonceSize:], body)
	return out, nil
}

// VerifyWipeAttestation fails closed because Design v3.1 requires a replay-bound 32-byte wipeNonce
// and a 32-byte Ed25519 device public key. Use VerifyWipeAttestationWithNonce.
func VerifyWipeAttestation(hexProof string, expectedGen uint64, devicePubKey ed25519.PublicKey) (*ParsedWipeAttestation, error) {
	return VerifyWipeAttestationWithNonce(hexProof, nil, expectedGen, devicePubKey)
}

// VerifyWipeAttestationWithNonce validates a 128-byte 0x8d ZEROIZE_FACTORY_RESET proof against
// the replay-safe 120-byte Design v3.1 preimage and fails closed if devicePubKey or wipeNonce is missing.
func VerifyWipeAttestationWithNonce(hexProof string, wipeNonce []byte, expectedGen uint64, devicePubKey ed25519.PublicKey) (*ParsedWipeAttestation, error) {
	if len(devicePubKey) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: Ed25519 device public key required (%d bytes)", ErrInvalidWipeAttestation, ed25519.PublicKeySize)
	}
	if len(wipeNonce) != modeAttestNonceSize || isAllZero(wipeNonce) {
		return nil, fmt.Errorf("%w: non-zero 32-byte wipeNonce required", ErrInvalidWipeAttestation)
	}
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(hexProof)), "0x")
	raw, err := hex.DecodeString(clean)
	if err != nil || len(raw) != wipeAttestationBytes {
		return nil, fmt.Errorf("%w: must be 128 bytes", ErrInvalidWipeAttestation)
	}
	parsed := &ParsedWipeAttestation{
		Opcode:       raw[0],
		SubOp:        raw[1],
		DeviceMode:   raw[2],
		ZeroizedFlag: raw[3],
		RentalGen:    binary.BigEndian.Uint64(raw[52:60]),
		FWVersion:    binary.BigEndian.Uint32(raw[60:64]),
		Digest:       sha256.Sum256(raw),
	}
	copy(parsed.HwUID[:], raw[4:20])
	copy(parsed.PrevSeedDigest[:], raw[20:52])
	copy(parsed.Signature[:], raw[64:128])

	if parsed.Opcode != opcodeModeLifecycle || parsed.SubOp != subOpZeroizeReset {
		return nil, fmt.Errorf("%w: unexpected opcode/subOp (0x%02x/0x%02x)", ErrInvalidWipeAttestation, parsed.Opcode, parsed.SubOp)
	}
	if parsed.DeviceMode != deviceModeFactory || parsed.ZeroizedFlag != 1 {
		return nil, fmt.Errorf("%w: device not in zeroized factory mode", ErrInvalidWipeAttestation)
	}
	if isAllZero(parsed.PrevSeedDigest[:]) {
		return nil, fmt.Errorf("%w: empty prevSeedDigest", ErrInvalidWipeAttestation)
	}
	if expectedGen > 0 && parsed.RentalGen != expectedGen {
		return nil, fmt.Errorf("%w: rental generation mismatch (got %d want %d)", ErrInvalidWipeAttestation, parsed.RentalGen, expectedGen)
	}
	preimage, err := ModeAttestationPreimageV2(raw[:modeAttestBodySize], wipeNonce)
	if err != nil {
		return nil, err
	}
	if !ed25519.Verify(devicePubKey, preimage[:], parsed.Signature[:]) {
		return nil, fmt.Errorf("%w: Ed25519 device signature invalid", ErrInvalidWipeAttestation)
	}
	return parsed, nil
}

// OpenOrdersChecker verifies zero unfinished commerce orders remain for the rented board address.
type OpenOrdersChecker interface {
	CountOpenOrders(ctx context.Context, board common.Address) (int, error)
}

// BoardBalanceReader reads the residual KRWC balance (in 0.01 won units) of a board.
type BoardBalanceReader interface {
	ResidualWon(ctx context.Context, board common.Address) (*big.Int, error)
}

// ReverseSwapper triggers the StableNet KRWC -> Sepolia USDC reverse swap.
type ReverseSwapper interface {
	QuoteAndSubmitReverse(ctx context.Context, req exchange.ReverseQuoteRequest, validAfter, validBefore uint64, authNonce, authSig string) (exchange.RedeemSwapOrder, error)
}

// DeviceKeyLookup optionally returns the factory-provisioned Ed25519 K_DEVICE_HW public key for a device.
type DeviceKeyLookup func(branch, device string) ed25519.PublicKey

// RentalRedeemRecord tracks the return -> reverse-swap -> wipe lifecycle of one rental assignment.
type RentalRedeemRecord struct {
	AssignmentID       string    `json:"assignmentId"`
	BranchID           string    `json:"branchId"`
	DeviceID           string    `json:"deviceId"`
	Generation         int64     `json:"generation"`
	BoardAddr          string    `json:"boardAddr"`
	ReturnEvmAddr      string    `json:"returnEvmAddr,omitempty"`
	RemainingKRWC      string    `json:"remainingKrwc"`
	USDCRedeemed       string    `json:"usdcRedeemed"`
	RedeemID           string    `json:"redeemId,omitempty"`
	TxHash8283         string    `json:"txHash8283,omitempty"`
	TxHash11155111     string    `json:"txHash11155111,omitempty"`
	WipeNonce          string    `json:"wipeNonce,omitempty"`
	WipeAttestationHex string    `json:"wipeAttestationHex,omitempty"`
	WipeProofDigest    string    `json:"wipeProofDigest,omitempty"`
	WipeVerified       bool      `json:"wipeVerified"`
	OpenOrders         int       `json:"openOrders"`
	State              string    `json:"state"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// RentalRedeemStore persists RentalRedeemRecord values (PostgreSQL or in-memory).
type RentalRedeemStore interface {
	Upsert(ctx context.Context, rec RentalRedeemRecord) (RentalRedeemRecord, error)
	Get(ctx context.Context, branch, device string, generation int64) (RentalRedeemRecord, error)
	List(ctx context.Context, branch string, limit int) ([]RentalRedeemRecord, error)
}

// WipeReplayStore is an optional RentalRedeemStore extension that tracks consumed
// wipe nonces, attestation digests, and finalized assignment IDs across orchestrator instances.
type WipeReplayStore interface {
	HasConsumedWipe(ctx context.Context, wipeNonce, wipeProofDigest string) (bool, error)
	HasAssignmentConflict(ctx context.Context, assignmentID, branch, device string, generation int64) (bool, error)
	RecordConsumedWipe(wipeNonce, wipeProofDigest, assignmentID string)
}

func normalizeHexLower(v string) string {
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(v)), "0x")
	if clean == "" {
		return ""
	}
	return "0x" + clean
}

func isSettlementWipeFinalized(rec RentalRedeemRecord) bool {
	return rec.WipeVerified || rec.WipeProofDigest != "" || rec.State == "closed" || rec.State == "wiped_factory"
}

// MemoryRentalRedeemStore implements RentalRedeemStore in memory for standalone dev mode and tests.
type MemoryRentalRedeemStore struct {
	mu              sync.RWMutex
	records         map[string]RentalRedeemRecord // assignmentId -> record
	consumedNonces  map[string]string             // normalized 0x-wipeNonce -> assignmentId
	consumedDigests map[string]string             // normalized 0x-wipeProofDigest -> assignmentId
	clock           func() time.Time
}

func NewMemoryRentalRedeemStore(clock func() time.Time) *MemoryRentalRedeemStore {
	if clock == nil {
		clock = time.Now
	}
	return &MemoryRentalRedeemStore{
		records:         make(map[string]RentalRedeemRecord),
		consumedNonces:  make(map[string]string),
		consumedDigests: make(map[string]string),
		clock:           clock,
	}
}

func mergeRentalRedeemRecord(prev, next RentalRedeemRecord) RentalRedeemRecord {
	out := next
	if prev.AssignmentID != "" {
		out.AssignmentID = prev.AssignmentID
	}
	if out.BoardAddr == "" {
		out.BoardAddr = prev.BoardAddr
	}
	if out.ReturnEvmAddr == "" {
		out.ReturnEvmAddr = prev.ReturnEvmAddr
	}
	if out.RedeemID == "" {
		out.RedeemID = prev.RedeemID
	}
	if out.TxHash8283 == "" {
		out.TxHash8283 = prev.TxHash8283
	}
	if out.TxHash11155111 == "" {
		out.TxHash11155111 = prev.TxHash11155111
	}
	if out.WipeNonce == "" {
		out.WipeNonce = prev.WipeNonce
	}
	if out.WipeAttestationHex == "" {
		out.WipeAttestationHex = prev.WipeAttestationHex
	}
	if out.WipeProofDigest == "" {
		out.WipeProofDigest = prev.WipeProofDigest
	}
	if prev.WipeVerified {
		out.WipeVerified = true
	}
	if out.RemainingKRWC == "" {
		out.RemainingKRWC = prev.RemainingKRWC
	}
	if out.USDCRedeemed == "" || (out.USDCRedeemed == "0" && prev.USDCRedeemed != "" && prev.USDCRedeemed != "0") {
		out.USDCRedeemed = prev.USDCRedeemed
	}
	return out
}

func (m *MemoryRentalRedeemStore) Upsert(_ context.Context, rec RentalRedeemRecord) (RentalRedeemRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.records == nil {
		m.records = make(map[string]RentalRedeemRecord)
	}
	if existing, ok := m.records[rec.AssignmentID]; ok {
		rec = mergeRentalRedeemRecord(existing, rec)
	} else {
		for key, existing := range m.records {
			if existing.BranchID == rec.BranchID && existing.DeviceID == rec.DeviceID && existing.Generation == rec.Generation {
				rec = mergeRentalRedeemRecord(existing, rec)
				rec.AssignmentID = key
				break
			}
		}
	}
	clock := m.clock
	if clock == nil {
		clock = time.Now
	}
	rec.UpdatedAt = clock().UTC()
	m.records[rec.AssignmentID] = rec
	if rec.WipeVerified || rec.WipeProofDigest != "" {
		if n := normalizeHexLower(rec.WipeNonce); n != "" {
			if m.consumedNonces == nil {
				m.consumedNonces = make(map[string]string)
			}
			m.consumedNonces[n] = rec.AssignmentID
		}
		if d := normalizeHexLower(rec.WipeProofDigest); d != "" {
			if m.consumedDigests == nil {
				m.consumedDigests = make(map[string]string)
			}
			m.consumedDigests[d] = rec.AssignmentID
		}
	}
	return rec, nil
}

func (m *MemoryRentalRedeemStore) HasConsumedWipe(_ context.Context, wipeNonce, wipeProofDigest string) (bool, error) {
	n := normalizeHexLower(wipeNonce)
	d := normalizeHexLower(wipeProofDigest)
	m.mu.RLock()
	defer m.mu.RUnlock()
	if n != "" {
		if _, ok := m.consumedNonces[n]; ok {
			return true, nil
		}
	}
	if d != "" {
		if _, ok := m.consumedDigests[d]; ok {
			return true, nil
		}
		for _, r := range m.records {
			if (r.WipeVerified || r.WipeProofDigest != "") && strings.EqualFold(r.WipeProofDigest, d) {
				return true, nil
			}
		}
	}
	return false, nil
}

func (m *MemoryRentalRedeemStore) HasAssignmentConflict(_ context.Context, assignmentID, branch, device string, generation int64) (bool, error) {
	if assignmentID == "" {
		return false, nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	existing, ok := m.records[assignmentID]
	if !ok {
		return false, nil
	}
	if isSettlementWipeFinalized(existing) {
		return true, nil
	}
	return existing.BranchID != branch || existing.DeviceID != device || existing.Generation != generation, nil
}

func (m *MemoryRentalRedeemStore) RecordConsumedWipe(wipeNonce, wipeProofDigest, assignmentID string) {
	n := normalizeHexLower(wipeNonce)
	d := normalizeHexLower(wipeProofDigest)
	if n == "" && d == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if n != "" {
		if m.consumedNonces == nil {
			m.consumedNonces = make(map[string]string)
		}
		m.consumedNonces[n] = assignmentID
	}
	if d != "" {
		if m.consumedDigests == nil {
			m.consumedDigests = make(map[string]string)
		}
		m.consumedDigests[d] = assignmentID
	}
}

func (m *MemoryRentalRedeemStore) Get(_ context.Context, branch, device string, generation int64) (RentalRedeemRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var best *RentalRedeemRecord
	for _, r := range m.records {
		if r.BranchID == branch && r.DeviceID == device && (generation <= 0 || r.Generation == generation) {
			if best == nil || r.Generation > best.Generation {
				cp := r
				best = &cp
			}
		}
	}
	if best == nil {
		return RentalRedeemRecord{}, ErrRedeemRecordNotFound
	}
	return *best, nil
}

func (m *MemoryRentalRedeemStore) List(_ context.Context, branch string, limit int) ([]RentalRedeemRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	out := make([]RentalRedeemRecord, 0, len(m.records))
	for _, r := range m.records {
		if branch != "" && r.BranchID != branch {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// PostgresRentalRedeemStore persists records via migration 131/132 SECURITY DEFINER functions.
type PostgresRentalRedeemStore struct {
	DB                  *pgxpool.Pool
	mu                  sync.RWMutex
	consumedNonces      map[string]string // normalized 0x-wipeNonce -> assignmentId
	consumedDigests     map[string]string // normalized 0x-wipeProofDigest -> assignmentId
	consumedAssignments map[string]struct{}
	nonceByAssignment   map[string]string // assignmentId -> normalized 0x-wipeNonce
}

type pgRentalReturnRow struct {
	AssignmentID       string      `json:"assignment_id"`
	BranchID           string      `json:"branch_id"`
	DeviceID           string      `json:"device_id"`
	Generation         int64       `json:"generation"`
	BoardAddr          string      `json:"board_addr"`
	ReturnEvmAddr      string      `json:"return_evm_addr"`
	RemainingKRWC      json.Number `json:"remaining_krwc"`
	USDCRedeemed       json.Number `json:"usdc_redeemed"`
	RedeemID           string      `json:"redeem_id"`
	TxHash8283         string      `json:"tx_hash_8283"`
	TxHash11155111     string      `json:"tx_hash_11155111"`
	OpenOrders         int         `json:"open_orders"`
	WipeNonce          string      `json:"wipe_nonce"`
	WipeAttestationHex string      `json:"wipe_attestation_hex"`
	WipeProofDigest    string      `json:"wipe_proof_digest"`
	State              string      `json:"state"`
	UpdatedAt          time.Time   `json:"updated_at"`
}

func normalizePgByteaHex(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = strings.TrimPrefix(s, `\x`)
	s = strings.TrimPrefix(s, `\X`)
	return normalizeHexLower(s)
}

func (r pgRentalReturnRow) toRecord() RentalRedeemRecord {
	rem := r.RemainingKRWC.String()
	if rem == "" {
		rem = "0"
	}
	usdc := r.USDCRedeemed.String()
	if usdc == "" {
		usdc = "0"
	}
	return RentalRedeemRecord{
		AssignmentID:       r.AssignmentID,
		BranchID:           r.BranchID,
		DeviceID:           r.DeviceID,
		Generation:         r.Generation,
		BoardAddr:          r.BoardAddr,
		ReturnEvmAddr:      r.ReturnEvmAddr,
		RemainingKRWC:      rem,
		USDCRedeemed:       usdc,
		RedeemID:           r.RedeemID,
		TxHash8283:         r.TxHash8283,
		TxHash11155111:     r.TxHash11155111,
		OpenOrders:         r.OpenOrders,
		WipeNonce:          normalizePgByteaHex(r.WipeNonce),
		WipeAttestationHex: r.WipeAttestationHex,
		WipeProofDigest:    r.WipeProofDigest,
		WipeVerified:       r.WipeProofDigest != "",
		State:              r.State,
		UpdatedAt:          r.UpdatedAt,
	}
}

func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func decodeOptionalNonce32(hexNonce string) []byte {
	n := normalizeHexLower(hexNonce)
	if n == "" {
		return nil
	}
	raw, err := hex.DecodeString(strings.TrimPrefix(n, "0x"))
	if err != nil || len(raw) != modeAttestNonceSize || isAllZero(raw) {
		return nil
	}
	return raw
}

func isPgErrorCode(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}

func isPgWipeReplayError(err error) bool {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	if pgErr.Code == "42501" {
		return true
	}
	if pgErr.Code == "23505" {
		con := strings.ToLower(pgErr.ConstraintName)
		if strings.Contains(con, "wipe_nonce") || strings.Contains(con, "wipe_proof_digest") {
			return true
		}
	}
	return false
}

func (p *PostgresRentalRedeemStore) upsertRaw(ctx context.Context, rec RentalRedeemRecord) ([]byte, error) {
	var raw []byte
	wipeNonceBytes := decodeOptionalNonce32(rec.WipeNonce)
	err := p.DB.QueryRow(ctx,
		`SELECT ledger.upsert_rental_return_settlement($1,$2,$3,$4,$5,$6,$7::text::numeric,$8::text::numeric,$9,$10,$11,$12,$13,$14,$15,$16)`,
		rec.AssignmentID, rec.BranchID, rec.DeviceID, rec.Generation,
		nullableStr(rec.BoardAddr), nullableStr(rec.ReturnEvmAddr),
		rec.RemainingKRWC, rec.USDCRedeemed,
		nullableStr(rec.RedeemID), nullableStr(rec.WipeAttestationHex),
		nullableStr(rec.WipeProofDigest), rec.State,
		nullableStr(rec.TxHash8283), nullableStr(rec.TxHash11155111), rec.OpenOrders,
		wipeNonceBytes,
	).Scan(&raw)
	if isPgErrorCode(err, "42883") {
		// Backward-compatible fallback for databases at migration 132 before 133 adds wipe_nonce ($16).
		err = p.DB.QueryRow(ctx,
			`SELECT ledger.upsert_rental_return_settlement($1,$2,$3,$4,$5,$6,$7::text::numeric,$8::text::numeric,$9,$10,$11,$12,$13,$14,$15)`,
			rec.AssignmentID, rec.BranchID, rec.DeviceID, rec.Generation,
			nullableStr(rec.BoardAddr), nullableStr(rec.ReturnEvmAddr),
			rec.RemainingKRWC, rec.USDCRedeemed,
			nullableStr(rec.RedeemID), nullableStr(rec.WipeAttestationHex),
			nullableStr(rec.WipeProofDigest), rec.State,
			nullableStr(rec.TxHash8283), nullableStr(rec.TxHash11155111), rec.OpenOrders,
		).Scan(&raw)
	}
	if isPgErrorCode(err, "42883") {
		// Backward-compatible fallback for databases at migration 131 before 132 adds the 3 trailing args.
		err = p.DB.QueryRow(ctx,
			`SELECT ledger.upsert_rental_return_settlement($1,$2,$3,$4,$5,$6,$7::text::numeric,$8::text::numeric,$9,$10,$11,$12)`,
			rec.AssignmentID, rec.BranchID, rec.DeviceID, rec.Generation,
			nullableStr(rec.BoardAddr), nullableStr(rec.ReturnEvmAddr),
			rec.RemainingKRWC, rec.USDCRedeemed,
			nullableStr(rec.RedeemID), nullableStr(rec.WipeAttestationHex),
			nullableStr(rec.WipeProofDigest), rec.State,
		).Scan(&raw)
	}
	return raw, err
}

func (p *PostgresRentalRedeemStore) Upsert(ctx context.Context, rec RentalRedeemRecord) (RentalRedeemRecord, error) {
	if rec.RemainingKRWC == "" {
		rec.RemainingKRWC = "0"
	}
	if rec.USDCRedeemed == "" {
		rec.USDCRedeemed = "0"
	}
	if prev, err := p.Get(ctx, rec.BranchID, rec.DeviceID, rec.Generation); err == nil && prev.AssignmentID != "" {
		rec = mergeRentalRedeemRecord(prev, rec)
	}
	raw, err := p.upsertRaw(ctx, rec)
	if isPgWipeReplayError(err) {
		return RentalRedeemRecord{}, fmt.Errorf("%w: %v", ErrWipeAttestationReplay, err)
	}
	if isPgErrorCode(err, "23505") {
		// Handle concurrent insert or retry with a fresh assignmentId for the same (branch_id, device_id, generation).
		if prev, gErr := p.Get(ctx, rec.BranchID, rec.DeviceID, rec.Generation); gErr == nil && prev.AssignmentID != "" {
			rec = mergeRentalRedeemRecord(prev, rec)
			raw, err = p.upsertRaw(ctx, rec)
			if isPgWipeReplayError(err) {
				return RentalRedeemRecord{}, fmt.Errorf("%w: %v", ErrWipeAttestationReplay, err)
			}
		}
	}
	if err != nil {
		return RentalRedeemRecord{}, err
	}
	var row pgRentalReturnRow
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&row); err != nil {
		return RentalRedeemRecord{}, err
	}
	out := row.toRecord()
	if out.TxHash8283 == "" {
		out.TxHash8283 = rec.TxHash8283
	}
	if out.TxHash11155111 == "" {
		out.TxHash11155111 = rec.TxHash11155111
	}
	if out.OpenOrders == 0 {
		out.OpenOrders = rec.OpenOrders
	}
	if out.WipeNonce == "" {
		out.WipeNonce = rec.WipeNonce
	}
	if out.WipeVerified || out.WipeProofDigest != "" || out.WipeNonce != "" {
		p.RecordConsumedWipe(out.WipeNonce, out.WipeProofDigest, out.AssignmentID)
	}
	return out, nil
}

func (p *PostgresRentalRedeemStore) Get(ctx context.Context, branch, device string, generation int64) (RentalRedeemRecord, error) {
	var genArg *int64
	if generation > 0 {
		genArg = &generation
	}
	var raw []byte
	if err := p.DB.QueryRow(ctx, `SELECT ledger.get_rental_return_settlement($1,$2,$3)`, branch, device, genArg).Scan(&raw); err != nil {
		return RentalRedeemRecord{}, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return RentalRedeemRecord{}, ErrRedeemRecordNotFound
	}
	var row pgRentalReturnRow
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&row); err != nil {
		return RentalRedeemRecord{}, err
	}
	out := row.toRecord()
	if out.WipeNonce == "" && out.AssignmentID != "" {
		p.mu.RLock()
		if nonce, ok := p.nonceByAssignment[out.AssignmentID]; ok {
			out.WipeNonce = nonce
		}
		p.mu.RUnlock()
	}
	if out.WipeVerified && (out.WipeProofDigest != "" || out.WipeNonce != "") {
		p.RecordConsumedWipe(out.WipeNonce, out.WipeProofDigest, out.AssignmentID)
	}
	return out, nil
}

func (p *PostgresRentalRedeemStore) List(ctx context.Context, branch string, limit int) ([]RentalRedeemRecord, error) {
	var raw []byte
	if err := p.DB.QueryRow(ctx, `SELECT ledger.list_rental_return_settlements($1,$2)`, nullableStr(branch), limit).Scan(&raw); err != nil {
		return nil, err
	}
	var rows []pgRentalReturnRow
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	if err := dec.Decode(&rows); err != nil {
		return nil, err
	}
	out := make([]RentalRedeemRecord, 0, len(rows))
	p.mu.RLock()
	for _, r := range rows {
		rec := r.toRecord()
		if rec.WipeNonce == "" && rec.AssignmentID != "" {
			if nonce, ok := p.nonceByAssignment[rec.AssignmentID]; ok {
				rec.WipeNonce = nonce
			}
		}
		out = append(out, rec)
	}
	p.mu.RUnlock()
	return out, nil
}

func (p *PostgresRentalRedeemStore) HasConsumedWipe(ctx context.Context, wipeNonce, wipeProofDigest string) (bool, error) {
	n := normalizeHexLower(wipeNonce)
	d := normalizeHexLower(wipeProofDigest)
	p.mu.RLock()
	if n != "" {
		if _, ok := p.consumedNonces[n]; ok {
			p.mu.RUnlock()
			return true, nil
		}
	}
	if d != "" {
		if _, ok := p.consumedDigests[d]; ok {
			p.mu.RUnlock()
			return true, nil
		}
	}
	p.mu.RUnlock()

	if p.DB != nil && (n != "" || d != "") {
		var consumed bool
		err := p.DB.QueryRow(ctx, `SELECT ledger.has_consumed_rental_wipe($1, $2)`,
			decodeOptionalNonce32(n), nullableStr(d)).Scan(&consumed)
		if err != nil {
			return false, err
		}
		if consumed {
			p.RecordConsumedWipe(n, d, "")
			return true, nil
		}
	}
	return false, nil
}

func (p *PostgresRentalRedeemStore) HasAssignmentConflict(ctx context.Context, assignmentID, branch, device string, generation int64) (bool, error) {
	if assignmentID == "" {
		return false, nil
	}
	p.mu.RLock()
	if _, ok := p.consumedAssignments[assignmentID]; ok {
		p.mu.RUnlock()
		return true, nil
	}
	p.mu.RUnlock()

	if p.DB != nil {
		var conflict bool
		err := p.DB.QueryRow(ctx, `SELECT ledger.has_rental_assignment_conflict($1::uuid, $2::uuid, $3, $4)`,
			assignmentID, branch, device, generation).Scan(&conflict)
		if err != nil {
			return false, err
		}
		if conflict {
			p.RecordConsumedWipe("", "", assignmentID)
			return true, nil
		}
	}
	return false, nil
}

func (p *PostgresRentalRedeemStore) RecordConsumedWipe(wipeNonce, wipeProofDigest, assignmentID string) {
	n := normalizeHexLower(wipeNonce)
	d := normalizeHexLower(wipeProofDigest)
	if n == "" && d == "" && assignmentID == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if assignmentID != "" {
		if p.consumedAssignments == nil {
			p.consumedAssignments = make(map[string]struct{})
		}
		p.consumedAssignments[assignmentID] = struct{}{}
	}
	if n != "" {
		if p.consumedNonces == nil {
			p.consumedNonces = make(map[string]string)
		}
		p.consumedNonces[n] = assignmentID
		if assignmentID != "" {
			if p.nonceByAssignment == nil {
				p.nonceByAssignment = make(map[string]string)
			}
			p.nonceByAssignment[assignmentID] = n
		}
	}
	if d != "" {
		if p.consumedDigests == nil {
			p.consumedDigests = make(map[string]string)
		}
		p.consumedDigests[d] = assignmentID
	}
}

// RentalRedeemWipeRequest is the operator payload for POST /v2/operations/rental/{branch}/{device}/redeem-wipe.
type RentalRedeemWipeRequest struct {
	AssignmentID       string `json:"assignmentId"`
	Generation         int64  `json:"generation"`
	BoardAddr          string `json:"boardAddr"`
	ReturnEvmAddr      string `json:"returnEvmAddr"`
	OriginDepositID    string `json:"originDepositId,omitempty"`
	ResidualWonAmount  string `json:"residualWonAmount,omitempty"` // in 0.01 won; if empty reads from BalanceReader
	ValidAfter         uint64 `json:"validAfter,omitempty"`
	ValidBefore        uint64 `json:"validBefore,omitempty"`
	AuthNonce          string `json:"authNonce,omitempty"`
	EIP3009AuthSig     string `json:"eip3009AuthSig,omitempty"`
	WipeNonce          string `json:"wipeNonce,omitempty"`
	WipeAttestationHex string `json:"wipeAttestationHex,omitempty"`
}

// RentalWipeAuthRequest is the operator payload for POST /v2/operations/rental/{branch}/{device}/wipe-authorization (Contract C).
type RentalWipeAuthRequest struct {
	AssignmentID string `json:"assignmentId"`
	Generation   int64  `json:"generation"`
	HwUIDHex     string `json:"hwUidHex"`
	BoardAddr    string `json:"boardAddr,omitempty"`
}

// RentalWipeAuthResponse is the signed operator wipe challenge bundle returned to P05 console / P02 mobile (Contract C).
type RentalWipeAuthResponse struct {
	Status             string `json:"status"`
	BranchID           string `json:"branchId"`
	DeviceID           string `json:"deviceId"`
	AssignmentID       string `json:"assignmentId"`
	Generation         int64  `json:"generation"`
	HwUIDHex           string `json:"hwUidHex"`
	WipeNonce          string `json:"wipeNonce"`
	OperatorWipeSigHex string `json:"operatorWipeSigHex"`
	ExpiresAt          string `json:"expiresAt"`
}

type pendingWipeAuth struct {
	BranchID     string
	DeviceID     string
	AssignmentID string
	Generation   int64
	HwUIDHex     string
	ExpiresAt    time.Time
}

// RentalRedeemOrchestrator coordinates zero-open-order verification, residual KRWC reverse-swap,
// operator wipe authorization issuance (Contract C), and 0x8d wipe attestation recording.
type RentalRedeemOrchestrator struct {
	OpenOrders       OpenOrdersChecker
	Balances         BoardBalanceReader
	Swapper          ReverseSwapper
	DeviceKeys       DeviceKeyLookup
	OperatorWipeKey  ed25519.PrivateKey
	BoardLookup      func(ctx context.Context, branch, device string, generation int64) (common.Address, error)
	BranchAuthorizer func(ctx context.Context, principal service.Principal, branch string) bool
	Store            RentalRedeemStore
	Now              func() time.Time
	WipeAuthTTL      time.Duration
	// DevMode relaxes mTLS/Origin checks ONLY when explicitly enabled for local demo testing.
	DevMode bool

	mu               sync.Mutex
	consumedNonces   map[string]struct{}
	consumedDigests  map[string]struct{}
	inFlightTargets  map[string]struct{}
	inFlightNonces   map[string]struct{}
	inFlightDigests  map[string]struct{}
	pendingWipeAuths map[string]pendingWipeAuth
}

func (o *RentalRedeemOrchestrator) now() time.Time {
	if o.Now != nil {
		return o.Now().UTC()
	}
	return time.Now().UTC()
}

func (o *RentalRedeemOrchestrator) wipeAuthTTL() time.Duration {
	if o.WipeAuthTTL > 0 {
		return o.WipeAuthTTL
	}
	return defaultWipeAuthTTL
}

func principalAuthorizedForBranch(p service.Principal, branchID string) bool {
	target := strings.TrimSpace(branchID)
	if len(p.Grants) == 0 || target == "" {
		return false
	}
	for _, g := range p.Grants {
		if strings.EqualFold(strings.TrimSpace(g.Domain), target) {
			return true
		}
	}
	return false
}

func (o *RentalRedeemOrchestrator) authorizeBranch(ctx context.Context, p service.Principal, branch string) bool {
	if o.BranchAuthorizer != nil {
		return o.BranchAuthorizer(ctx, p, branch)
	}
	return principalAuthorizedForBranch(p, branch)
}

func (o *RentalRedeemOrchestrator) validatePendingWipeAuth(branch, device string, generation int64, wipeNonceHex string, parsed *ParsedWipeAttestation) error {
	if wipeNonceHex == "" {
		return nil
	}
	now := o.now()
	o.mu.Lock()
	defer o.mu.Unlock()
	entry, ok := o.pendingWipeAuths[wipeNonceHex]
	if !ok {
		return nil
	}
	if now.After(entry.ExpiresAt) {
		delete(o.pendingWipeAuths, wipeNonceHex)
		return fmt.Errorf("%w: issued wipe authorization expired", ErrInvalidWipeAttestation)
	}
	if !strings.EqualFold(entry.BranchID, branch) || !strings.EqualFold(entry.DeviceID, device) || entry.Generation != generation {
		return fmt.Errorf("%w: wipeNonce bound to a different rental target", ErrInvalidWipeAttestation)
	}
	if parsed != nil {
		gotHw := "0x" + hex.EncodeToString(parsed.HwUID[:])
		if !strings.EqualFold(gotHw, entry.HwUIDHex) {
			return fmt.Errorf("%w: wipe attestation hwUid mismatch", ErrInvalidWipeAttestation)
		}
	}
	return nil
}

// IssueWipeAuthorization verifies fail-closed preconditions (zero open orders, zero or settled
// residual balance, non-finalized settlement) and signs the Contract C 76-byte operator wipe digest.
func (o *RentalRedeemOrchestrator) IssueWipeAuthorization(ctx context.Context, branch, device string, req RentalWipeAuthRequest) (RentalWipeAuthResponse, error) {
	if len(o.OperatorWipeKey) != ed25519.PrivateKeySize {
		return RentalWipeAuthResponse{}, ErrWipeAuthNotConfigured
	}
	if o.Store == nil || !uuidV4Regexp.MatchString(branch) || strings.TrimSpace(device) == "" ||
		!uuidV4Regexp.MatchString(req.AssignmentID) || req.Generation <= 0 {
		return RentalWipeAuthResponse{}, ErrInvalidRedeemWipeInput
	}
	hwUID, err := parseHwUID16(req.HwUIDHex)
	if err != nil {
		return RentalWipeAuthResponse{}, err
	}
	hwUIDHex := "0x" + hex.EncodeToString(hwUID[:])

	// Check existing settlement state & assignment conflicts before issuing any signature.
	prev, getErr := o.Store.Get(ctx, branch, device, req.Generation)
	hasPrev := false
	if getErr == nil {
		hasPrev = true
		if isSettlementWipeFinalized(prev) {
			return RentalWipeAuthResponse{}, fmt.Errorf("%w: settlement already finalized (state=%s)", ErrWipeAttestationReplay, prev.State)
		}
	} else if !errors.Is(getErr, ErrRedeemRecordNotFound) {
		return RentalWipeAuthResponse{}, getErr
	}

	if rs, ok := o.Store.(WipeReplayStore); ok {
		conflict, cErr := rs.HasAssignmentConflict(ctx, req.AssignmentID, branch, device, req.Generation)
		if cErr != nil {
			return RentalWipeAuthResponse{}, cErr
		}
		if conflict {
			return RentalWipeAuthResponse{}, fmt.Errorf("%w: assignmentId %s conflict", ErrWipeAttestationReplay, req.AssignmentID)
		}
	}

	// Resolve board address from request, prior settlement record, or BoardLookup.
	var board common.Address
	if trimmedBoard := strings.TrimSpace(req.BoardAddr); trimmedBoard != "" {
		if !common.IsHexAddress(trimmedBoard) || common.HexToAddress(trimmedBoard) == (common.Address{}) {
			return RentalWipeAuthResponse{}, ErrInvalidRedeemWipeInput
		}
		board = common.HexToAddress(trimmedBoard)
		if hasPrev && prev.BoardAddr != "" && !strings.EqualFold(prev.BoardAddr, board.Hex()) {
			return RentalWipeAuthResponse{}, fmt.Errorf("%w: boardAddr mismatch", ErrInvalidRedeemWipeInput)
		}
	} else if hasPrev && prev.BoardAddr != "" {
		board = common.HexToAddress(prev.BoardAddr)
	} else if o.BoardLookup != nil {
		lookedUp, lErr := o.BoardLookup(ctx, branch, device, req.Generation)
		if lErr != nil {
			return RentalWipeAuthResponse{}, lErr
		}
		board = lookedUp
	}

	if board == (common.Address{}) && (o.OpenOrders != nil || o.Balances != nil) {
		return RentalWipeAuthResponse{}, fmt.Errorf("%w: boardAddr required to verify open orders and residual balance", ErrInvalidRedeemWipeInput)
	}

	// Precondition 2: OpenOrders == 0.
	if o.OpenOrders != nil {
		openCount, oErr := o.OpenOrders.CountOpenOrders(ctx, board)
		if oErr != nil {
			return RentalWipeAuthResponse{}, oErr
		}
		if openCount > 0 {
			return RentalWipeAuthResponse{}, fmt.Errorf("%w (%d open)", ErrOpenOrdersRemaining, openCount)
		}
	}

	// Precondition 3: Residual KRWC == 0 OR already redeemed_11155111 / wiped_factory.
	alreadySettled := hasPrev && (prev.State == "redeemed_11155111" || prev.State == "wiped_factory")
	if !alreadySettled && o.Balances != nil {
		bal, bErr := o.Balances.ResidualWon(ctx, board)
		if bErr != nil {
			return RentalWipeAuthResponse{}, bErr
		}
		if bal != nil && bal.Sign() > 0 {
			return RentalWipeAuthResponse{}, fmt.Errorf("%w (%s)", ErrResidualBalanceRemaining, bal.String())
		}
	}

	wipeNonce, err := generateNonZeroNonce32()
	if err != nil {
		return RentalWipeAuthResponse{}, err
	}
	digest, err := RentalWipeAuthDigest(hwUID, uint64(req.Generation), wipeNonce)
	if err != nil {
		return RentalWipeAuthResponse{}, err
	}
	opSig := ed25519.Sign(o.OperatorWipeKey, digest[:])

	now := o.now()
	expiresAt := now.Add(o.wipeAuthTTL()).Truncate(time.Second)
	wipeNonceHex := "0x" + hex.EncodeToString(wipeNonce[:])

	o.mu.Lock()
	if o.pendingWipeAuths == nil {
		o.pendingWipeAuths = make(map[string]pendingWipeAuth)
	}
	for k, v := range o.pendingWipeAuths {
		if now.After(v.ExpiresAt) {
			delete(o.pendingWipeAuths, k)
		}
	}
	if len(o.pendingWipeAuths) >= maxPendingWipeAuths {
		var oldestKey string
		var oldestExp time.Time
		for k, v := range o.pendingWipeAuths {
			if oldestKey == "" || v.ExpiresAt.Before(oldestExp) {
				oldestKey = k
				oldestExp = v.ExpiresAt
			}
		}
		if oldestKey != "" {
			delete(o.pendingWipeAuths, oldestKey)
		}
	}
	o.pendingWipeAuths[wipeNonceHex] = pendingWipeAuth{
		BranchID:     branch,
		DeviceID:     device,
		AssignmentID: req.AssignmentID,
		Generation:   req.Generation,
		HwUIDHex:     hwUIDHex,
		ExpiresAt:    expiresAt,
	}
	o.mu.Unlock()

	return RentalWipeAuthResponse{
		Status:             "ok",
		BranchID:           branch,
		DeviceID:           device,
		AssignmentID:       req.AssignmentID,
		Generation:         req.Generation,
		HwUIDHex:           hwUIDHex,
		WipeNonce:          wipeNonceHex,
		OperatorWipeSigHex: "0x" + hex.EncodeToString(opSig),
		ExpiresAt:          expiresAt.Format(time.RFC3339),
	}, nil
}

func (o *RentalRedeemOrchestrator) acquireExecution(targetKey, wipeNonceHex, wipeProofDigest string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.inFlightTargets == nil {
		o.inFlightTargets = make(map[string]struct{})
	}
	if o.inFlightNonces == nil {
		o.inFlightNonces = make(map[string]struct{})
	}
	if o.inFlightDigests == nil {
		o.inFlightDigests = make(map[string]struct{})
	}
	if _, busy := o.inFlightTargets[targetKey]; busy {
		return fmt.Errorf("%w: concurrent redeem-wipe already in progress", ErrWipeAttestationReplay)
	}
	if wipeNonceHex != "" {
		if _, used := o.consumedNonces[wipeNonceHex]; used {
			return fmt.Errorf("%w: wipeNonce already consumed", ErrWipeAttestationReplay)
		}
		if _, busy := o.inFlightNonces[wipeNonceHex]; busy {
			return fmt.Errorf("%w: wipeNonce already in progress", ErrWipeAttestationReplay)
		}
	}
	if wipeProofDigest != "" {
		if _, used := o.consumedDigests[wipeProofDigest]; used {
			return fmt.Errorf("%w: wipe attestation digest already consumed", ErrWipeAttestationReplay)
		}
		if _, busy := o.inFlightDigests[wipeProofDigest]; busy {
			return fmt.Errorf("%w: wipe attestation digest already in progress", ErrWipeAttestationReplay)
		}
	}
	o.inFlightTargets[targetKey] = struct{}{}
	if wipeNonceHex != "" {
		o.inFlightNonces[wipeNonceHex] = struct{}{}
	}
	if wipeProofDigest != "" {
		o.inFlightDigests[wipeProofDigest] = struct{}{}
	}
	return nil
}

func (o *RentalRedeemOrchestrator) releaseExecution(targetKey, wipeNonceHex, wipeProofDigest string, committedWipe bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if committedWipe {
		if wipeNonceHex != "" {
			if o.consumedNonces == nil {
				o.consumedNonces = make(map[string]struct{})
			}
			o.consumedNonces[wipeNonceHex] = struct{}{}
			delete(o.pendingWipeAuths, wipeNonceHex)
		}
		if wipeProofDigest != "" {
			if o.consumedDigests == nil {
				o.consumedDigests = make(map[string]struct{})
			}
			o.consumedDigests[wipeProofDigest] = struct{}{}
		}
	}
	delete(o.inFlightTargets, targetKey)
	if wipeNonceHex != "" {
		delete(o.inFlightNonces, wipeNonceHex)
	}
	if wipeProofDigest != "" {
		delete(o.inFlightDigests, wipeProofDigest)
	}
}

// Execute runs the redeem-wipe workflow atomically for one rental device return.
func (o *RentalRedeemOrchestrator) Execute(ctx context.Context, branch, device string, req RentalRedeemWipeRequest) (RentalRedeemRecord, error) {
	if o.Store == nil || !uuidV4Regexp.MatchString(branch) || strings.TrimSpace(device) == "" ||
		!uuidV4Regexp.MatchString(req.AssignmentID) || req.Generation <= 0 || !common.IsHexAddress(req.BoardAddr) {
		return RentalRedeemRecord{}, ErrInvalidRedeemWipeInput
	}
	board := common.HexToAddress(req.BoardAddr)
	if board == (common.Address{}) {
		return RentalRedeemRecord{}, ErrInvalidRedeemWipeInput
	}
	if req.ReturnEvmAddr != "" && (!common.IsHexAddress(req.ReturnEvmAddr) || common.HexToAddress(req.ReturnEvmAddr) == (common.Address{})) {
		return RentalRedeemRecord{}, ErrInvalidRedeemWipeInput
	}

	// Step 1: Verify zero open orders before sweeping or wiping.
	if o.OpenOrders != nil {
		openCount, err := o.OpenOrders.CountOpenOrders(ctx, board)
		if err != nil {
			return RentalRedeemRecord{}, err
		}
		if openCount > 0 {
			return RentalRedeemRecord{
				AssignmentID: req.AssignmentID,
				BranchID:     branch,
				DeviceID:     device,
				Generation:   req.Generation,
				BoardAddr:    strings.ToLower(board.Hex()),
				OpenOrders:   openCount,
				State:        "pending_sweep",
			}, fmt.Errorf("%w (%d open)", ErrOpenOrdersRemaining, openCount)
		}
	}

	// Step 2: Determine authoritative residual KRWC balance (in 0.01 won).
	var clientExpected *big.Int
	if trimmed := strings.TrimSpace(req.ResidualWonAmount); trimmed != "" {
		parsed, ok := new(big.Int).SetString(trimmed, 10)
		if !ok || parsed.Sign() < 0 {
			return RentalRedeemRecord{}, ErrInvalidRedeemWipeInput
		}
		clientExpected = parsed
	}
	residual := new(big.Int)
	if o.Balances != nil {
		bal, err := o.Balances.ResidualWon(ctx, board)
		if err != nil {
			return RentalRedeemRecord{}, err
		}
		if bal != nil && bal.Sign() > 0 {
			residual = new(big.Int).Set(bal)
		}
		if clientExpected != nil && clientExpected.Cmp(residual) != 0 {
			return RentalRedeemRecord{
				AssignmentID:  req.AssignmentID,
				BranchID:      branch,
				DeviceID:      device,
				Generation:    req.Generation,
				BoardAddr:     strings.ToLower(board.Hex()),
				ReturnEvmAddr: strings.ToLower(req.ReturnEvmAddr),
				RemainingKRWC: residual.String(),
				USDCRedeemed:  "0",
				State:         "pending_sweep",
			}, fmt.Errorf("%w: client=%s onchain=%s", ErrResidualBalanceMismatch, clientExpected.String(), residual.String())
		}
	} else if clientExpected != nil {
		residual = clientExpected
	}

	// Pre-validate 0x8d wipe attestation & replay-bound wipeNonce fail-closed BEFORE any on-chain swap
	// or replay check so malformed, zero-nonce, tampered, or mismatched-nonce proofs always return 400.
	var parsedWipe *ParsedWipeAttestation
	var wipeNonceHex string
	var wipeProofDigest string
	if strings.TrimSpace(req.WipeAttestationHex) != "" {
		if o.DeviceKeys == nil {
			return RentalRedeemRecord{}, fmt.Errorf("%w: device key lookup not configured", ErrInvalidWipeAttestation)
		}
		wipeNonce, err := parseWipeNonce(req.WipeNonce)
		if err != nil {
			return RentalRedeemRecord{}, err
		}
		pubKey := o.DeviceKeys(branch, device)
		parsed, err := VerifyWipeAttestationWithNonce(req.WipeAttestationHex, wipeNonce, uint64(req.Generation), pubKey)
		if err != nil {
			return RentalRedeemRecord{}, err
		}
		parsedWipe = parsed
		wipeNonceHex = "0x" + hex.EncodeToString(wipeNonce)
		wipeProofDigest = "0x" + hex.EncodeToString(parsed.Digest[:])
	} else if strings.TrimSpace(req.WipeNonce) != "" {
		wipeNonce, err := parseWipeNonce(req.WipeNonce)
		if err != nil {
			return RentalRedeemRecord{}, err
		}
		wipeNonceHex = "0x" + hex.EncodeToString(wipeNonce)
	}
	if err := o.validatePendingWipeAuth(branch, device, req.Generation, wipeNonceHex, parsedWipe); err != nil {
		return RentalRedeemRecord{}, err
	}

	// Enforce strict anti-replay & concurrency serialization BEFORE mutating state or invoking Swapper.
	targetKey := fmt.Sprintf("%s:%s:%d", strings.ToLower(branch), strings.ToLower(strings.TrimSpace(device)), req.Generation)
	if err := o.acquireExecution(targetKey, wipeNonceHex, wipeProofDigest); err != nil {
		if existing, gErr := o.Store.Get(ctx, branch, device, req.Generation); gErr == nil {
			return existing, err
		}
		return RentalRedeemRecord{}, err
	}
	committedWipe := false
	defer func() {
		o.releaseExecution(targetKey, wipeNonceHex, wipeProofDigest, committedWipe)
	}()

	// Load existing progress for (branch, device, generation) even if a retry sends a fresh assignmentId.
	prev, err := o.Store.Get(ctx, branch, device, req.Generation)
	hasPrev := false
	if err == nil {
		hasPrev = true
		if prev.BoardAddr != "" && !strings.EqualFold(prev.BoardAddr, board.Hex()) {
			return RentalRedeemRecord{}, fmt.Errorf("%w: boardAddr mismatch for existing settlement", ErrInvalidRedeemWipeInput)
		}
		if isSettlementWipeFinalized(prev) {
			return prev, fmt.Errorf("%w: settlement already finalized (state=%s, wipeVerified=%t)",
				ErrWipeAttestationReplay, prev.State, prev.WipeVerified)
		}
	} else if !errors.Is(err, ErrRedeemRecordNotFound) {
		return RentalRedeemRecord{}, err
	}

	// Reject any wipeNonce, wipe attestation digest, or assignmentId already consumed in the backing store
	// (same or different assignmentId, generation, device, or after orchestrator restart).
	if rs, ok := o.Store.(WipeReplayStore); ok {
		if conflict, aErr := rs.HasAssignmentConflict(ctx, req.AssignmentID, branch, device, req.Generation); aErr != nil {
			if hasPrev {
				return prev, aErr
			}
			return RentalRedeemRecord{}, aErr
		} else if conflict {
			if hasPrev {
				return prev, fmt.Errorf("%w: assignmentId %s is already bound to another or finalized settlement", ErrWipeAttestationReplay, req.AssignmentID)
			}
			return RentalRedeemRecord{}, fmt.Errorf("%w: assignmentId %s is already bound to another or finalized settlement", ErrWipeAttestationReplay, req.AssignmentID)
		}
		if wipeNonceHex != "" || wipeProofDigest != "" {
			consumed, cErr := rs.HasConsumedWipe(ctx, wipeNonceHex, wipeProofDigest)
			if cErr != nil {
				if hasPrev {
					return prev, cErr
				}
				return RentalRedeemRecord{}, cErr
			}
			if consumed {
				if hasPrev {
					return prev, fmt.Errorf("%w: wipeNonce or wipe attestation already consumed", ErrWipeAttestationReplay)
				}
				return RentalRedeemRecord{}, fmt.Errorf("%w: wipeNonce or wipe attestation already consumed", ErrWipeAttestationReplay)
			}
		}
	}

	rec := RentalRedeemRecord{
		AssignmentID:  req.AssignmentID,
		BranchID:      branch,
		DeviceID:      device,
		Generation:    req.Generation,
		BoardAddr:     strings.ToLower(board.Hex()),
		ReturnEvmAddr: strings.ToLower(req.ReturnEvmAddr),
		RemainingKRWC: residual.String(),
		USDCRedeemed:  "0",
		OpenOrders:    0,
		State:         "pending_sweep",
	}
	if hasPrev {
		rec = prev
		rec.BoardAddr = strings.ToLower(board.Hex())
		rec.OpenOrders = 0
		if req.ReturnEvmAddr != "" {
			rec.ReturnEvmAddr = strings.ToLower(req.ReturnEvmAddr)
		}
		if (rec.RemainingKRWC == "" || rec.RemainingKRWC == "0") && residual.Sign() > 0 {
			rec.RemainingKRWC = residual.String()
		}
	}

	// Step 3: Reverse-swap residual KRWC to original Sepolia address if > 0 and not yet redeemed.
	if residual.Sign() > 0 && rec.State != "redeemed_11155111" && rec.State != "wiped_factory" && rec.State != "closed" {
		if o.Swapper == nil || rec.ReturnEvmAddr == "" || req.EIP3009AuthSig == "" || req.AuthNonce == "" {
			return RentalRedeemRecord{}, fmt.Errorf("%w: residual KRWC requires returnEvmAddr and 0x87 EIP-3009 authorization", ErrInvalidRedeemWipeInput)
		}
		swapOrder, err := o.Swapper.QuoteAndSubmitReverse(ctx, exchange.ReverseQuoteRequest{
			OriginDepositID: req.OriginDepositID,
			Board:           rec.BoardAddr,
			Beneficiary:     rec.ReturnEvmAddr,
			WonAmount:       residual.String(),
		}, req.ValidAfter, req.ValidBefore, req.AuthNonce, req.EIP3009AuthSig)
		if err != nil {
			return rec, err
		}
		if swapOrder.RedeemID != "" {
			rec.RedeemID = swapOrder.RedeemID
		}
		if swapOrder.USDCAmount != "" {
			rec.USDCRedeemed = swapOrder.USDCAmount
		}
		if swapOrder.TxHash8283 != "" {
			rec.TxHash8283 = swapOrder.TxHash8283
		}
		if swapOrder.TxHash11155111 != "" {
			rec.TxHash11155111 = swapOrder.TxHash11155111
		}
		switch swapOrder.State {
		case "usdc_redeemed_11155111", "completed", "completed_8283":
			rec.State = "redeemed_11155111"
		case "won_locked_8283", "witnessed":
			rec.State = "swept_8283"
		default:
			rec.State = "pending_sweep"
		}
	}

	// Step 4: Record verified 0x8d wipe attestation proof if provided.
	if parsedWipe != nil {
		rec.WipeNonce = wipeNonceHex
		rec.WipeAttestationHex = "0x" + strings.TrimPrefix(strings.ToLower(strings.TrimSpace(req.WipeAttestationHex)), "0x")
		rec.WipeProofDigest = wipeProofDigest
		rec.WipeVerified = true
		if residual.Sign() == 0 || rec.State == "redeemed_11155111" || rec.State == "closed" {
			rec.State = "closed"
		} else {
			rec.State = "wiped_factory"
		}
	}

	saved, err := o.Store.Upsert(ctx, rec)
	if err != nil {
		return RentalRedeemRecord{}, err
	}
	if parsedWipe != nil {
		if rs, ok := o.Store.(WipeReplayStore); ok {
			rs.RecordConsumedWipe(wipeNonceHex, wipeProofDigest, saved.AssignmentID)
		}
		committedWipe = true
	}
	return saved, nil
}

// Register wires POST/GET /v2/operations/rental/{branch}/{device}/redeem-wipe,
// POST /v2/operations/rental/{branch}/{device}/wipe-authorization, and
// GET /v2/operations/rental/redeem-wipes onto an operator mux with branch-scoped RBAC (P05-03).
func (o *RentalRedeemOrchestrator) Register(mux *http.ServeMux, auth func(*http.Request) (service.Principal, bool), origin string) {
	mux.HandleFunc("POST /v2/operations/rental/{branch}/{device}/redeem-wipe", func(w http.ResponseWriter, r *http.Request) {
		if !o.DevMode {
			if auth == nil {
				http.NotFound(w, r)
				return
			}
			principal, ok := auth(r)
			if !ok || !o.authorizeBranch(r.Context(), principal, r.PathValue("branch")) ||
				origin == "" || r.Header.Get("Origin") != origin ||
				!strings.HasPrefix(strings.TrimSpace(r.Header.Get("Content-Type")), "application/json") {
				http.NotFound(w, r)
				return
			}
		}
		o.HandleRedeemWipe(w, r)
	})
	mux.HandleFunc("POST /v2/operations/rental/{branch}/{device}/wipe-authorization", func(w http.ResponseWriter, r *http.Request) {
		if !o.DevMode {
			if auth == nil {
				http.NotFound(w, r)
				return
			}
			principal, ok := auth(r)
			if !ok || !o.authorizeBranch(r.Context(), principal, r.PathValue("branch")) ||
				origin == "" || r.Header.Get("Origin") != origin ||
				!strings.HasPrefix(strings.TrimSpace(r.Header.Get("Content-Type")), "application/json") {
				http.NotFound(w, r)
				return
			}
		}
		o.HandleWipeAuthorization(w, r)
	})
	mux.HandleFunc("GET /v2/operations/rental/{branch}/{device}/redeem-wipe", func(w http.ResponseWriter, r *http.Request) {
		if !o.DevMode {
			if auth == nil {
				http.NotFound(w, r)
				return
			}
			principal, ok := auth(r)
			if !ok || !o.authorizeBranch(r.Context(), principal, r.PathValue("branch")) {
				http.NotFound(w, r)
				return
			}
		}
		o.HandleGetRedeemWipe(w, r)
	})
	mux.HandleFunc("GET /v2/operations/rental/redeem-wipes", func(w http.ResponseWriter, r *http.Request) {
		var principal *service.Principal
		if !o.DevMode {
			if auth == nil {
				http.NotFound(w, r)
				return
			}
			p, ok := auth(r)
			if !ok || (len(p.Grants) == 0 && o.BranchAuthorizer == nil) {
				http.NotFound(w, r)
				return
			}
			branch := strings.TrimSpace(r.URL.Query().Get("branchId"))
			if branch != "" && !o.authorizeBranch(r.Context(), p, branch) {
				http.NotFound(w, r)
				return
			}
			principal = &p
		}
		o.handleListRedeemWipesScoped(w, r, principal)
	})
}

// HandleWipeAuthorization serves POST /v2/operations/rental/{branch}/{device}/wipe-authorization (Contract C).
func (o *RentalRedeemOrchestrator) HandleWipeAuthorization(w http.ResponseWriter, r *http.Request) {
	branch, device := r.PathValue("branch"), r.PathValue("device")
	var req RentalWipeAuthRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeSettlementJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	resp, err := o.IssueWipeAuthorization(r.Context(), branch, device, req)
	if err != nil {
		status := http.StatusInternalServerError
		code := string(service.Unknown)
		detail := "wipe authorization failed"
		switch {
		case errors.Is(err, ErrInvalidRedeemWipeInput):
			status = http.StatusBadRequest
			code = string(service.BadRequest)
			detail = err.Error()
		case errors.Is(err, ErrOpenOrdersRemaining):
			status = http.StatusConflict
			code = "OPEN_ORDERS_REMAINING"
			detail = err.Error()
		case errors.Is(err, ErrResidualBalanceRemaining):
			status = http.StatusConflict
			code = "RESIDUAL_BALANCE_REMAINING"
			detail = err.Error()
		case errors.Is(err, ErrWipeAttestationReplay):
			status = http.StatusConflict
			code = "WIPE_ATTESTATION_REPLAY"
			detail = err.Error()
		case errors.Is(err, ErrWipeAuthNotConfigured):
			status = http.StatusServiceUnavailable
			code = "WIPE_AUTH_UNAVAILABLE"
			detail = err.Error()
		}
		writeSettlementJSON(w, status, map[string]any{"status": "error", "error": code, "detail": detail})
		return
	}
	writeSettlementJSON(w, http.StatusOK, resp)
}

func writeSettlementJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// HandleRedeemWipe serves POST /v2/operations/rental/{branch}/{device}/redeem-wipe.
func (o *RentalRedeemOrchestrator) HandleRedeemWipe(w http.ResponseWriter, r *http.Request) {
	branch, device := r.PathValue("branch"), r.PathValue("device")
	var req RentalRedeemWipeRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeSettlementJSON(w, http.StatusBadRequest, map[string]string{"status": "error", "error": string(service.BadRequest)})
		return
	}
	rec, err := o.Execute(r.Context(), branch, device, req)
	if err != nil {
		status := http.StatusBadRequest
		code := string(service.BadRequest)
		switch {
		case errors.Is(err, ErrOpenOrdersRemaining):
			status = http.StatusConflict
			code = "OPEN_ORDERS_REMAINING"
		case errors.Is(err, ErrResidualBalanceMismatch):
			status = http.StatusConflict
			code = "RESIDUAL_BALANCE_MISMATCH"
		case errors.Is(err, ErrWipeAttestationReplay):
			status = http.StatusConflict
			code = "WIPE_ATTESTATION_REPLAY"
		case errors.Is(err, ErrInvalidWipeAttestation):
			status = http.StatusBadRequest
			code = "INVALID_WIPE_ATTESTATION"
		case errors.Is(err, exchange.ErrCircuitBreakerTripped):
			status = http.StatusServiceUnavailable
			code = "CIRCUIT_BREAKER_TRIPPED"
		case errors.Is(err, exchange.ErrInsufficientLiquidity):
			status = http.StatusConflict
			code = "INSUFFICIENT_LIQUIDITY"
		case errors.Is(err, exchange.ErrReceiptNotFinal):
			status = http.StatusAccepted
			code = "AWAITING_FINALITY"
		}
		writeSettlementJSON(w, status, map[string]any{"status": "error", "error": code, "detail": err.Error(), "settlement": rec})
		return
	}
	writeSettlementJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"settlement": rec,
	})
}

// HandleGetRedeemWipe serves GET /v2/operations/rental/{branch}/{device}/redeem-wipe.
func (o *RentalRedeemOrchestrator) HandleGetRedeemWipe(w http.ResponseWriter, r *http.Request) {
	branch, device := r.PathValue("branch"), r.PathValue("device")
	rec, err := o.Store.Get(r.Context(), branch, device, 0)
	if errors.Is(err, ErrRedeemRecordNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeSettlementJSON(w, http.StatusInternalServerError, map[string]string{"status": "error", "error": string(service.Unknown)})
		return
	}
	writeSettlementJSON(w, http.StatusOK, map[string]any{"status": "ok", "settlement": rec})
}

// HandleListRedeemWipes serves GET /v2/operations/rental/redeem-wipes.
func (o *RentalRedeemOrchestrator) HandleListRedeemWipes(w http.ResponseWriter, r *http.Request) {
	o.handleListRedeemWipesScoped(w, r, nil)
}

func (o *RentalRedeemOrchestrator) handleListRedeemWipesScoped(w http.ResponseWriter, r *http.Request, principal *service.Principal) {
	branch := strings.TrimSpace(r.URL.Query().Get("branchId"))
	items, err := o.Store.List(r.Context(), branch, 100)
	if err != nil {
		writeSettlementJSON(w, http.StatusInternalServerError, map[string]string{"status": "error", "error": string(service.Unknown)})
		return
	}
	if principal != nil {
		filtered := make([]RentalRedeemRecord, 0, len(items))
		for _, rec := range items {
			if o.authorizeBranch(r.Context(), *principal, rec.BranchID) {
				filtered = append(filtered, rec)
			}
		}
		items = filtered
	}
	if items == nil {
		items = []RentalRedeemRecord{}
	}
	writeSettlementJSON(w, http.StatusOK, map[string]any{"status": "ok", "settlements": items})
}
