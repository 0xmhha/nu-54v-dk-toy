package settlement

import (
	"bytes"
	"context"
	"crypto/ed25519"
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
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	opcodeModeLifecycle  byte = 0x8d
	subOpZeroizeReset    byte = 0x04
	deviceModeFactory    byte = 0x00
	wipeAttestationBytes      = 128
)

var (
	uuidV4Regexp = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	ErrOpenOrdersRemaining    = errors.New("rental redeem-wipe: device board still has open orders")
	ErrInvalidWipeAttestation = errors.New("rental redeem-wipe: invalid 0x8d wipe attestation")
	ErrInvalidRedeemWipeInput = errors.New("rental redeem-wipe: invalid request")
	ErrRedeemRecordNotFound   = errors.New("rental redeem-wipe: record not found")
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

// VerifyWipeAttestation validates a 128-byte 0x8d ZEROIZE_FACTORY_RESET proof and optional Ed25519 device key signature.
func VerifyWipeAttestation(hexProof string, expectedGen uint64, devicePubKey ed25519.PublicKey) (*ParsedWipeAttestation, error) {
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
	if bytes.Equal(parsed.PrevSeedDigest[:], make([]byte, 32)) {
		return nil, fmt.Errorf("%w: empty prevSeedDigest", ErrInvalidWipeAttestation)
	}
	if expectedGen > 0 && parsed.RentalGen != expectedGen {
		return nil, fmt.Errorf("%w: rental generation mismatch (got %d want %d)", ErrInvalidWipeAttestation, parsed.RentalGen, expectedGen)
	}
	if len(devicePubKey) == ed25519.PublicKeySize {
		if !ed25519.Verify(devicePubKey, raw[:64], parsed.Signature[:]) {
			return nil, fmt.Errorf("%w: Ed25519 device signature invalid", ErrInvalidWipeAttestation)
		}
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

// MemoryRentalRedeemStore implements RentalRedeemStore in memory for standalone dev mode and tests.
type MemoryRentalRedeemStore struct {
	mu      sync.RWMutex
	records map[string]RentalRedeemRecord // assignmentId -> record
	clock   func() time.Time
}

func NewMemoryRentalRedeemStore(clock func() time.Time) *MemoryRentalRedeemStore {
	if clock == nil {
		clock = time.Now
	}
	return &MemoryRentalRedeemStore{
		records: make(map[string]RentalRedeemRecord),
		clock:   clock,
	}
}

func (m *MemoryRentalRedeemStore) Upsert(_ context.Context, rec RentalRedeemRecord) (RentalRedeemRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec.UpdatedAt = m.clock().UTC()
	m.records[rec.AssignmentID] = rec
	return rec, nil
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

// PostgresRentalRedeemStore persists records via migration 131 SECURITY DEFINER functions.
type PostgresRentalRedeemStore struct {
	DB *pgxpool.Pool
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
	WipeAttestationHex string      `json:"wipe_attestation_hex"`
	WipeProofDigest    string      `json:"wipe_proof_digest"`
	State              string      `json:"state"`
	UpdatedAt          time.Time   `json:"updated_at"`
}

func (r pgRentalReturnRow) toRecord() RentalRedeemRecord {
	return RentalRedeemRecord{
		AssignmentID:       r.AssignmentID,
		BranchID:           r.BranchID,
		DeviceID:           r.DeviceID,
		Generation:         r.Generation,
		BoardAddr:          r.BoardAddr,
		ReturnEvmAddr:      r.ReturnEvmAddr,
		RemainingKRWC:      r.RemainingKRWC.String(),
		USDCRedeemed:       r.USDCRedeemed.String(),
		RedeemID:           r.RedeemID,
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

func (p *PostgresRentalRedeemStore) Upsert(ctx context.Context, rec RentalRedeemRecord) (RentalRedeemRecord, error) {
	var raw []byte
	err := p.DB.QueryRow(ctx,
		`SELECT ledger.upsert_rental_return_settlement($1,$2,$3,$4,$5,$6,$7::text::numeric,$8::text::numeric,$9,$10,$11,$12)`,
		rec.AssignmentID, rec.BranchID, rec.DeviceID, rec.Generation,
		nullableStr(rec.BoardAddr), nullableStr(rec.ReturnEvmAddr),
		rec.RemainingKRWC, rec.USDCRedeemed,
		nullableStr(rec.RedeemID), nullableStr(rec.WipeAttestationHex),
		nullableStr(rec.WipeProofDigest), rec.State,
	).Scan(&raw)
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
	out.TxHash8283 = rec.TxHash8283
	out.TxHash11155111 = rec.TxHash11155111
	out.OpenOrders = rec.OpenOrders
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
	return row.toRecord(), nil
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
	for _, r := range rows {
		out = append(out, r.toRecord())
	}
	return out, nil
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
	WipeAttestationHex string `json:"wipeAttestationHex,omitempty"`
}

// RentalRedeemOrchestrator coordinates zero-open-order verification, residual KRWC reverse-swap,
// and 0x8d wipe attestation recording for returned rental hardware wallets.
type RentalRedeemOrchestrator struct {
	OpenOrders OpenOrdersChecker
	Balances   BoardBalanceReader
	Swapper    ReverseSwapper
	DeviceKeys DeviceKeyLookup
	Store      RentalRedeemStore
	Now        func() time.Time
	// DevMode relaxes mTLS/Origin checks ONLY when explicitly enabled for local demo testing.
	DevMode bool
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

	// Step 2: Determine residual KRWC balance (in 0.01 won).
	residual := new(big.Int)
	if req.ResidualWonAmount != "" {
		parsed, ok := new(big.Int).SetString(req.ResidualWonAmount, 10)
		if !ok || parsed.Sign() < 0 {
			return RentalRedeemRecord{}, ErrInvalidRedeemWipeInput
		}
		residual = parsed
	} else if o.Balances != nil {
		bal, err := o.Balances.ResidualWon(ctx, board)
		if err != nil {
			return RentalRedeemRecord{}, err
		}
		if bal != nil && bal.Sign() > 0 {
			residual = bal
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

	// Load existing progress if this is step 2 (e.g. wipe attestation uploaded after reverse swap completed).
	if prev, err := o.Store.Get(ctx, branch, device, req.Generation); err == nil && prev.AssignmentID == req.AssignmentID {
		rec = prev
		if req.ReturnEvmAddr != "" {
			rec.ReturnEvmAddr = strings.ToLower(req.ReturnEvmAddr)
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
		rec.RedeemID = swapOrder.RedeemID
		rec.USDCRedeemed = swapOrder.USDCAmount
		rec.TxHash8283 = swapOrder.TxHash8283
		rec.TxHash11155111 = swapOrder.TxHash11155111
		switch swapOrder.State {
		case "usdc_redeemed_11155111":
			rec.State = "redeemed_11155111"
		case "won_locked_8283", "witnessed":
			rec.State = "swept_8283"
		default:
			rec.State = "pending_sweep"
		}
	}

	// Step 4: Verify 0x8d wipe attestation proof if provided.
	if strings.TrimSpace(req.WipeAttestationHex) != "" {
		var pubKey ed25519.PublicKey
		if o.DeviceKeys != nil {
			pubKey = o.DeviceKeys(branch, device)
		}
		parsed, err := VerifyWipeAttestation(req.WipeAttestationHex, uint64(req.Generation), pubKey)
		if err != nil {
			return rec, err
		}
		rec.WipeAttestationHex = "0x" + strings.TrimPrefix(strings.ToLower(strings.TrimSpace(req.WipeAttestationHex)), "0x")
		rec.WipeProofDigest = "0x" + hex.EncodeToString(parsed.Digest[:])
		rec.WipeVerified = true
		if residual.Sign() == 0 || rec.State == "redeemed_11155111" {
			rec.State = "closed"
		} else {
			rec.State = "wiped_factory"
		}
	}

	return o.Store.Upsert(ctx, rec)
}

// Register wires POST/GET /v2/operations/rental/{branch}/{device}/redeem-wipe onto an operator mux.
func (o *RentalRedeemOrchestrator) Register(mux *http.ServeMux, auth func(*http.Request) (service.Principal, bool), origin string) {
	mux.HandleFunc("POST /v2/operations/rental/{branch}/{device}/redeem-wipe", func(w http.ResponseWriter, r *http.Request) {
		if !o.DevMode {
			if auth == nil {
				http.NotFound(w, r)
				return
			}
			if _, ok := auth(r); !ok || origin == "" || r.Header.Get("Origin") != origin ||
				!strings.HasPrefix(strings.TrimSpace(r.Header.Get("Content-Type")), "application/json") {
				http.NotFound(w, r)
				return
			}
		}
		o.HandleRedeemWipe(w, r)
	})
	mux.HandleFunc("GET /v2/operations/rental/{branch}/{device}/redeem-wipe", func(w http.ResponseWriter, r *http.Request) {
		if !o.DevMode {
			if auth == nil {
				http.NotFound(w, r)
				return
			}
			if _, ok := auth(r); !ok {
				http.NotFound(w, r)
				return
			}
		}
		o.HandleGetRedeemWipe(w, r)
	})
	mux.HandleFunc("GET /v2/operations/rental/redeem-wipes", func(w http.ResponseWriter, r *http.Request) {
		if !o.DevMode {
			if auth == nil {
				http.NotFound(w, r)
				return
			}
			if _, ok := auth(r); !ok {
				http.NotFound(w, r)
				return
			}
		}
		o.HandleListRedeemWipes(w, r)
	})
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
		case errors.Is(err, ErrInvalidWipeAttestation):
			status = http.StatusBadRequest
			code = "INVALID_WIPE_ATTESTATION"
		case errors.Is(err, exchange.ErrCircuitBreakerTripped):
			status = http.StatusServiceUnavailable
			code = "CIRCUIT_BREAKER_TRIPPED"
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
	branch := strings.TrimSpace(r.URL.Query().Get("branchId"))
	items, err := o.Store.List(r.Context(), branch, 100)
	if err != nil {
		writeSettlementJSON(w, http.StatusInternalServerError, map[string]string{"status": "error", "error": string(service.Unknown)})
		return
	}
	if items == nil {
		items = []RentalRedeemRecord{}
	}
	writeSettlementJSON(w, http.StatusOK, map[string]any{"status": "ok", "settlements": items})
}
