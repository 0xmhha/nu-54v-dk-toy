package main

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/contracts-abi/go/chargedeposit"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/service"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/chainview"
	"github.com/0xmhha/nu-54v-dk-toy/products/p07-indexer/internal/ingest"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/trie"
)

type fakeExchangeStore struct {
	mu        sync.Mutex
	watermark *chainview.ChainWatermark
	ingested  [][]ingest.ChargeExchangeEvent
	upserts   []chainview.ChainWatermark
}

func (s *fakeExchangeStore) GetChainWatermark(_ context.Context, chainID uint64) (*chainview.ChainWatermark, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.watermark == nil || s.watermark.ChainID != chainID {
		return nil, false, nil
	}
	cp := *s.watermark
	return &cp, true, nil
}

func (s *fakeExchangeStore) UpsertChainWatermark(_ context.Context, chainID uint64, rpcTag string, finalizedHeight int64, finalizedHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := chainview.ValidateWatermarkTransition(s.watermark, finalizedHeight, finalizedHash); err != nil {
		return err
	}
	wm := chainview.ChainWatermark{
		ChainID:         chainID,
		RPCTag:          rpcTag,
		FinalizedHeight: finalizedHeight,
		FinalizedHash:   strings.ToLower(finalizedHash),
	}
	s.watermark = &wm
	s.upserts = append(s.upserts, wm)
	return nil
}

func (s *fakeExchangeStore) IngestExchangeEvents(_ context.Context, _ string, _ *big.Int, events []ingest.ChargeExchangeEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(events) > 0 {
		cp := append([]ingest.ChargeExchangeEvent(nil), events...)
		s.ingested = append(s.ingested, cp)
	}
	return nil
}

type mockBlockEntry struct {
	header      *types.Header
	txs         []*types.Transaction
	receipts    []*types.Receipt
	receiptJSON []map[string]any
	blockJSON   map[string]any
	logs        []types.Log
}

type mockExchangeRPC struct {
	mu                     sync.Mutex
	chainID                uint64
	signerKey              *ecdsa.PrivateKey
	finalizedHeight        uint64
	latestHeight           uint64
	unsupportedFinalized   bool
	transientFinalizedErr  bool
	blocks                 map[uint64]*mockBlockEntry
	filterCalls            []filterCall
	overrideLogs           []types.Log
	useOverrideLogs        bool
	corruptBlockReceiptHdr bool
}

type filterCall struct {
	From uint64
	To   uint64
}

func newMockExchangeRPC(t *testing.T, chainID uint64) *mockExchangeRPC {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return &mockExchangeRPC{
		chainID:   chainID,
		signerKey: key,
		blocks:    make(map[uint64]*mockBlockEntry),
	}
}

func (m *mockExchangeRPC) addBlock(t *testing.T, height uint64, parentHash common.Hash, withDeposit bool, contract common.Address) *mockBlockEntry {
	t.Helper()
	var txs []*types.Transaction
	var receipts []*types.Receipt
	var logs []types.Log

	if withDeposit {
		tx := types.MustSignNewTx(m.signerKey, types.NewLondonSigner(new(big.Int).SetUint64(m.chainID)), &types.DynamicFeeTx{
			ChainID:   new(big.Int).SetUint64(m.chainID),
			Nonce:     height,
			GasTipCap: big.NewInt(1),
			GasFeeCap: big.NewInt(10),
			Gas:       50000,
			To:        &contract,
		})
		txs = append(txs, tx)

		cdABI, err := chargedeposit.ChargedepositMetaData.GetAbi()
		if err != nil {
			t.Fatal(err)
		}
		data, err := cdABI.Events["Deposited"].Inputs.NonIndexed().Pack(
			big.NewInt(100_000_000),
			big.NewInt(14_000_000),
			big.NewInt(140_000),
			uint8(1),
			uint64(1800001000),
			uint64(1800000500),
			common.HexToHash("0x1111111111111111111111111111111111111111111111111111111111111111"),
		)
		if err != nil {
			t.Fatal(err)
		}
		depID := common.HexToHash("0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
		payer := common.HexToAddress("0x1000000000000000000000000000000000000001")
		board := common.HexToAddress("0x2000000000000000000000000000000000000002")
		l := types.Log{
			Address: contract,
			Topics: []common.Hash{
				ingest.TopicChargeDeposited,
				depID,
				common.BytesToHash(payer.Bytes()),
				common.BytesToHash(board.Bytes()),
			},
			Data:        data,
			BlockNumber: height,
			TxHash:      tx.Hash(),
			TxIndex:     0,
			Index:       0,
		}
		logs = append(logs, l)
		receipts = append(receipts, &types.Receipt{
			Type:              tx.Type(),
			Status:            types.ReceiptStatusSuccessful,
			CumulativeGasUsed: 21000,
			GasUsed:           21000,
			TxHash:            tx.Hash(),
			TransactionIndex:  0,
			BlockNumber:       new(big.Int).SetUint64(height),
			Logs:              []*types.Log{&l},
		})
	}

	var gasUsed uint64
	if len(receipts) > 0 {
		gasUsed = receipts[len(receipts)-1].CumulativeGasUsed
	}
	txRoot := types.DeriveSha(types.Transactions(txs), trie.NewStackTrie(nil))
	rcptRoot := types.DeriveSha(types.Receipts(receipts), trie.NewStackTrie(nil))
	if m.corruptBlockReceiptHdr && withDeposit {
		rcptRoot = common.HexToHash("0xdeadbeef")
	}

	hdr := &types.Header{
		ParentHash:  parentHash,
		UncleHash:   types.EmptyUncleHash,
		Root:        common.HexToHash("0x01"),
		TxHash:      txRoot,
		ReceiptHash: rcptRoot,
		Number:      new(big.Int).SetUint64(height),
		Difficulty:  big.NewInt(0),
		GasLimit:    30_000_000,
		GasUsed:     gasUsed,
		Time:        1700000000 + height,
		Extra:       []byte("test"),
	}
	blkHash := headerhash.Hash(hdr)
	for i := range logs {
		logs[i].BlockHash = blkHash
	}
	for _, r := range receipts {
		r.BlockHash = blkHash
		for _, rl := range r.Logs {
			rl.BlockHash = blkHash
		}
	}

	// Build JSON-RPC block payload compatible with ethclient.BlockByNumber.
	rawHdrBytes, err := json.Marshal(hdr)
	if err != nil {
		t.Fatal(err)
	}
	var blkMap map[string]any
	if err := json.Unmarshal(rawHdrBytes, &blkMap); err != nil {
		t.Fatal(err)
	}
	blkMap["hash"] = blkHash.Hex()

	txObjs := make([]any, 0, len(txs))
	signer := types.NewLondonSigner(new(big.Int).SetUint64(m.chainID))
	for idx, tx := range txs {
		fromAddr, err := types.Sender(signer, tx)
		if err != nil {
			t.Fatal(err)
		}
		v, rVal, sVal := tx.RawSignatureValues()
		txMap := map[string]any{
			"type":                 hexutil.Uint64(tx.Type()),
			"chainId":              (*hexutil.Big)(tx.ChainId()),
			"nonce":                hexutil.Uint64(tx.Nonce()),
			"gas":                  hexutil.Uint64(tx.Gas()),
			"maxFeePerGas":         (*hexutil.Big)(tx.GasFeeCap()),
			"maxPriorityFeePerGas": (*hexutil.Big)(tx.GasTipCap()),
			"value":                (*hexutil.Big)(tx.Value()),
			"input":                hexutil.Bytes(tx.Data()),
			"from":                 fromAddr.Hex(),
			"to":                   tx.To().Hex(),
			"hash":                 tx.Hash().Hex(),
			"blockHash":            blkHash.Hex(),
			"blockNumber":          hexutil.Uint64(height),
			"transactionIndex":     hexutil.Uint64(idx),
			"v":                    (*hexutil.Big)(v),
			"r":                    (*hexutil.Big)(rVal),
			"s":                    (*hexutil.Big)(sVal),
		}
		txObjs = append(txObjs, txMap)
	}
	blkMap["transactions"] = txObjs
	blkMap["uncles"] = []string{}

	rcptObjs := make([]map[string]any, 0, len(receipts))
	for _, r := range receipts {
		rb, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var rm map[string]any
		if err := json.Unmarshal(rb, &rm); err != nil {
			t.Fatal(err)
		}
		rcptObjs = append(rcptObjs, rm)
	}

	entry := &mockBlockEntry{
		header:      hdr,
		txs:         txs,
		receipts:    receipts,
		receiptJSON: rcptObjs,
		blockJSON:   blkMap,
		logs:        logs,
	}
	m.mu.Lock()
	m.blocks[height] = entry
	if height > m.latestHeight {
		m.latestHeight = height
	}
	m.mu.Unlock()
	return entry
}

func (m *mockExchangeRPC) serve(t *testing.T) (*httptest.Server, *ethclient.Client) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			ID     json.RawMessage   `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		res, rpcErr := m.dispatch(req.Method, req.Params)
		reply := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		if rpcErr != nil {
			reply["error"] = rpcErr
		} else {
			reply["result"] = res
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reply)
	}))
	t.Cleanup(srv.Close)

	client, err := ethclient.Dial(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return srv, client
}

func (m *mockExchangeRPC) dispatch(method string, params []json.RawMessage) (any, map[string]any) {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch method {
	case "eth_chainId":
		return hexutil.Uint64(m.chainID), nil
	case "eth_getBlockByNumber":
		var tag string
		var fullTx bool
		_ = json.Unmarshal(params[0], &tag)
		if len(params) > 1 {
			_ = json.Unmarshal(params[1], &fullTx)
		}
		var h uint64
		switch tag {
		case "finalized":
			if m.transientFinalizedErr {
				return nil, map[string]any{"code": -32000, "message": "connection reset by upstream peer"}
			}
			if m.unsupportedFinalized {
				return nil, map[string]any{"code": -32602, "message": "block tag finalized not supported"}
			}
			h = m.finalizedHeight
		case "latest":
			h = m.latestHeight
		default:
			parsed, err := hexutil.DecodeUint64(tag)
			if err != nil {
				return nil, map[string]any{"code": -32602, "message": "invalid block number"}
			}
			h = parsed
		}
		blk := m.blocks[h]
		if blk == nil {
			return nil, nil
		}
		if fullTx {
			return blk.blockJSON, nil
		}
		return blk.header, nil

	case "eth_getLogs":
		var q struct {
			FromBlock string `json:"fromBlock"`
			ToBlock   string `json:"toBlock"`
		}
		_ = json.Unmarshal(params[0], &q)
		from, _ := hexutil.DecodeUint64(q.FromBlock)
		to, _ := hexutil.DecodeUint64(q.ToBlock)
		m.filterCalls = append(m.filterCalls, filterCall{From: from, To: to})
		if m.useOverrideLogs {
			return m.overrideLogs, nil
		}
		out := make([]types.Log, 0)
		for h := from; h <= to; h++ {
			if blk := m.blocks[h]; blk != nil {
				out = append(out, blk.logs...)
			}
		}
		return out, nil

	case "eth_getBlockReceipts":
		var blockRef string
		if err := json.Unmarshal(params[0], &blockRef); err != nil {
			var obj struct {
				BlockHash string `json:"blockHash"`
			}
			_ = json.Unmarshal(params[0], &obj)
			blockRef = obj.BlockHash
		}
		targetHash := common.HexToHash(blockRef)
		for _, blk := range m.blocks {
			if headerhash.Hash(blk.header) == targetHash {
				return blk.receiptJSON, nil
			}
		}
		return []any{}, nil

	default:
		return nil, map[string]any{"code": -32601, "message": "method not found"}
	}
}

func buildTestPoller(t *testing.T, rpcMock *mockExchangeRPC, store *fakeExchangeStore, startBlock, confirmations uint64) (*exchangeChainPoller, common.Address) {
	t.Helper()
	_, client := rpcMock.serve(t)
	cdAddr := common.HexToAddress("0x5987011531b99084b1ff099be55fc53833bf704b")
	contracts := ingest.ChargeContracts{ChargeDeposit: cdAddr}
	scoped, addrs, topics := contractsAndTopicsForChain(chainview.ChainIDSepolia, contracts)
	decoder, err := ingest.NewChargeEventDecoder(chainview.ChainIDSepolia, scoped)
	if err != nil {
		t.Fatal(err)
	}
	target := exchangeChainTarget{
		ChainID:       chainview.ChainIDSepolia,
		RPCTag:        "sepolia-11155111",
		StartBlock:    startBlock,
		Confirmations: confirmations,
		Contracts:     scoped,
		Addresses:     addrs,
		Topics:        topics,
	}
	poller := newExchangeChainPoller(store, client, decoder, target, defaultExchangeGenerationID, big.NewInt(1))
	return poller, cdAddr
}

func seedChain(t *testing.T, rpcMock *mockExchangeRPC, contract common.Address, count uint64, logBlock uint64) []common.Hash {
	t.Helper()
	hashes := make([]common.Hash, count+1)
	prev := common.Hash{}
	for h := uint64(0); h <= count; h++ {
		blk := rpcMock.addBlock(t, h, prev, h == logBlock && logBlock > 0, contract)
		hashes[h] = headerhash.Hash(blk.header)
		prev = hashes[h]
	}
	return hashes
}

func TestExchangePollerStartupWatermarkResumeAndReceiptVerification(t *testing.T) {
	rpcMock := newMockExchangeRPC(t, chainview.ChainIDSepolia)
	cdAddr := common.HexToAddress("0x5987011531b99084b1ff099be55fc53833bf704b")
	hashes := seedChain(t, rpcMock, cdAddr, 7, 6)
	rpcMock.finalizedHeight = 7

	store := &fakeExchangeStore{
		watermark: &chainview.ChainWatermark{
			ChainID:         chainview.ChainIDSepolia,
			RPCTag:          "sepolia-11155111",
			FinalizedHeight: 5,
			FinalizedHash:   strings.ToLower(hashes[5].Hex()),
		},
	}

	poller, _ := buildTestPoller(t, rpcMock, store, 1, 0)
	if err := poller.initFromWatermark(context.Background()); err != nil {
		t.Fatalf("initFromWatermark: %v", err)
	}
	if poller.cursor != 6 {
		t.Fatalf("expected resumed cursor=6, got %d", poller.cursor)
	}

	if err := poller.pollOnce(context.Background()); err != nil {
		t.Fatalf("pollOnce: %v", err)
	}

	if len(rpcMock.filterCalls) != 1 || rpcMock.filterCalls[0].From != 6 || rpcMock.filterCalls[0].To != 7 {
		t.Fatalf("expected FilterLogs strictly on [6, 7], got %+v", rpcMock.filterCalls)
	}
	if len(store.ingested) != 1 || len(store.ingested[0]) != 1 {
		t.Fatalf("expected 1 ingested deposit event, got %+v", store.ingested)
	}
	if store.watermark == nil || store.watermark.FinalizedHeight != 7 ||
		!strings.EqualFold(store.watermark.FinalizedHash, hashes[7].Hex()) {
		t.Fatalf("unexpected persisted watermark: %+v", store.watermark)
	}
}

func TestExchangePollerRejectsFinalityRegressionAndHaltsLoop(t *testing.T) {
	rpcMock := newMockExchangeRPC(t, chainview.ChainIDSepolia)
	cdAddr := common.HexToAddress("0x5987011531b99084b1ff099be55fc53833bf704b")
	hashes := seedChain(t, rpcMock, cdAddr, 6, 0)
	rpcMock.finalizedHeight = 5 // regressed below persisted watermark 6

	store := &fakeExchangeStore{
		watermark: &chainview.ChainWatermark{
			ChainID:         chainview.ChainIDSepolia,
			RPCTag:          "sepolia-11155111",
			FinalizedHeight: 6,
			FinalizedHash:   strings.ToLower(hashes[6].Hex()),
		},
	}

	poller, _ := buildTestPoller(t, rpcMock, store, 1, 0)
	if err := poller.initFromWatermark(context.Background()); err != nil {
		t.Fatal(err)
	}

	var gate *service.RecoveryGate
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := pollExchangeChainLoop(ctx, gate, poller, 20*time.Millisecond)
	if !errors.Is(err, chainview.ErrFinalityRegression) {
		t.Fatalf("expected ErrFinalityRegression halt, got %v", err)
	}
}

func TestExchangePollerRejectsFinalityHashEquivocation(t *testing.T) {
	rpcMock := newMockExchangeRPC(t, chainview.ChainIDSepolia)
	cdAddr := common.HexToAddress("0x5987011531b99084b1ff099be55fc53833bf704b")
	seedChain(t, rpcMock, cdAddr, 6, 0)
	rpcMock.finalizedHeight = 6

	store := &fakeExchangeStore{
		watermark: &chainview.ChainWatermark{
			ChainID:         chainview.ChainIDSepolia,
			RPCTag:          "sepolia-11155111",
			FinalizedHeight: 6,
			FinalizedHash:   "0xffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff",
		},
	}

	poller, _ := buildTestPoller(t, rpcMock, store, 1, 0)
	if err := poller.initFromWatermark(context.Background()); err != nil {
		t.Fatal(err)
	}

	err := poller.pollOnce(context.Background())
	if !errors.Is(err, chainview.ErrFinalityConflict) {
		t.Fatalf("expected ErrFinalityConflict on same-height hash mismatch, got %v", err)
	}
}

func TestExchangePollerRejectsParentHashDiscontinuity(t *testing.T) {
	rpcMock := newMockExchangeRPC(t, chainview.ChainIDSepolia)
	cdAddr := common.HexToAddress("0x5987011531b99084b1ff099be55fc53833bf704b")
	seedChain(t, rpcMock, cdAddr, 6, 0)
	// Add block 7 with a forged parentHash that does not match persisted block 6 hash.
	rpcMock.addBlock(t, 7, common.HexToHash("0x9999999999999999999999999999999999999999999999999999999999999999"), false, cdAddr)
	rpcMock.finalizedHeight = 7

	store := &fakeExchangeStore{
		watermark: &chainview.ChainWatermark{
			ChainID:         chainview.ChainIDSepolia,
			RPCTag:          "sepolia-11155111",
			FinalizedHeight: 6,
			FinalizedHash:   strings.ToLower(headerhash.Hash(rpcMock.blocks[6].header).Hex()),
		},
	}

	poller, _ := buildTestPoller(t, rpcMock, store, 1, 0)
	if err := poller.initFromWatermark(context.Background()); err != nil {
		t.Fatal(err)
	}

	err := poller.pollOnce(context.Background())
	if !errors.Is(err, chainview.ErrFinalityConflict) {
		t.Fatalf("expected ErrFinalityConflict on parentHash mismatch, got %v", err)
	}
}

func TestExchangePollerConfirmationDepthFallback(t *testing.T) {
	cdAddr := common.HexToAddress("0x5987011531b99084b1ff099be55fc53833bf704b")

	// 1. Unsupported "finalized" with Confirmations=0 MUST fail closed.
	rpcNoDepth := newMockExchangeRPC(t, chainview.ChainIDSepolia)
	seedChain(t, rpcNoDepth, cdAddr, 10, 0)
	rpcNoDepth.unsupportedFinalized = true
	pollerZero, _ := buildTestPoller(t, rpcNoDepth, &fakeExchangeStore{}, 1, 0)
	if err := pollerZero.pollOnce(context.Background()); err == nil {
		t.Fatal("expected fail-closed error when finalized tag unsupported and Confirmations=0")
	}

	// 2. Unsupported "finalized" with Confirmations=3 and latest=10 advances safely to height 7.
	rpcDepth := newMockExchangeRPC(t, chainview.ChainIDSepolia)
	hashes := seedChain(t, rpcDepth, cdAddr, 10, 7)
	rpcDepth.unsupportedFinalized = true
	store := &fakeExchangeStore{}
	pollerDepth, _ := buildTestPoller(t, rpcDepth, store, 1, 3)
	if err := pollerDepth.pollOnce(context.Background()); err != nil {
		t.Fatalf("safe-depth fallback pollOnce: %v", err)
	}
	if store.watermark == nil || store.watermark.FinalizedHeight != 7 ||
		!strings.EqualFold(store.watermark.FinalizedHash, hashes[7].Hex()) {
		t.Fatalf("expected watermark at height 7 (10-3), got %+v", store.watermark)
	}
	if len(store.ingested) != 1 || len(store.ingested[0]) != 1 {
		t.Fatalf("expected event in block 7 to be ingested, got %+v", store.ingested)
	}

	// 3. Transient network/RPC error MUST fail closed even when Confirmations > 0.
	rpcDepth.unsupportedFinalized = false
	rpcDepth.transientFinalizedErr = true
	if err := pollerDepth.pollOnce(context.Background()); err == nil {
		t.Fatal("expected transient RPC error to fail closed instead of falling back")
	}

	// 4. Chain shorter than confirmation depth waits cleanly without advancing watermark.
	rpcShort := newMockExchangeRPC(t, chainview.ChainIDSepolia)
	seedChain(t, rpcShort, cdAddr, 2, 0)
	rpcShort.unsupportedFinalized = true
	shortStore := &fakeExchangeStore{}
	pollerShort, _ := buildTestPoller(t, rpcShort, shortStore, 1, 5)
	if err := pollerShort.pollOnce(context.Background()); err != nil {
		t.Fatalf("short chain should wait without error, got %v", err)
	}
	if shortStore.watermark != nil {
		t.Fatalf("expected no watermark before confirmation depth reached, got %+v", shortStore.watermark)
	}
}

func TestExchangePollerRejectsMissingLogInReceiptAndTamperedReceiptRoot(t *testing.T) {
	cdAddr := common.HexToAddress("0x5987011531b99084b1ff099be55fc53833bf704b")

	// Case A: FilterLogs injects a forged log not present in block receipts.
	rpcForged := newMockExchangeRPC(t, chainview.ChainIDSepolia)
	hashes := seedChain(t, rpcForged, cdAddr, 3, 2)
	rpcForged.finalizedHeight = 3
	forgedLog := rpcForged.blocks[2].logs[0]
	forgedLog.Index = 99 // not present in receipts
	forgedLog.BlockHash = hashes[2]
	rpcForged.useOverrideLogs = true
	rpcForged.overrideLogs = []types.Log{forgedLog}

	storeA := &fakeExchangeStore{}
	pollerA, _ := buildTestPoller(t, rpcForged, storeA, 1, 0)
	err := pollerA.pollOnce(context.Background())
	if err == nil || !strings.Contains(err.Error(), "missing from verified block receipts") {
		t.Fatalf("expected missing-log-in-receipt error, got %v", err)
	}
	if len(storeA.ingested) != 0 {
		t.Fatal("forged log must not be ingested")
	}

	// Case B: Block header ReceiptHash does not match receipts trie root.
	rpcBadRoot := newMockExchangeRPC(t, chainview.ChainIDSepolia)
	rpcBadRoot.corruptBlockReceiptHdr = true
	seedChain(t, rpcBadRoot, cdAddr, 3, 2)
	rpcBadRoot.finalizedHeight = 3

	storeB := &fakeExchangeStore{}
	pollerB, _ := buildTestPoller(t, rpcBadRoot, storeB, 1, 0)
	err = pollerB.pollOnce(context.Background())
	if err == nil || !strings.Contains(err.Error(), "receipt root mismatch") {
		t.Fatalf("expected receipt root mismatch error, got %v", err)
	}
	if len(storeB.ingested) != 0 {
		t.Fatal("events from block with invalid receipt root must not be ingested")
	}
}

func TestLoadExchangeTargetsParsesConfirmations(t *testing.T) {
	t.Setenv("P07_CHARGE_DEPOSIT_ADDR", "0x5987011531b99084b1ff099be55fc53833bf704b")
	t.Setenv("P07_WON_POOL_ADDR", "0xfee0cc1e688f06707810915fc7f946375f5bb0f9")
	t.Setenv("P07_EXCHANGE_8283_RPC", "http://127.0.0.1:8545")
	t.Setenv("P07_EXCHANGE_11155111_RPC", "http://127.0.0.1:8546")
	t.Setenv("P07_EXCHANGE_8283_CONFIRMATIONS", "12")
	t.Setenv("P07_EXCHANGE_11155111_CONFIRMATIONS", "32")

	all, err := parseExchangeContractsFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	targets, err := loadExchangeTargets(all)
	if err != nil {
		t.Fatalf("loadExchangeTargets: %v", err)
	}
	if len(targets) != 2 || targets[0].Confirmations != 32 || targets[1].Confirmations != 12 {
		t.Fatalf("unexpected confirmations: %+v", targets)
	}

	t.Setenv("P07_EXCHANGE_8283_CONFIRMATIONS", "not-a-number")
	if _, err := loadExchangeTargets(all); err == nil {
		t.Fatal("expected error for invalid P07_EXCHANGE_8283_CONFIRMATIONS")
	}
}
