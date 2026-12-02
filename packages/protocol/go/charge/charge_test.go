package charge

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestConversionMathMatchesSolidity(t *testing.T) {
	rate := big.NewInt(140_000) // 1,400.00 won per 1 USDC

	// 10.000000 USDC -> 14,000.00 won = 1,400,000 (0.01 won units)
	won, err := WonFor(big.NewInt(10_000_000), rate)
	if err != nil || won.Cmp(big.NewInt(1_400_000)) != 0 {
		t.Fatalf("WonFor(10 USDC, 140000) = %v, %v", won, err)
	}

	// Fractional truncation: 1e-6 USDC * 140000 / 1e6 = 0
	wonTiny, err := WonFor(big.NewInt(1), rate)
	if err != nil || wonTiny.Sign() != 0 {
		t.Fatalf("WonFor(1, 140000) = %v, %v", wonTiny, err)
	}

	// Forward UsdcFor rounds UP: 1,400,001 * 1e6 / 140,000 = 10,000,007.14... -> 10,000,008
	usdcUp, err := UsdcFor(big.NewInt(1_400_001), rate)
	if err != nil || usdcUp.Cmp(big.NewInt(10_000_008)) != 0 {
		t.Fatalf("UsdcFor(1400001, 140000) = %v, %v", usdcUp, err)
	}
	// Exact multiple stays exact
	usdcExact, err := UsdcFor(big.NewInt(1_400_000), rate)
	if err != nil || usdcExact.Cmp(big.NewInt(10_000_000)) != 0 {
		t.Fatalf("UsdcFor(1400000, 140000) = %v, %v", usdcExact, err)
	}

	// Reverse RedeemUsdcFor rounds DOWN: 1,400,001 * 1e6 / 140,000 = 10,000,007
	usdcDown, err := RedeemUsdcFor(big.NewInt(1_400_001), rate)
	if err != nil || usdcDown.Cmp(big.NewInt(10_000_007)) != 0 {
		t.Fatalf("RedeemUsdcFor(1400001, 140000) = %v, %v", usdcDown, err)
	}

	// Zero rate and negative inputs rejected
	if _, err := WonFor(big.NewInt(100), big.NewInt(0)); err == nil {
		t.Fatal("expected error for zero rate in WonFor")
	}
	if _, err := UsdcFor(big.NewInt(-1), rate); err == nil {
		t.Fatal("expected error for negative wonAmount in UsdcFor")
	}
	if _, err := RedeemUsdcFor(big.NewInt(100), big.NewInt(0)); err == nil {
		t.Fatal("expected error for zero rate in RedeemUsdcFor")
	}
}

func TestForwardDigestsAndSignatureVerification(t *testing.T) {
	quoterKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	witnessKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	quoterAddr := crypto.PubkeyToAddress(quoterKey.PublicKey)
	witnessAddr := crypto.PubkeyToAddress(witnessKey.PublicKey)

	chargeDeposit := common.HexToAddress("0x5987011531B99084b1ff099Be55fC53833bF704b")
	wonPool := common.HexToAddress("0xfEe0cc1e688F06707810915FC7F946375F5bB0F9")
	sepoliaDomain, err := Domain(big.NewInt(11155111), chargeDeposit)
	if err != nil {
		t.Fatal(err)
	}
	poolDomain, err := Domain(big.NewInt(8283), wonPool)
	if err != nil {
		t.Fatal(err)
	}
	if sepoliaDomain == poolDomain {
		t.Fatal("cross-chain domains must differ")
	}

	q := Quote{
		Method:     MethodAuthorization,
		USDC:       common.HexToAddress("0x406c5df7d2470ff148e457fabeb083bc401ec7c0"),
		Payer:      common.HexToAddress("0x1111111111111111111111111111111111111111"),
		USDCAmount: big.NewInt(10_000_000),
		WonChainID: big.NewInt(8283),
		Pool:       wonPool,
		Won:        common.HexToAddress("0x6cc9a40694b62D37708C498F4f767F13807765eA"),
		Board:      common.HexToAddress("0x2222222222222222222222222222222222222222"),
		WonAmount:  big.NewInt(1_400_000),
		Rate:       big.NewInt(140_000),
		FeeWon:     big.NewInt(0),
		ExpiresAt:  1_800_000_600,
		PayBy:      1_800_000_600 + PayWindow,
		Number:     crypto.Keccak256Hash([]byte("quote-1")),
	}
	depositID, err := QuoteDigest(sepoliaDomain, q)
	if err != nil || depositID == (common.Hash{}) {
		t.Fatalf("QuoteDigest failed: %v", err)
	}
	// Mutating any field changes digest
	qMut := q
	qMut.WonAmount = big.NewInt(1_400_001)
	if mutID, err := QuoteDigest(sepoliaDomain, qMut); err != nil || mutID == depositID {
		t.Fatalf("mutated quote produced identical digest")
	}

	sig, err := SignDigest(quoterKey, depositID)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifySignature(depositID, sig, quoterAddr) {
		t.Fatal("valid quoter signature failed verification")
	}
	if VerifySignature(depositID, sig, witnessAddr) {
		t.Fatal("wrong signer accepted")
	}

	// Reject malleable high-s signature
	highS := append([]byte(nil), sig...)
	secpN := crypto.S256().Params().N
	sVal := new(big.Int).SetBytes(highS[32:64])
	sFlip := new(big.Int).Sub(secpN, sVal)
	sFlip.FillBytes(highS[32:64])
	if highS[64] == 27 {
		highS[64] = 28
	} else {
		highS[64] = 27
	}
	if VerifySignature(depositID, highS, quoterAddr) {
		t.Fatal("high-s malleable signature was accepted")
	}

	// Reject invalid v values (0 or 1 instead of 27 or 28)
	badV := append([]byte(nil), sig...)
	badV[64] -= 27
	if VerifySignature(depositID, badV, quoterAddr) {
		t.Fatal("non-27/28 v value was accepted")
	}

	// ConfirmationDigest & PaidDigest
	srcBlock := crypto.Keccak256Hash([]byte("sepolia-block-100"))
	confDigest, err := ConfirmationDigest(poolDomain, depositID, srcBlock, false, big.NewInt(1_800_001_000))
	if err != nil {
		t.Fatal(err)
	}
	confSig, err := SignDigest(witnessKey, confDigest)
	if err != nil || !VerifySignature(confDigest, confSig, witnessAddr) {
		t.Fatalf("confirmation verification failed: %v", err)
	}

	wonBlock := crypto.Keccak256Hash([]byte("stablenet-block-200"))
	paidDigest, err := PaidDigest(sepoliaDomain, depositID, wonBlock, big.NewInt(0), big.NewInt(1_800_002_000))
	if err != nil {
		t.Fatal(err)
	}
	paidSig, err := SignDigest(witnessKey, paidDigest)
	if err != nil || !VerifySignature(paidDigest, paidSig, witnessAddr) {
		t.Fatalf("paid digest verification failed: %v", err)
	}
	// Round change invalidates prior signature
	paidRound1, err := PaidDigest(sepoliaDomain, depositID, wonBlock, big.NewInt(1), big.NewInt(1_800_002_000))
	if err != nil || paidRound1 == paidDigest || VerifySignature(paidRound1, paidSig, witnessAddr) {
		t.Fatal("paid signature survived round change")
	}
}

func TestReverseRedeemDigestsMatchRedeemTypes(t *testing.T) {
	quoterKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	witnessKey, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	quoterAddr := crypto.PubkeyToAddress(quoterKey.PublicKey)
	witnessAddr := crypto.PubkeyToAddress(witnessKey.PublicKey)

	returnVault := common.HexToAddress("0x3333333333333333333333333333333333333333")
	wonRedeem := common.HexToAddress("0x4444444444444444444444444444444444444444")

	vaultDomain, err := RedeemDomain(big.NewInt(8283), returnVault)
	if err != nil {
		t.Fatal(err)
	}
	redeemDomain, err := RedeemDomain(big.NewInt(11155111), wonRedeem)
	if err != nil {
		t.Fatal(err)
	}
	// Ensure NU54 Redeem domain is distinct from NU54 Charge domain on the same address & chainId.
	chargeDomain, err := Domain(big.NewInt(8283), returnVault)
	if err != nil || chargeDomain == vaultDomain {
		t.Fatal("RedeemDomain must be distinct from Charge Domain")
	}

	rq := RedeemOrderQuote{
		OriginDepositID: crypto.Keccak256Hash([]byte("origin-deposit-1")),
		Board:           common.HexToAddress("0x2222222222222222222222222222222222222222"),
		Beneficiary:     common.HexToAddress("0x1111111111111111111111111111111111111111"),
		WonAmount:       big.NewInt(700_000), // 7,000.00 won
		USDCAmount:      big.NewInt(5_000_000),
		Rate:            big.NewInt(140_000),
		QuoteExpiry:     1_800_003_600,
		Salt:            crypto.Keccak256Hash([]byte("salt-1")),
	}
	redeemID, err := RedeemQuoteDigest(vaultDomain, rq)
	if err != nil || redeemID == (common.Hash{}) {
		t.Fatalf("RedeemQuoteDigest failed: %v", err)
	}
	qSig, err := SignDigest(quoterKey, redeemID)
	if err != nil || !VerifySignature(redeemID, qSig, quoterAddr) {
		t.Fatalf("redeem quote sig verify failed: %v", err)
	}

	att := WitnessAttestation{
		RedeemID:          redeemID,
		SourceChainID:     big.NewInt(8283),
		VaultContract:     returnVault,
		SourceBlockHash:   crypto.Keccak256Hash([]byte("stablenet-final-block-999")),
		SourceBlockNumber: 999,
		ValidUntil:        1_800_004_000,
	}
	wDigest, err := WitnessDigest(redeemDomain, att)
	if err != nil || wDigest == (common.Hash{}) {
		t.Fatalf("WitnessDigest failed: %v", err)
	}
	wSig, err := SignDigest(witnessKey, wDigest)
	if err != nil || !VerifySignature(wDigest, wSig, witnessAddr) {
		t.Fatalf("witness attestation verify failed: %v", err)
	}

	// Complete digest on WonReturnVault
	sepBlock := crypto.Keccak256Hash([]byte("sepolia-final-block-555"))
	compDigest, err := RedeemCompleteDigest(vaultDomain, redeemID, sepBlock, big.NewInt(0), big.NewInt(1_800_005_000))
	if err != nil {
		t.Fatal(err)
	}
	compSig, err := SignDigest(witnessKey, compDigest)
	if err != nil || !VerifySignature(compDigest, compSig, witnessAddr) {
		t.Fatal("redeem complete sig verify failed")
	}

	// EIP-3009 transferWithAuthorization & receiveWithAuthorization digests are distinct
	d1, err := ReceiveWithAuthorizationDigest("TestUSDC", "1", big.NewInt(11155111),
		common.HexToAddress("0x406c5df7d2470ff148e457fabeb083bc401ec7c0"),
		rq.Beneficiary, returnVault, big.NewInt(5_000_000), big.NewInt(0), big.NewInt(1_800_003_600), redeemID)
	if err != nil {
		t.Fatal(err)
	}
	d2, err := TransferWithAuthorizationDigest("TestUSDC", "1", big.NewInt(11155111),
		common.HexToAddress("0x406c5df7d2470ff148e457fabeb083bc401ec7c0"),
		rq.Beneficiary, returnVault, big.NewInt(5_000_000), big.NewInt(0), big.NewInt(1_800_003_600), redeemID)
	if err != nil || d1 == d2 {
		t.Fatal("EIP-3009 receive and transfer digests must differ")
	}
}
