package exchange

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/0xmhha/nu-54v-dk-toy/packages/protocol/go/charge"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	defaultUSDCTokenName    = "TestUSDC"
	defaultUSDCTokenVersion = "1"
	defaultUSDCDecimals     = uint8(6)
	defaultKRWCTokenName    = "TestKRW3009"
	defaultKRWCTokenVersion = "1"
	defaultKRWCDecimals     = uint8(2)
	tokenMetaCacheTTL       = 5 * time.Minute
)

var (
	erc20LiquidityABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[{"name":"account","type":"address"}],"name":"balanceOf","outputs":[{"name":"","type":"uint256"}],"stateMutability":"view","type":"function"},
		{"inputs":[],"name":"name","outputs":[{"name":"","type":"string"}],"stateMutability":"view","type":"function"},
		{"inputs":[],"name":"decimals","outputs":[{"name":"","type":"uint8"}],"stateMutability":"view","type":"function"},
		{"inputs":[],"name":"version","outputs":[{"name":"","type":"string"}],"stateMutability":"view","type":"function"}
	]`))
	wonPoolReadABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[],"name":"asset","outputs":[{"name":"","type":"address"}],"stateMutability":"view","type":"function"},
		{"inputs":[],"name":"unitScale","outputs":[{"name":"","type":"uint256"}],"stateMutability":"view","type":"function"}
	]`))
	chargeDepositReadABI, _ = abi.JSON(strings.NewReader(`[
		{"inputs":[],"name":"usdc","outputs":[{"name":"","type":"address"}],"stateMutability":"view","type":"function"},
		{"inputs":[],"name":"totalHeld","outputs":[{"name":"","type":"uint256"}],"stateMutability":"view","type":"function"}
	]`))
)

// TokenMetadata holds validated EIP-712 token domain and decimal scaling metadata (Contract B / H-06).
type TokenMetadata struct {
	USDCName      string
	USDCVersion   string
	USDCDecimals  uint8
	KRWCName      string
	KRWCVersion   string
	KRWCDecimals  uint8
	KRWCUnitScale *big.Int
}

// TokenMetadataReader is an optional LiquidityReader extension providing EIP-712 token metadata.
type TokenMetadataReader interface {
	ReadTokenMetadata(ctx context.Context) TokenMetadata
}

// RPCLiquidityReader queries live on-chain WonPool KRWC liquidity (chain 8283)
// and ChargeDeposit USDC liquidity (chain 11155111) via EVM JSON-RPC.
type RPCLiquidityReader struct {
	Sepolia    *ethclient.Client
	StableNet  *ethclient.Client
	Deployment DeploymentConfig

	metaMu     sync.RWMutex
	cachedMeta *TokenMetadata
	cachedAt   time.Time
}

// WonPoolAvailableWon returns the KRWC balance currently held by WonPool on StableNet (8283)
// scaled into canonical 0.01 won units (`balanceOf(wonPool) / unitScale`).
func (r *RPCLiquidityReader) WonPoolAvailableWon(ctx context.Context) (*big.Int, error) {
	if r == nil || r.StableNet == nil || r.Deployment.WonPoolAddr == (common.Address{}) {
		return nil, fmt.Errorf("%w: stablenet rpc or wonPool address not configured", ErrInsufficientLiquidity)
	}
	assetAddr := r.Deployment.WonAssetAddr
	if assetAddr == (common.Address{}) {
		var err error
		assetAddr, err = callAddress(ctx, r.StableNet, r.Deployment.WonPoolAddr, wonPoolReadABI, "asset")
		if err != nil || assetAddr == (common.Address{}) {
			return nil, fmt.Errorf("%w: failed to resolve wonPool asset: %v", ErrInsufficientLiquidity, err)
		}
	}

	rawBal, err := callBalanceOf(ctx, r.StableNet, assetAddr, r.Deployment.WonPoolAddr)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to read wonPool balance: %v", ErrInsufficientLiquidity, err)
	}

	scale, err := callUint256(ctx, r.StableNet, r.Deployment.WonPoolAddr, wonPoolReadABI, "unitScale")
	if err != nil || scale == nil || scale.Sign() <= 0 {
		scale = fallbackUnitScale(r.Deployment.WonAssetDecimals)
	}
	return new(big.Int).Quo(rawBal, scale), nil
}

// ChargeDepositAvailableUSDC returns spendable USDC liquidity held by ChargeDeposit on Sepolia (11155111)
// in 1e-6 USDC base units. It reads both ChargeDeposit.totalHeld() and USDC.balanceOf(ChargeDeposit)
// and returns the conservative minimum so quotes never exceed actual spendable reserves.
func (r *RPCLiquidityReader) ChargeDepositAvailableUSDC(ctx context.Context) (*big.Int, error) {
	if r == nil || r.Sepolia == nil || r.Deployment.ChargeDepositAddr == (common.Address{}) {
		return nil, fmt.Errorf("%w: sepolia rpc or chargeDeposit address not configured", ErrInsufficientLiquidity)
	}
	usdcAddr := r.Deployment.SepoliaUSDCAddr
	if usdcAddr == (common.Address{}) {
		if resolved, err := callAddress(ctx, r.Sepolia, r.Deployment.ChargeDepositAddr, chargeDepositReadABI, "usdc"); err == nil && resolved != (common.Address{}) {
			usdcAddr = resolved
		}
	}

	held, heldErr := callUint256(ctx, r.Sepolia, r.Deployment.ChargeDepositAddr, chargeDepositReadABI, "totalHeld")
	var bal *big.Int
	var balErr error
	if usdcAddr != (common.Address{}) {
		bal, balErr = callBalanceOf(ctx, r.Sepolia, usdcAddr, r.Deployment.ChargeDepositAddr)
	} else {
		balErr = fmt.Errorf("usdc address unresolved")
	}

	switch {
	case heldErr == nil && balErr == nil:
		if held.Cmp(bal) < 0 {
			return new(big.Int).Set(held), nil
		}
		return new(big.Int).Set(bal), nil
	case heldErr == nil:
		return new(big.Int).Set(held), nil
	case balErr == nil:
		return new(big.Int).Set(bal), nil
	default:
		return nil, fmt.Errorf("%w: failed to read chargeDeposit USDC liquidity (totalHeld=%v, balanceOf=%v)", ErrInsufficientLiquidity, heldErr, balErr)
	}
}

func isSafeDomainMetaString(v string) bool {
	if len(v) == 0 || len(v) > 64 || !utf8.ValidString(v) {
		return false
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

// ReadTokenName reads the ERC-20 EIP-712 `name()` string dynamically from chain,
// returning fallback if the RPC call fails or returns an invalid/control-char string.
func ReadTokenName(ctx context.Context, client *ethclient.Client, token common.Address, fallback string) string {
	if client == nil || token == (common.Address{}) {
		return fallback
	}
	data, err := erc20LiquidityABI.Pack("name")
	if err != nil {
		return fallback
	}
	raw, err := client.CallContract(ctx, ethereum.CallMsg{To: &token, Data: data}, nil)
	if err != nil || len(raw) == 0 {
		return fallback
	}
	vals, err := erc20LiquidityABI.Unpack("name", raw)
	if err != nil || len(vals) != 1 {
		return fallback
	}
	if name, ok := vals[0].(string); ok {
		trimmed := strings.TrimSpace(name)
		if isSafeDomainMetaString(trimmed) {
			return trimmed
		}
	}
	return fallback
}

// ReadTokenDecimals reads the ERC-20 `decimals()` uint8 dynamically from chain,
// returning fallback if the RPC call fails or exceeds 18.
func ReadTokenDecimals(ctx context.Context, client *ethclient.Client, token common.Address, fallback uint8) uint8 {
	if client == nil || token == (common.Address{}) {
		return fallback
	}
	data, err := erc20LiquidityABI.Pack("decimals")
	if err != nil {
		return fallback
	}
	raw, err := client.CallContract(ctx, ethereum.CallMsg{To: &token, Data: data}, nil)
	if err != nil || len(raw) == 0 {
		return fallback
	}
	vals, err := erc20LiquidityABI.Unpack("decimals", raw)
	if err != nil || len(vals) != 1 {
		return fallback
	}
	if dec, ok := vals[0].(uint8); ok && dec <= 18 {
		return dec
	}
	return fallback
}

// ReadTokenVersion reads the ERC-20 EIP-712 `version()` string dynamically from chain,
// returning fallback (defaulting to "1") if the contract does not expose `version()`.
func ReadTokenVersion(ctx context.Context, client *ethclient.Client, token common.Address, fallback string) string {
	if fallback == "" {
		fallback = "1"
	}
	if client == nil || token == (common.Address{}) {
		return fallback
	}
	data, err := erc20LiquidityABI.Pack("version")
	if err != nil {
		return fallback
	}
	raw, err := client.CallContract(ctx, ethereum.CallMsg{To: &token, Data: data}, nil)
	if err != nil || len(raw) == 0 {
		return fallback
	}
	vals, err := erc20LiquidityABI.Unpack("version", raw)
	if err != nil || len(vals) != 1 {
		return fallback
	}
	if ver, ok := vals[0].(string); ok {
		trimmed := strings.TrimSpace(ver)
		if isSafeDomainMetaString(trimmed) {
			return trimmed
		}
	}
	return fallback
}

func defaultTokenMetadata(cfg DeploymentConfig) TokenMetadata {
	usdcName := cfg.SepoliaUSDCTokenName
	if !isSafeDomainMetaString(usdcName) {
		usdcName = defaultUSDCTokenName
	}
	usdcVer := cfg.SepoliaUSDCTokenVersion
	if !isSafeDomainMetaString(usdcVer) {
		usdcVer = defaultUSDCTokenVersion
	}
	usdcDec := cfg.SepoliaUSDCDecimals
	if usdcDec == 0 || usdcDec > 18 {
		usdcDec = defaultUSDCDecimals
	}
	krwcName := cfg.WonAssetTokenName
	if !isSafeDomainMetaString(krwcName) {
		krwcName = defaultKRWCTokenName
	}
	krwcVer := cfg.WonAssetTokenVersion
	if !isSafeDomainMetaString(krwcVer) {
		krwcVer = defaultKRWCTokenVersion
	}
	krwcDec := cfg.WonAssetDecimals
	if krwcDec == 0 || krwcDec > 18 {
		krwcDec = defaultKRWCDecimals
	}
	return TokenMetadata{
		USDCName:      usdcName,
		USDCVersion:   usdcVer,
		USDCDecimals:  usdcDec,
		KRWCName:      krwcName,
		KRWCVersion:   krwcVer,
		KRWCDecimals:  krwcDec,
		KRWCUnitScale: fallbackUnitScale(krwcDec),
	}
}

// ReadTokenMetadata queries on-chain ERC-20 name/version/decimals and WonPool.unitScale with a 5m cache,
// falling back cleanly to configured DeploymentConfig defaults when a call is unavailable.
func (r *RPCLiquidityReader) ReadTokenMetadata(ctx context.Context) TokenMetadata {
	if r == nil {
		return defaultTokenMetadata(DeploymentConfig{})
	}
	now := time.Now()
	r.metaMu.RLock()
	if r.cachedMeta != nil && now.Sub(r.cachedAt) < tokenMetaCacheTTL {
		cp := *r.cachedMeta
		if cp.KRWCUnitScale != nil {
			cp.KRWCUnitScale = new(big.Int).Set(cp.KRWCUnitScale)
		}
		r.metaMu.RUnlock()
		return cp
	}
	r.metaMu.RUnlock()

	base := defaultTokenMetadata(r.Deployment)
	meta := base
	meta.USDCName = ReadTokenName(ctx, r.Sepolia, r.Deployment.SepoliaUSDCAddr, base.USDCName)
	meta.USDCVersion = ReadTokenVersion(ctx, r.Sepolia, r.Deployment.SepoliaUSDCAddr, base.USDCVersion)
	meta.USDCDecimals = ReadTokenDecimals(ctx, r.Sepolia, r.Deployment.SepoliaUSDCAddr, base.USDCDecimals)

	meta.KRWCName = ReadTokenName(ctx, r.StableNet, r.Deployment.WonAssetAddr, base.KRWCName)
	meta.KRWCVersion = ReadTokenVersion(ctx, r.StableNet, r.Deployment.WonAssetAddr, base.KRWCVersion)
	meta.KRWCDecimals = ReadTokenDecimals(ctx, r.StableNet, r.Deployment.WonAssetAddr, base.KRWCDecimals)

	if r.StableNet != nil && r.Deployment.WonPoolAddr != (common.Address{}) {
		if scale, err := callUint256(ctx, r.StableNet, r.Deployment.WonPoolAddr, wonPoolReadABI, "unitScale"); err == nil && scale != nil && scale.Sign() > 0 {
			meta.KRWCUnitScale = scale
		} else {
			meta.KRWCUnitScale = fallbackUnitScale(meta.KRWCDecimals)
		}
	} else {
		meta.KRWCUnitScale = fallbackUnitScale(meta.KRWCDecimals)
	}

	if r.Sepolia != nil || r.StableNet != nil {
		r.metaMu.Lock()
		stored := meta
		if stored.KRWCUnitScale != nil {
			stored.KRWCUnitScale = new(big.Int).Set(stored.KRWCUnitScale)
		}
		r.cachedMeta = &stored
		r.cachedAt = now
		r.metaMu.Unlock()
	}
	return meta
}

func fallbackUnitScale(decimals uint8) *big.Int {
	if decimals <= charge.WonDecimals {
		return big.NewInt(1)
	}
	exp := int64(decimals - charge.WonDecimals)
	return new(big.Int).Exp(big.NewInt(10), big.NewInt(exp), nil)
}

func callBalanceOf(ctx context.Context, client *ethclient.Client, token, holder common.Address) (*big.Int, error) {
	data, err := erc20LiquidityABI.Pack("balanceOf", holder)
	if err != nil {
		return nil, err
	}
	raw, err := client.CallContract(ctx, ethereum.CallMsg{To: &token, Data: data}, nil)
	if err != nil {
		return nil, err
	}
	vals, err := erc20LiquidityABI.Unpack("balanceOf", raw)
	if err != nil || len(vals) != 1 {
		return nil, fmt.Errorf("balanceOf unpack failed: %w", err)
	}
	bal, ok := vals[0].(*big.Int)
	if !ok || bal == nil || bal.Sign() < 0 {
		return nil, fmt.Errorf("invalid balanceOf value")
	}
	return bal, nil
}

func callUint256(ctx context.Context, client *ethclient.Client, contract common.Address, parsedABI abi.ABI, method string) (*big.Int, error) {
	data, err := parsedABI.Pack(method)
	if err != nil {
		return nil, err
	}
	raw, err := client.CallContract(ctx, ethereum.CallMsg{To: &contract, Data: data}, nil)
	if err != nil {
		return nil, err
	}
	vals, err := parsedABI.Unpack(method, raw)
	if err != nil || len(vals) != 1 {
		return nil, fmt.Errorf("%s unpack failed: %w", method, err)
	}
	out, ok := vals[0].(*big.Int)
	if !ok || out == nil || out.Sign() < 0 {
		return nil, fmt.Errorf("invalid %s uint256 value", method)
	}
	return out, nil
}

func callAddress(ctx context.Context, client *ethclient.Client, contract common.Address, parsedABI abi.ABI, method string) (common.Address, error) {
	data, err := parsedABI.Pack(method)
	if err != nil {
		return common.Address{}, err
	}
	raw, err := client.CallContract(ctx, ethereum.CallMsg{To: &contract, Data: data}, nil)
	if err != nil {
		return common.Address{}, err
	}
	vals, err := parsedABI.Unpack(method, raw)
	if err != nil || len(vals) != 1 {
		return common.Address{}, fmt.Errorf("%s unpack failed: %w", method, err)
	}
	addr, ok := vals[0].(common.Address)
	if !ok {
		return common.Address{}, fmt.Errorf("invalid %s address value", method)
	}
	return addr, nil
}
