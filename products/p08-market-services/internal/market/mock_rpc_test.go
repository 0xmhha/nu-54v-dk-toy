package market

import (
	"bytes"
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/headerhash"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

type mockPositionState struct {
	Owner         common.Address
	Long          bool
	Closed        bool
	InitialMargin *big.Int
	Margin        *big.Int
	Size          *big.Int
	EntryPrice    *big.Int
	Revision      *big.Int
	NextPeriod    *big.Int
	Equity        *big.Int
	Maintenance   *big.Int
}

type mockRoundTripper struct {
	handler http.Handler
}

func (rt mockRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	rt.handler.ServeHTTP(rec, req)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

type mockMarketRPC struct {
	mu sync.Mutex

	chain *Chain

	venueAddr       common.Address
	baseAddr        common.Address
	quoteAddr       common.Address
	quoteSignerAddr common.Address
	keeperAddr      common.Address

	venueCode []byte
	baseCode  []byte
	quoteCode []byte

	headers        map[uint64]*types.Header
	headHeight     uint64
	finalizedDepth uint64
	finalizedAt    *uint64 // overrides finalized block height if non-nil
	nowTime        uint64

	paused       bool
	priceVersion *big.Int
	price        *big.Int
	gasPrice     *big.Int
	nextPosition uint64
	positions    map[uint64]mockPositionState
	sentTxs      []common.Hash
	receipts     map[common.Hash]*types.Receipt
}

func newMockMarketRPC(t *testing.T, quoteSignerAddr, keeperAddr common.Address) *mockMarketRPC {
	t.Helper()
	now := uint64(1_750_000_000)
	m := &mockMarketRPC{
		venueAddr:       common.HexToAddress("0x1111111111111111111111111111111111111111"),
		baseAddr:        common.HexToAddress("0x2222222222222222222222222222222222222222"),
		quoteAddr:       common.HexToAddress("0x3333333333333333333333333333333333333333"),
		quoteSignerAddr: quoteSignerAddr,
		keeperAddr:      keeperAddr,
		venueCode:       []byte{0x60, 0x80, 0x60, 0x40, 0x52, 0x01},
		baseCode:        []byte{0x60, 0x80, 0x60, 0x40, 0x52, 0x02},
		quoteCode:       []byte{0x60, 0x80, 0x60, 0x40, 0x52, 0x03},
		headers:         make(map[uint64]*types.Header),
		headHeight:      10,
		nowTime:         now,
		priceVersion:    big.NewInt(1),
		price:           big.NewInt(1_200_000),
		gasPrice:        big.NewInt(1_000_000_000), // 1 gwei
		nextPosition:    1,
		positions:       make(map[uint64]mockPositionState),
		receipts:        make(map[common.Hash]*types.Receipt),
	}

	m.headers[0] = m.makeHeader(0, common.Hash{}, now-600)
	for h := uint64(1); h <= m.headHeight; h++ {
		parent := headerhash.Hash(m.headers[h-1])
		m.headers[h] = m.makeHeader(h, parent, now-uint64(m.headHeight-h)*2)
	}

	profile := Profile{
		Environment: "p08-isolated-8283-v1",
		Chain:       ChainID,
		Genesis:     headerhash.Hash(m.headers[0]),
		Height:      1,
		BlockHash:   headerhash.Hash(m.headers[1]),
		QuoteSigner: quoteSignerAddr,
		Venue:       Contract{Address: m.venueAddr, CodeHash: crypto.Keccak256Hash(m.venueCode)},
		Base:        Contract{Address: m.baseAddr, CodeHash: crypto.Keccak256Hash(m.baseCode)},
		Quote:       Contract{Address: m.quoteAddr, CodeHash: crypto.Keccak256Hash(m.quoteCode)},
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	httpClient := &http.Client{Transport: mockRoundTripper{handler: http.HandlerFunc(m.handleHTTP)}}
	wire, err := rpc.DialOptions(ctx, "http://127.0.0.1:8545", rpc.WithHTTPClient(httpClient))
	if err != nil {
		t.Fatalf("dial mock rpc: %v", err)
	}
	chain := &Chain{Profile: profile, RPC: ethclient.NewClient(wire)}
	if err := chain.checkDeployment(ctx); err != nil {
		chain.RPC.Close()
		t.Fatalf("checkDeployment mock market rpc: %v", err)
	}
	t.Cleanup(chain.RPC.Close)
	chain.clock = func() time.Time {
		m.mu.Lock()
		defer m.mu.Unlock()
		return time.Unix(int64(m.nowTime), 0)
	}
	m.chain = chain
	return m
}

func (m *mockMarketRPC) makeHeader(height uint64, parent common.Hash, ts uint64) *types.Header {
	return &types.Header{
		ParentHash:  parent,
		UncleHash:   types.EmptyUncleHash,
		Root:        common.HexToHash("0x56e81f171bcc55a6ff8345e692c0f86e5b48e01b996cadc001622fb5e363b421"),
		TxHash:      types.EmptyTxsHash,
		ReceiptHash: types.EmptyReceiptsHash,
		Difficulty:  big.NewInt(0),
		Number:      new(big.Int).SetUint64(height),
		GasLimit:    30_000_000,
		Time:        ts,
		Extra:       []byte{},
	}
}

func (m *mockMarketRPC) setHead(height uint64, finalized uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for h := m.headHeight + 1; h <= height; h++ {
		parent := headerhash.Hash(m.headers[h-1])
		m.headers[h] = m.makeHeader(h, parent, m.nowTime)
	}
	m.headHeight = height
	f := finalized
	m.finalizedAt = &f
}

func (m *mockMarketRPC) reorgHeader(height uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	h := m.headers[height]
	if h == nil {
		return
	}
	copyH := types.CopyHeader(h)
	copyH.Extra = []byte("reorged-branch")
	m.headers[height] = copyH
}

func (m *mockMarketRPC) handleHTTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		JSONRPC string            `json:"jsonrpc"`
		ID      json.RawMessage   `json:"id"`
		Method  string            `json:"method"`
		Params  []json.RawMessage `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	result, rpcErr := m.dispatch(req.Method, req.Params)
	resp := map[string]any{
		"jsonrpc": "2.0",
		"id":      req.ID,
	}
	if rpcErr != nil {
		resp["error"] = rpcErr
	} else {
		resp["result"] = result
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func (m *mockMarketRPC) dispatch(method string, params []json.RawMessage) (any, map[string]any) {
	m.mu.Lock()
	defer m.mu.Unlock()

	switch method {
	case "eth_chainId":
		return hexutil.EncodeUint64(ChainID), nil
	case "eth_getBlockByNumber":
		var tag string
		if len(params) > 0 {
			_ = json.Unmarshal(params[0], &tag)
		}
		var header *types.Header
		switch tag {
		case "latest", "pending":
			header = m.headers[m.headHeight]
		case "finalized":
			if m.finalizedAt != nil {
				header = m.headers[*m.finalizedAt]
			} else if m.headHeight > m.finalizedDepth {
				header = m.headers[m.headHeight-m.finalizedDepth]
			} else {
				header = m.headers[0]
			}
		default:
			num, err := hexutil.DecodeUint64(tag)
			if err == nil {
				header = m.headers[num]
			}
		}
		if header == nil {
			return nil, nil
		}
		return header, nil
	case "eth_getCode":
		var addr common.Address
		_ = json.Unmarshal(params[0], &addr)
		switch addr {
		case m.venueAddr:
			return hexutil.Encode(m.venueCode), nil
		case m.baseAddr:
			return hexutil.Encode(m.baseCode), nil
		case m.quoteAddr:
			return hexutil.Encode(m.quoteCode), nil
		default:
			return "0x", nil
		}
	case "eth_call":
		var callObj struct {
			To   common.Address `json:"to"`
			Data hexutil.Bytes  `json:"data"`
		}
		if len(params) == 0 || json.Unmarshal(params[0], &callObj) != nil || len(callObj.Data) < 4 {
			return nil, map[string]any{"code": -32000, "message": "invalid call"}
		}
		out, err := m.handleCall(callObj.To, callObj.Data)
		if err != nil {
			return nil, map[string]any{"code": -32000, "message": err.Error()}
		}
		return hexutil.Encode(out), nil
	case "eth_estimateGas":
		return hexutil.EncodeUint64(180_000), nil
	case "eth_gasPrice":
		return hexutil.EncodeBig(m.gasPrice), nil
	case "eth_getTransactionCount":
		return hexutil.EncodeUint64(uint64(len(m.sentTxs))), nil
	case "eth_sendRawTransaction":
		var raw hexutil.Bytes
		if len(params) == 0 || json.Unmarshal(params[0], &raw) != nil {
			return nil, map[string]any{"code": -32000, "message": "invalid raw tx"}
		}
		var tx types.Transaction
		if err := tx.UnmarshalBinary(raw); err != nil {
			return nil, map[string]any{"code": -32000, "message": err.Error()}
		}
		m.sentTxs = append(m.sentTxs, tx.Hash())
		return tx.Hash().Hex(), nil
	case "eth_getTransactionReceipt":
		var hash common.Hash
		_ = json.Unmarshal(params[0], &hash)
		if rec, ok := m.receipts[hash]; ok {
			return rec, nil
		}
		return nil, nil
	default:
		return nil, map[string]any{"code": -32601, "message": "method not found: " + method}
	}
}

func (m *mockMarketRPC) handleCall(to common.Address, data []byte) ([]byte, error) {
	if to == m.baseAddr || to == m.quoteAddr {
		method, err := tokenABI.MethodById(data[:4])
		if err != nil {
			return nil, err
		}
		if method.Name == "decimals" {
			dec := uint8(8)
			if to == m.quoteAddr {
				dec = 6
			}
			return method.Outputs.Pack(dec)
		}
		return nil, err
	}
	if to != m.venueAddr {
		return nil, context.DeadlineExceeded
	}
	method, err := venueABI.MethodById(data[:4])
	if err != nil {
		return nil, err
	}
	switch method.Name {
	case "quoteSigner":
		return method.Outputs.Pack(m.quoteSignerAddr)
	case "keeper":
		return method.Outputs.Pack(m.keeperAddr)
	case "base":
		return method.Outputs.Pack(m.baseAddr)
	case "quoteToken":
		return method.Outputs.Pack(m.quoteAddr)
	case "paused":
		return method.Outputs.Pack(m.paused)
	case "validPrice":
		return method.Outputs.Pack(m.priceVersion, m.price)
	case "observations":
		return method.Outputs.Pack(m.price, new(big.Int).SetUint64(m.nowTime))
	case "preview":
		return method.Outputs.Pack(big.NewInt(100), big.NewInt(200))
	case "nextPosition":
		return method.Outputs.Pack(new(big.Int).SetUint64(m.nextPosition))
	case "positions":
		args, err := method.Inputs.Unpack(data[4:])
		if err != nil {
			return nil, err
		}
		id := args[0].(*big.Int).Uint64()
		pos, ok := m.positions[id]
		if !ok {
			return method.Outputs.Pack(common.Address{}, false, false, big.NewInt(0), big.NewInt(0), big.NewInt(0), big.NewInt(0), big.NewInt(0), big.NewInt(0))
		}
		return method.Outputs.Pack(pos.Owner, pos.Long, pos.Closed, pos.InitialMargin, pos.Margin, pos.Size, pos.EntryPrice, pos.Revision, pos.NextPeriod)
	case "equity":
		args, err := method.Inputs.Unpack(data[4:])
		if err != nil {
			return nil, err
		}
		id := args[0].(*big.Int).Uint64()
		pos := m.positions[id]
		eq := pos.Equity
		maint := pos.Maintenance
		if eq == nil {
			eq = big.NewInt(1000)
		}
		if maint == nil {
			maint = big.NewInt(100)
		}
		return method.Outputs.Pack(eq, maint)
	default:
		return nil, context.Canceled
	}
}

func (m *mockMarketRPC) decodeSentPosition(t *testing.T, txHash common.Hash, raw []byte) string {
	t.Helper()
	var tx types.Transaction
	if err := tx.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	if tx.Hash() != txHash {
		t.Fatalf("hash mismatch: %s != %s", tx.Hash(), txHash)
	}
	method, err := venueABI.MethodById(tx.Data()[:4])
	if err != nil || !strings.Contains("liquidate,fund", method.Name) {
		t.Fatalf("unexpected method: %v %v", method, err)
	}
	vals, err := method.Inputs.Unpack(tx.Data()[4:])
	if err != nil {
		t.Fatal(err)
	}
	return vals[0].(*big.Int).String()
}

func (m *mockMarketRPC) addHealthyPositions(count uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	owner := common.HexToAddress("0x4444444444444444444444444444444444444444")
	futurePeriod := new(big.Int).SetUint64(m.nowTime/FundingInterval + 10)
	for i := uint64(1); i <= count; i++ {
		m.positions[i] = mockPositionState{
			Owner:         owner,
			Long:          true,
			Closed:        false,
			InitialMargin: big.NewInt(1000),
			Margin:        big.NewInt(1000),
			Size:          big.NewInt(100),
			EntryPrice:    big.NewInt(1_200_000),
			Revision:      big.NewInt(1),
			NextPeriod:    futurePeriod,
			Equity:        big.NewInt(1000),
			Maintenance:   big.NewInt(100),
		}
	}
	if m.nextPosition <= count {
		m.nextPosition = count + 1
	}
}

func (m *mockMarketRPC) sentCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sentTxs)
}

var _ = bytes.Equal
