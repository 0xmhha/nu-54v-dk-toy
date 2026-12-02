// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";
import {ChargeTypes} from "../src/charge/ChargeTypes.sol";
import {ChargeGovernance} from "../src/charge/ChargeGovernance.sol";
import {ChargeDeposit} from "../src/charge/ChargeDeposit.sol";
import {WonPool} from "../src/charge/WonPool.sol";
import {RedeemTypes} from "../src/charge/RedeemTypes.sol";
import {WonReturnVault} from "../src/charge/WonReturnVault.sol";
import {WonRedeem} from "../src/charge/WonRedeem.sol";
import {TestChargeUSDC} from "../src/test-token/TestChargeUSDC.sol";
import {TestKRW3009} from "../src/test-token/TestKRW3009.sol";
import {DeployRedeem} from "../script/DeployRedeem.s.sol";

/// @notice End-to-end dual-chain (Sepolia 11155111 <-> StableNet 8283) forward top-up and trip-end
/// reverse swap lifecycle, including split redemption, timeout refund and DeployRedeem handoff checks.
contract DualChainSwapFlowTest is Test {
    uint256 internal constant SEPOLIA = 11155111;
    uint256 internal constant STABLENET = 8283;

    uint256 internal constant RELAY_KEY = 0xA001;
    uint256 internal constant QUOTER_KEY = 0xA002;
    uint256 internal constant WITNESS_KEY = 0xA003;
    uint256 internal constant PAUSER_KEY = 0xA004;
    uint256 internal constant SIGNER1_KEY = 0xA005;
    uint256 internal constant SIGNER2_KEY = 0xA006;
    uint256 internal constant SIGNER3_KEY = 0xA007;
    uint256 internal constant TOURIST_SEPOLIA_KEY = 0xB001;
    uint256 internal constant BOARD_8283_KEY = 0xB002;
    uint256 internal constant DEPLOYER_KEY = 0xD001;

    uint256 internal constant RATE = 140_000; // 1,400.00 won per 1 USDC
    uint256 internal constant WON = 100;
    uint256 internal constant MIN_WON = 1_000 * WON;
    uint256 internal constant MAX_WON = 500_000 * WON;

    TestChargeUSDC internal usdc;
    TestKRW3009 internal krw;
    ChargeDeposit internal deposit;
    WonPool internal pool;
    WonReturnVault internal vault;
    WonRedeem internal wonRedeem;

    address internal tourist;
    address internal board;
    address internal merchant = address(0x4E12C4A0);
    address internal treasury = address(0x7EA5);
    uint256 internal seq;

    function setUp() public {
        vm.warp(1_800_000_000);
        tourist = vm.addr(TOURIST_SEPOLIA_KEY);
        board = vm.addr(BOARD_8283_KEY);

        // Deploy Sepolia USDC and StableNet KRWC.
        vm.chainId(SEPOLIA);
        usdc = new TestChargeUSDC(address(this));
        usdc.mint(tourist, 1_000e6);

        vm.chainId(STABLENET);
        krw = new TestKRW3009(address(this));
        address predictedPool = vm.computeCreateAddress(address(this), vm.getNonce(address(this)) + 1);

        // Deploy ChargeDeposit (11155111) + WonPool (8283).
        vm.chainId(SEPOLIA);
        deposit = new ChargeDeposit(
            _keys(),
            ChargeDeposit.Config({
                usdc: address(usdc),
                chainId: SEPOLIA,
                wonChainId: STABLENET,
                pool: predictedPool,
                won: address(krw),
                treasury: treasury,
                minWon: MIN_WON,
                maxWon: MAX_WON,
                minRate: RATE,
                maxRate: RATE
            })
        );

        vm.chainId(STABLENET);
        pool = new WonPool(
            _keys(),
            WonPool.Config({
                asset: address(krw),
                assetDecimals: 2,
                assetIsCoin: false,
                treasury: treasury,
                chainId: STABLENET,
                minWon: MIN_WON,
                minRate: RATE,
                maxRate: RATE,
                limits: WonPool.Limits({
                    perPayout: MAX_WON,
                    accountDaily: 2_000_000 * WON,
                    totalDaily: 5_000_000 * WON,
                    fastPerPayout: 100_000 * WON,
                    fastDaily: 1_000_000 * WON
                }),
                origin: WonPool.Origin({chainId: SEPOLIA, deposit: address(deposit)})
            })
        );
        assertEq(address(pool), predictedPool);
        krw.mint(address(pool), 5_000_000 * WON);

        // Deploy WonReturnVault (8283) + WonRedeem (11155111) and wire ChargeDeposit.spender.
        vault = new WonReturnVault(
            _keys(),
            WonReturnVault.Config({
                asset: address(krw),
                assetDecimals: 2,
                reserveSink: address(pool),
                treasury: treasury,
                chainId: STABLENET,
                minWon: MIN_WON,
                maxWon: MAX_WON,
                minRate: RATE,
                maxRate: RATE
            })
        );

        vm.chainId(SEPOLIA);
        wonRedeem = new WonRedeem(
            _keys(),
            WonRedeem.Config({
                chargeDeposit: address(deposit),
                chainId: SEPOLIA,
                sourceChainId: STABLENET,
                sourceVault: address(vault),
                treasury: treasury,
                minRate: RATE,
                maxRate: RATE,
                limits: WonRedeem.Limits({perTxMaxUsdc: 500e6, accountDailyUsdc: 1_000e6, totalDailyUsdc: 2_000e6})
            })
        );

        // 2-of-3 governance sets WonRedeem as codehash-pinned ChargeDeposit.spender.
        bytes memory args = abi.encode(address(wonRedeem), address(wonRedeem).codehash);
        bytes32 kind = keccak256("setSpender");
        bytes32 salt = bytes32("enable-redeem-v1");
        bytes32 action = deposit.actionOf(kind, args, salt);
        uint256 until = block.timestamp + 1 days;
        deposit.propose(kind, args, salt, until, _two(deposit, "propose", action, deposit.generation(), until));
        vm.warp(block.timestamp + 24 hours);
        deposit.setSpender(address(wonRedeem), address(wonRedeem).codehash, salt);
    }

    function _keys() internal pure returns (ChargeGovernance.Keys memory) {
        return ChargeGovernance.Keys({
            relay: vm.addr(RELAY_KEY),
            quoter: vm.addr(QUOTER_KEY),
            witness: vm.addr(WITNESS_KEY),
            pauser: vm.addr(PAUSER_KEY),
            signers: [vm.addr(SIGNER1_KEY), vm.addr(SIGNER2_KEY), vm.addr(SIGNER3_KEY)]
        });
    }

    function _sign(uint256 key, bytes32 digest) internal pure returns (bytes memory) {
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(key, digest);
        return abi.encodePacked(r, s, v);
    }

    function _two(ChargeGovernance target, string memory kind, bytes32 subject, uint256 round, uint256 until)
        internal
        view
        returns (bytes[2] memory)
    {
        bytes32 digest = target.actionDigest(keccak256(bytes(kind)), subject, round, until);
        return [_sign(SIGNER1_KEY, digest), _sign(SIGNER2_KEY, digest)];
    }

    function _forwardTopUp(uint256 usdcAmount, bool fastSettleViaConfirmPaid) internal returns (bytes32 depositId) {
        vm.chainId(SEPOLIA);
        ChargeTypes.Quote memory q = ChargeTypes.Quote({
            method: 1,
            usdc: address(usdc),
            payer: tourist,
            usdcAmount: usdcAmount,
            wonChainId: STABLENET,
            pool: address(pool),
            won: address(krw),
            board: board,
            wonAmount: ChargeTypes.wonFor(usdcAmount, RATE),
            rate: RATE,
            feeWon: 0,
            expiresAt: uint64(block.timestamp + 5 minutes),
            payBy: uint64(block.timestamp + 5 minutes + 2 hours),
            number: bytes32(++seq)
        });
        bytes memory qSig;
        (depositId, qSig) = _depositOnSepolia(q);
        _payOnStableNet(depositId, q, qSig);
        _finalizeDepositOnSepolia(depositId, fastSettleViaConfirmPaid);
    }

    function _depositOnSepolia(ChargeTypes.Quote memory q) internal returns (bytes32 depositId, bytes memory qSig) {
        bytes32 qId = deposit.quoteDigest(q);
        qSig = _sign(QUOTER_KEY, qId);
        bytes32 authHash = keccak256(
            abi.encode(
                usdc.RECEIVE_WITH_AUTHORIZATION_TYPEHASH(),
                tourist,
                address(deposit),
                q.usdcAmount,
                uint256(0),
                uint256(q.expiresAt),
                qId
            )
        );
        bytes memory authSig =
            _sign(TOURIST_SEPOLIA_KEY, keccak256(abi.encodePacked(hex"1901", usdc.DOMAIN_SEPARATOR(), authHash)));
        vm.prank(vm.addr(RELAY_KEY));
        depositId = deposit.depositWithAuthorization(q, qSig, authSig);
    }

    function _payOnStableNet(bytes32 depositId, ChargeTypes.Quote memory q, bytes memory qSig) internal {
        vm.chainId(STABLENET);
        WonPool.Origin memory orig = WonPool.Origin({chainId: SEPOLIA, deposit: address(deposit)});
        WonPool.Confirmation memory conf = WonPool.Confirmation({
            fast: false, sourceBlockHash: keccak256(abi.encode("sepolia-blk", seq)), until: block.timestamp + 1 hours
        });
        bytes memory wSig =
            _sign(WITNESS_KEY, pool.confirmationDigest(depositId, conf.sourceBlockHash, false, conf.until));
        vm.prank(vm.addr(RELAY_KEY));
        pool.pay(orig, q, qSig, conf, wSig);
    }

    function _finalizeDepositOnSepolia(bytes32 depositId, bool fastSettleViaConfirmPaid) internal {
        vm.chainId(SEPOLIA);
        uint256 until = block.timestamp + 1 hours;
        bytes32 wonBlk = keccak256(abi.encode("stablenet-blk", seq));
        bytes memory paidSig = _sign(WITNESS_KEY, deposit.paidDigest(depositId, wonBlk, until));
        vm.prank(vm.addr(RELAY_KEY));
        deposit.complete(depositId, wonBlk, until, paidSig);
        if (fastSettleViaConfirmPaid) {
            vm.prank(tourist);
            deposit.contest(depositId, 0, "");
            uint256 cUntil = block.timestamp + 1 days;
            deposit.confirmPaid(
                depositId, cUntil, _two(deposit, "confirmPaid", depositId, deposit.depositOf(depositId).round, cUntil)
            );
        } else {
            vm.warp(block.timestamp + deposit.CONTEST_WINDOW());
        }
    }

    function _lockOnStableNet(RedeemTypes.RedeemOrderQuote memory rq) internal returns (bytes32 redeemId) {
        vm.chainId(STABLENET);
        redeemId = vault.quoteDigest(rq);
        bytes memory qSig = _sign(QUOTER_KEY, redeemId);
        uint256 validAfter = block.timestamp - 1;
        uint256 validBefore = rq.quoteExpiry;
        bytes32 nonce = keccak256(abi.encode("board-0x87", redeemId));
        bytes32 structHash = keccak256(
            abi.encode(
                krw.TRANSFER_WITH_AUTHORIZATION_TYPEHASH(),
                board,
                address(vault),
                rq.wonAmount,
                validAfter,
                validBefore,
                nonce
            )
        );
        (uint8 v, bytes32 r, bytes32 s) =
            vm.sign(BOARD_8283_KEY, keccak256(abi.encodePacked(hex"1901", krw.DOMAIN_SEPARATOR(), structHash)));
        vault.initiateRedeemWithAuthorization(rq, qSig, validAfter, validBefore, nonce, v, r, s);
    }

    // ---- Scenario 1: End-to-End Forward Top-Up -> Merchant Spend -> Reverse Swap -> Pool Recycle ----

    function testEndToEndForwardSpendReverseAndPoolRecycle() public {
        // 1. Tourist tops up 200 USDC on Sepolia -> receives 280,000.00 KRWC on StableNet.
        bytes32 depositId = _forwardTopUp(200e6, false);
        assertEq(usdc.balanceOf(tourist), 800e6);
        assertEq(krw.balanceOf(board), 280_000 * WON);
        uint256 poolAfterPay = krw.balanceOf(address(pool));

        // 2. Tourist spends 70,000.00 KRWC (50 USDC worth) at a merchant in Korea.
        vm.chainId(STABLENET);
        vm.prank(board);
        krw.transfer(merchant, 70_000 * WON);
        uint256 leftoverWon = krw.balanceOf(board);
        assertEq(leftoverWon, 210_000 * WON); // 150 USDC worth remaining

        // 3. Trip-end reverse swap: board locks leftover 210,000.00 KRWC into WonReturnVault (8283).
        RedeemTypes.RedeemOrderQuote memory rq = RedeemTypes.RedeemOrderQuote({
            originDepositId: depositId,
            board: board,
            beneficiary: tourist,
            wonAmount: leftoverWon,
            usdcAmount: RedeemTypes.usdcFor(leftoverWon, RATE),
            rate: RATE,
            quoteExpiry: uint64(block.timestamp + 10 minutes),
            salt: bytes32(++seq)
        });
        assertEq(rq.usdcAmount, 150e6);
        bytes32 redeemId = _lockOnStableNet(rq);
        assertEq(krw.balanceOf(board), 0);
        assertEq(vault.totalLocked(), leftoverWon);

        // 4. Witness attests 8283 finality; relay executes WonRedeem.redeem -> ChargeDeposit.spend on Sepolia (11155111).
        vm.chainId(SEPOLIA);
        assertEq(wonRedeem.redeemIdOf(rq), redeemId);
        bytes memory qSig = _sign(QUOTER_KEY, redeemId);
        RedeemTypes.WitnessAttestation memory att = RedeemTypes.WitnessAttestation({
            redeemId: redeemId,
            sourceChainId: STABLENET,
            vaultContract: address(vault),
            sourceBlockHash: keccak256("stablenet-redeem-blk-900"),
            sourceBlockNumber: 900,
            validUntil: uint64(block.timestamp + 1 hours)
        });
        bytes memory wSig = _sign(WITNESS_KEY, wonRedeem.attestationDigest(att));

        vm.prank(vm.addr(RELAY_KEY));
        wonRedeem.redeem(rq, qSig, att, wSig);

        // Tourist's original Sepolia wallet received exact 150 USDC back!
        assertEq(usdc.balanceOf(tourist), 950e6);
        assertEq(deposit.depositOf(depositId).left, 50e6);
        assertEq(deposit.totalHeld(), 50e6);

        // 5. Witness confirms Sepolia completion -> WonReturnVault recycles KRWC back to WonPool.
        vm.chainId(STABLENET);
        bytes32 sepBlk = keccak256("sepolia-redeem-blk-555");
        uint256 until = block.timestamp + 1 hours;
        bytes memory completeSig = _sign(WITNESS_KEY, vault.completeDigest(redeemId, sepBlk, until));
        vm.prank(vm.addr(RELAY_KEY));
        vault.completeRedeem(redeemId, sepBlk, until, completeSig);

        assertEq(vault.totalLocked(), 0);
        assertEq(krw.balanceOf(address(vault)), 0);
        assertEq(krw.balanceOf(address(pool)), poolAfterPay + leftoverWon);
    }

    // ---- Scenario 2: Multi-Deposit Split Reverse Swap ----

    function testEndToEndMultiDepositSplitReverseSwap() public {
        bytes32 dep1 = _forwardTopUp(100e6, true);
        bytes32 dep2 = _forwardTopUp(100e6, true);
        assertEq(krw.balanceOf(board), 280_000 * WON);

        // Spend 28,000 won -> 252,000 won (180 USDC) left, exceeding either single deposit's 100 USDC.
        vm.chainId(STABLENET);
        vm.prank(board);
        krw.transfer(merchant, 28_000 * WON);
        uint256 leftover = krw.balanceOf(board);
        assertEq(leftover, 252_000 * WON);

        RedeemTypes.RedeemOrderQuote memory rq = RedeemTypes.RedeemOrderQuote({
            originDepositId: dep1,
            board: board,
            beneficiary: tourist,
            wonAmount: leftover,
            usdcAmount: RedeemTypes.usdcFor(leftover, RATE),
            rate: RATE,
            quoteExpiry: uint64(block.timestamp + 10 minutes),
            salt: bytes32(++seq)
        });
        assertEq(rq.usdcAmount, 180e6);
        bytes32 redeemId = _lockOnStableNet(rq);

        vm.chainId(SEPOLIA);
        RedeemTypes.WitnessAttestation memory att = RedeemTypes.WitnessAttestation({
            redeemId: redeemId,
            sourceChainId: STABLENET,
            vaultContract: address(vault),
            sourceBlockHash: keccak256("stablenet-split-blk"),
            sourceBlockNumber: 901,
            validUntil: uint64(block.timestamp + 1 hours)
        });
        bytes32[] memory ids = new bytes32[](2);
        uint256[] memory amts = new uint256[](2);
        (ids[0], ids[1]) = (dep1, dep2);
        (amts[0], amts[1]) = (100e6, 80e6);

        bytes memory qSig = _sign(QUOTER_KEY, redeemId);
        bytes memory wSig = _sign(WITNESS_KEY, wonRedeem.attestationDigest(att));
        uint256 touristBefore = usdc.balanceOf(tourist);
        vm.prank(vm.addr(RELAY_KEY));
        wonRedeem.redeemFromMultipleDeposits(ids, amts, rq, qSig, att, wSig);

        assertEq(usdc.balanceOf(tourist), touristBefore + 180e6);
        assertEq(deposit.depositOf(dep1).left, 0);
        assertEq(deposit.depositOf(dep2).left, 20e6);
    }

    // ---- Scenario 3: Timeout Safety (Sepolia Expires -> StableNet Refund Never Races) ----

    function testCrossChainTimeoutPreventsRaceAndRefundsBoard() public {
        bytes32 depId = _forwardTopUp(100e6, true);
        RedeemTypes.RedeemOrderQuote memory rq = RedeemTypes.RedeemOrderQuote({
            originDepositId: depId,
            board: board,
            beneficiary: tourist,
            wonAmount: 140_000 * WON,
            usdcAmount: 100e6,
            rate: RATE,
            quoteExpiry: uint64(block.timestamp + 10 minutes),
            salt: bytes32(++seq)
        });
        bytes32 redeemId = _lockOnStableNet(rq);
        assertEq(krw.balanceOf(board), 0);

        // Warp past Sepolia REDEEM_WINDOW + SIGNED_REFUND_DELAY (4 hours after quoteExpiry).
        uint64 refundAt = vault.refundOpensAt(redeemId);
        vm.warp(refundAt);

        // On Sepolia, WonRedeem permanently refuses redemption after quoteExpiry + REDEEM_WINDOW.
        vm.chainId(SEPOLIA);
        RedeemTypes.WitnessAttestation memory att = RedeemTypes.WitnessAttestation({
            redeemId: redeemId,
            sourceChainId: STABLENET,
            vaultContract: address(vault),
            sourceBlockHash: keccak256("stablenet-late-blk"),
            sourceBlockNumber: 902,
            validUntil: uint64(block.timestamp + 1 hours)
        });
        bytes memory qSig = _sign(QUOTER_KEY, redeemId);
        bytes memory wSig = _sign(WITNESS_KEY, wonRedeem.attestationDigest(att));
        vm.prank(vm.addr(RELAY_KEY));
        vm.expectRevert(ChargeGovernance.InvalidTime.selector);
        wonRedeem.redeem(rq, qSig, att, wSig);

        // On StableNet, 2-of-3 signers safely refund board's KRWC.
        vm.chainId(STABLENET);
        bytes32 noRedeemBlk = keccak256("sepolia-verified-unredeemed");
        uint256 until = block.timestamp + 1 days;
        vault.refundRedeemBySigners(
            redeemId,
            noRedeemBlk,
            until,
            _two(vault, "refundRedeem", keccak256(abi.encode(redeemId, noRedeemBlk)), 0, until)
        );
        assertEq(krw.balanceOf(board), 140_000 * WON);
        assertEq(vault.totalLocked(), 0);
    }

    // ---- Scenario 4: DeployRedeem Script Handoff Verification ----

    function testDeployRedeemScriptDualChainHandoff() public {
        DeployRedeem script = new DeployRedeem();
        DeployRedeem.Shared memory shared = DeployRedeem.Shared({
            deployer: vm.addr(DEPLOYER_KEY), keys: _keys(), treasury: treasury, minRate: RATE, maxRate: RATE
        });

        vm.chainId(STABLENET);
        WonReturnVault deployedVault = script.deployVault(
            shared,
            WonReturnVault.Config({
                asset: address(krw),
                assetDecimals: 2,
                reserveSink: address(pool),
                treasury: treasury,
                chainId: STABLENET,
                minWon: MIN_WON,
                maxWon: MAX_WON,
                minRate: RATE,
                maxRate: RATE
            })
        );
        DeployRedeem.Handoff memory h = script.parseHandoff(script.handoffJson(script.handoffOf(deployedVault)));
        assertEq(h.vault, address(deployedVault));
        assertEq(h.sourceChainId, STABLENET);

        vm.chainId(SEPOLIA);
        WonRedeem deployedRedeem = script.deployRedeem(
            shared,
            WonRedeem.Config({
                chargeDeposit: address(deposit),
                chainId: SEPOLIA,
                sourceChainId: h.sourceChainId,
                sourceVault: h.vault,
                treasury: treasury,
                minRate: RATE,
                maxRate: RATE,
                limits: WonRedeem.Limits({perTxMaxUsdc: 200e6, accountDailyUsdc: 500e6, totalDailyUsdc: 1_000e6})
            }),
            h
        );
        assertEq(deployedRedeem.sourceVault(), address(deployedVault));
        assertEq(deployedRedeem.chargeDeposit(), address(deposit));
        assertTrue(address(deployedRedeem).codehash != bytes32(0));
    }
}
