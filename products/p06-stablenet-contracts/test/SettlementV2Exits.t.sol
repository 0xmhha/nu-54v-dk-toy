// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";
import {SettlementV2} from "../src/SettlementV2.sol";
import {PaymentTypesV2 as Types} from "../src/PaymentTypesV2.sol";
import {DelayedChanges} from "../src/governance/DelayedChanges.sol";
import {TestUSDC} from "../src/test-token/TestUSDC.sol";

/// @notice Every role is its own address: governor, token owner, payout address, merchant and refund signers,
/// payer device, the account that funds the reserve.
abstract contract V2ExitsBase is Test {
    uint256 internal constant MERCHANT_KEY = 0xA11CE;
    uint256 internal constant REFUND_KEY = 0xB0B;
    uint256 internal constant PAYER_KEY = 0xD1CE;
    uint256 internal constant NEXT_KEY = 0xC0FFEE;
    bytes32 internal constant MERCHANT = bytes32(uint256(0x4d31));
    uint64 internal constant DAY = 24 hours;
    uint64 internal constant WAIT = 7 days;
    uint64 internal constant WINDOW = 3 days;

    address internal governor = makeAddr("governor");
    address internal tokenOwner = makeAddr("tokenOwner");
    address internal beneficiary = makeAddr("beneficiary");
    address internal renter = makeAddr("renterWithdrawal");
    address internal merchantFunder = makeAddr("merchantFunder");
    address internal stranger = makeAddr("stranger");
    address internal merchantSigner;
    address internal refundSigner;
    address internal payer;
    uint256 internal start = 1_800_000_000;

    TestUSDC internal asset;
    SettlementV2 internal v2;

    function setUp() public virtual {
        vm.chainId(8283);
        vm.warp(start);
        merchantSigner = vm.addr(MERCHANT_KEY);
        refundSigner = vm.addr(REFUND_KEY);
        payer = vm.addr(PAYER_KEY);
        asset = new TestUSDC(tokenOwner);
        v2 = new SettlementV2(address(asset), governor, false);
        vm.prank(tokenOwner);
        asset.setTrustedSender(address(v2), true);
        vm.startPrank(governor);
        v2.registerMerchant(MERCHANT, merchantSigner, beneficiary, refundSigner);
        v2.registerPayer(payer, 1, 2, renter);
        vm.stopPrank();
        fundEscrow(100e6);
        fundReserve(MERCHANT, 500e6);
    }

    function fundEscrow(uint256 amount) internal {
        vm.prank(tokenOwner);
        asset.mint(governor, amount);
        vm.startPrank(governor);
        asset.approve(address(v2), amount);
        v2.depositEscrow(payer, 1, amount);
        vm.stopPrank();
    }

    function fundReserve(bytes32 merchantId, uint256 amount) internal {
        vm.prank(tokenOwner);
        asset.mint(merchantFunder, amount);
        vm.startPrank(merchantFunder);
        asset.approve(address(v2), amount);
        v2.fundRefundReserve(merchantId, amount);
        vm.stopPrank();
    }

    function quote(uint256 order, uint256 amount) internal view returns (Types.MerchantQuote memory) {
        return Types.MerchantQuote({
            quoteId: keccak256(abi.encode("quote", order)),
            tenantCommitment: keccak256("tenant"),
            branchCommitment: keccak256("branch"),
            orderId: bytes32(order),
            merchantId: MERCHANT,
            claimCommitment: keccak256("claim"),
            intentCommitment: keccak256("intent"),
            payer: payer,
            asset: address(asset),
            beneficiary: beneficiary,
            amount: amount,
            nonce: order,
            merchantKeyVersion: 1,
            beneficiaryVersion: 1,
            payerGeneration: 1,
            issuedAt: uint64(block.timestamp),
            expiresAt: uint64(block.timestamp + 120),
            mode: 1,
            payerRole: 2
        });
    }

    function pay(uint256 order, uint256 amount) internal returns (bytes32) {
        Types.MerchantQuote memory q = quote(order, amount);
        bytes32 digest = v2.quoteDigest(q);
        v2.settle(q, sign(MERCHANT_KEY, digest), sign(PAYER_KEY, v2.approvalDigest(digest)));
        return q.orderId;
    }

    function refund(bytes32 orderId, uint256 id, uint256 amount) internal {
        Types.RefundAuthorization memory a =
            Types.RefundAuthorization(MERCHANT, orderId, bytes32(id), amount, 1, uint64(block.timestamp + 90));
        v2.refund(a, sign(REFUND_KEY, v2.refundDigest(a)));
    }

    function sign(uint256 key, bytes32 hash) internal pure returns (bytes memory) {
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(key, hash);
        return abi.encodePacked(r, s, v);
    }

    function owed() internal view returns (uint256) {
        return v2.totalEscrow() + v2.totalRefundReserve();
    }
}

contract SettlementV2ReserveExitTest is V2ExitsBase {
    event ReserveWithdrawalRequested(
        bytes32 indexed merchantId, address indexed recipient, uint256 amount, uint64 readyAt, uint64 lapsesAt
    );
    event ReserveWithdrawalCancelled(bytes32 indexed merchantId, address by);
    event RefundReserveWithdrawn(bytes32 indexed merchantId, address indexed recipient, uint256 amount);

    /// The audit proof (V2RefundReserveNoExit): 470 of 500 was never needed. It now goes back to the payout address.
    function testTheUnusedReserveGoesBackToThePayoutAddress() public {
        bytes32 order = pay(1, 30e6);
        refund(order, 1, 30e6);
        assertEq(v2.refundReserve(MERCHANT), 470e6);

        vm.expectEmit(address(v2));
        emit ReserveWithdrawalRequested(
            MERCHANT, beneficiary, 470e6, uint64(start) + WAIT, uint64(start) + WAIT + WINDOW
        );
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 470e6);
        (address recipient, uint64 version, uint64 readyAt, uint256 amount) = v2.reserveWithdrawals(MERCHANT);
        assertEq(recipient, beneficiary);
        assertEq(version, 1);
        assertEq(readyAt, start + WAIT);
        assertEq(amount, 470e6);

        vm.expectRevert(SettlementV2.InvalidTime.selector);
        v2.withdrawRefundReserve(MERCHANT);
        vm.warp(start + WAIT - 1);
        vm.expectRevert(SettlementV2.InvalidTime.selector);
        v2.withdrawRefundReserve(MERCHANT);
        vm.warp(start + WAIT);
        vm.expectEmit(address(v2));
        emit RefundReserveWithdrawn(MERCHANT, beneficiary, 470e6);
        vm.prank(stranger); // anyone may send it; the money only goes to the payout address
        v2.withdrawRefundReserve(MERCHANT);
        assertEq(asset.balanceOf(beneficiary), 30e6 + 470e6, "the sale and the unused reserve");
        assertEq(v2.refundReserve(MERCHANT), 0);
        assertEq(v2.totalRefundReserve(), 0);
        assertEq(asset.balanceOf(address(v2)), owed());
        vm.expectRevert(SettlementV2.InvalidParameters.selector);
        v2.withdrawRefundReserve(MERCHANT); // used up
    }

    function testOnlyThePayoutAddressAsks() public {
        address[5] memory others = [governor, merchantSigner, refundSigner, merchantFunder, stranger];
        for (uint256 i; i < others.length; ++i) {
            vm.prank(others[i]);
            vm.expectRevert(SettlementV2.Unauthorized.selector);
            v2.requestReserveWithdrawal(MERCHANT, 1);
        }
        vm.startPrank(beneficiary);
        vm.expectRevert(SettlementV2.InvalidMerchant.selector);
        v2.requestReserveWithdrawal(bytes32(uint256(99)), 1);
        vm.expectRevert(SettlementV2.InvalidParameters.selector);
        v2.requestReserveWithdrawal(MERCHANT, 0);
        vm.expectRevert(SettlementV2.InsufficientFunds.selector);
        v2.requestReserveWithdrawal(MERCHANT, 500e6 + 1);
        vm.stopPrank();
        (,, uint64 readyAt,) = v2.reserveWithdrawals(MERCHANT);
        assertEq(readyAt, 0);
    }

    /// A refund sent while the withdrawal waits is paid; the withdrawal then lacks money and is refused.
    function testRefundsWhileItWaitsComeFirst() public {
        bytes32 order = pay(1, 30e6);
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 500e6);
        vm.warp(start + WAIT - 1);
        refund(order, 1, 30e6);
        assertEq(asset.balanceOf(address(v2)) - v2.totalEscrow(), 470e6);
        vm.warp(start + WAIT);
        vm.expectRevert(SettlementV2.InsufficientFunds.selector);
        v2.withdrawRefundReserve(MERCHANT);
        assertEq(v2.refundReserve(MERCHANT), 470e6);
        // The payout address asks again for what is left.
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 470e6);
        vm.warp(start + 2 * WAIT);
        v2.withdrawRefundReserve(MERCHANT);
        assertEq(v2.refundReserve(MERCHANT), 0);
    }

    /// An honest refund signed for 90 seconds before the request ends long before the withdrawal can be sent.
    function testARefundSignedBeforeTheRequestEndsBeforeItIsReady() public {
        bytes32 order = pay(1, 30e6);
        Types.RefundAuthorization memory a =
            Types.RefundAuthorization(MERCHANT, order, bytes32(uint256(1)), 30e6, 1, uint64(block.timestamp + 90));
        bytes memory signature = sign(REFUND_KEY, v2.refundDigest(a));
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 500e6);
        (,, uint64 readyAt,) = v2.reserveWithdrawals(MERCHANT);
        assertLt(a.expiresAt, readyAt);
        v2.refund(a, signature); // still inside its 90 seconds: paid from the reserve
        assertEq(asset.balanceOf(payer), 0, "escrow mode credits the payer's escrow balance");
        assertEq(v2.escrowBalance(payer, 1), 100e6);
    }

    function testAWithdrawalLapses() public {
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 100e6);
        vm.warp(start + WAIT + WINDOW + 1);
        vm.expectRevert(SettlementV2.InvalidTime.selector);
        v2.withdrawRefundReserve(MERCHANT);
        vm.warp(start + WAIT + WINDOW);
        v2.withdrawRefundReserve(MERCHANT); // the last second of its window
        assertEq(asset.balanceOf(beneficiary), 100e6);
    }

    function testTheAskerOrTheGovernorCancels() public {
        vm.expectRevert(SettlementV2.InvalidParameters.selector);
        v2.cancelReserveWithdrawal(MERCHANT);
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 100e6);
        address[4] memory others = [merchantSigner, refundSigner, merchantFunder, stranger];
        for (uint256 i; i < others.length; ++i) {
            vm.prank(others[i]);
            vm.expectRevert(SettlementV2.Unauthorized.selector);
            v2.cancelReserveWithdrawal(MERCHANT);
        }
        vm.expectEmit(address(v2));
        emit ReserveWithdrawalCancelled(MERCHANT, beneficiary);
        vm.prank(beneficiary);
        v2.cancelReserveWithdrawal(MERCHANT);

        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 100e6);
        vm.expectEmit(address(v2));
        emit ReserveWithdrawalCancelled(MERCHANT, governor);
        vm.prank(governor);
        v2.cancelReserveWithdrawal(MERCHANT);
        vm.warp(start + WAIT);
        vm.expectRevert(SettlementV2.InvalidParameters.selector);
        v2.withdrawRefundReserve(MERCHANT);
        assertEq(v2.refundReserve(MERCHANT), 500e6);
    }

    function testANewRequestReplacesTheWaitingOne() public {
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 100e6);
        vm.warp(start + DAY);
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 200e6);
        vm.warp(start + WAIT);
        vm.expectRevert(SettlementV2.InvalidTime.selector); // the clock started again
        v2.withdrawRefundReserve(MERCHANT);
        vm.warp(start + DAY + WAIT);
        v2.withdrawRefundReserve(MERCHANT);
        assertEq(asset.balanceOf(beneficiary), 200e6);
    }

    /// A payout address replaced in the meantime gets nothing: the request names the version it was made under.
    function testAReplacedPayoutAddressCannotCollect() public {
        address next = makeAddr("next payout");
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 100e6);
        vm.prank(governor);
        v2.scheduleMerchantRotation(MERCHANT, merchantSigner, next);
        vm.warp(start + DAY);
        vm.prank(governor);
        v2.rotateMerchant(MERCHANT, merchantSigner, next, new bytes32[](0));
        vm.warp(start + WAIT);
        vm.expectRevert(SettlementV2.InvalidMerchant.selector);
        v2.withdrawRefundReserve(MERCHANT);
        // The new payout address asks for itself.
        vm.prank(beneficiary);
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.requestReserveWithdrawal(MERCHANT, 100e6);
        vm.prank(next);
        v2.requestReserveWithdrawal(MERCHANT, 100e6);
        vm.warp(start + 2 * WAIT);
        v2.withdrawRefundReserve(MERCHANT);
        assertEq(asset.balanceOf(next), 100e6);
        assertEq(asset.balanceOf(beneficiary), 0);
    }

    /// The governor cannot take the reserve: it cannot ask, and becoming the payout address waits a day in public
    /// and the merchant's signer cancels it.
    function testTheGovernorCannotTakeTheReserve() public {
        vm.startPrank(governor);
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.requestReserveWithdrawal(MERCHANT, 500e6);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateMerchant(MERCHANT, merchantSigner, governor, new bytes32[](0));
        bytes32 id = v2.scheduleMerchantRotation(MERCHANT, merchantSigner, governor);
        vm.stopPrank();
        v2.cancelChangeBySignature(id, sign(MERCHANT_KEY, v2.changeCancelDigest(id)));
        vm.warp(start + DAY);
        vm.startPrank(governor);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateMerchant(MERCHANT, merchantSigner, governor, new bytes32[](0));
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.requestReserveWithdrawal(MERCHANT, 500e6);
        vm.stopPrank();
        assertEq(v2.refundReserve(MERCHANT), 500e6);
    }

    /// Owner decision: a leaked merchant key keeps its veto and the merchant moves to a new id. The old id's payout
    /// address still takes the old reserve back, and the leaked key has no part in it.
    function testAMerchantMovedAfterALeakedKeyRecoversItsOldReserve() public {
        bytes32 moved = bytes32(uint256(0x4d32));
        address freshSigner = vm.addr(NEXT_KEY);
        vm.prank(governor);
        bytes32 id = v2.scheduleMerchantRotation(MERCHANT, freshSigner, beneficiary);
        // The thief holding the leaked key vetoes the rotation.
        v2.cancelChangeBySignature(id, sign(MERCHANT_KEY, v2.changeCancelDigest(id)));
        vm.startPrank(governor);
        v2.setMerchantActive(MERCHANT, false);
        v2.registerMerchant(moved, freshSigner, beneficiary, makeAddr("fresh refund signer"));
        vm.stopPrank();

        vm.prank(merchantSigner); // the leaked key cannot ask
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.requestReserveWithdrawal(MERCHANT, 500e6);
        vm.prank(beneficiary);
        v2.requestReserveWithdrawal(MERCHANT, 500e6);
        vm.prank(merchantSigner); // nor cancel
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.cancelReserveWithdrawal(MERCHANT);
        // A ChangeCancel signature has nothing to stop: the withdrawal is not a scheduled change.
        bytes32 guess = keccak256(abi.encode(MERCHANT, uint256(500e6)));
        bytes memory veto = sign(MERCHANT_KEY, v2.changeCancelDigest(guess));
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.cancelChangeBySignature(guess, veto);
        vm.warp(start + WAIT);
        v2.withdrawRefundReserve(MERCHANT);
        assertEq(asset.balanceOf(beneficiary), 500e6);
        assertEq(v2.refundReserve(MERCHANT), 0);
    }
}

contract SettlementV2SurplusTest is V2ExitsBase {
    event SurplusRecovered(address indexed to, uint256 amount);

    function strayTransfer(uint256 amount) internal {
        address clumsy = makeAddr("clumsy");
        vm.prank(tokenOwner);
        asset.mint(clumsy, amount);
        vm.prank(clumsy);
        require(asset.transfer(address(v2), amount));
    }

    /// The audit proof (tokens sent directly): they now leave by a change scheduled a day ahead.
    function testTokensSentDirectlyLeaveByAScheduledChange() public {
        address treasury = makeAddr("treasury");
        strayTransfer(10e6);
        assertEq(v2.surplus(), 10e6);
        vm.prank(governor);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.recoverSurplus(treasury, 10e6);
        vm.prank(governor);
        bytes32 id = v2.scheduleSurplusRecovery(treasury, 10e6);
        (bytes32 waiting, uint64 readyAt) = v2.pendingChange(v2.RECOVER_SURPLUS(), abi.encode(treasury, 10e6));
        assertEq(waiting, id);
        assertEq(readyAt, start + DAY);
        vm.warp(start + DAY - 1);
        vm.prank(governor);
        vm.expectRevert(DelayedChanges.ChangeNotReady.selector);
        v2.recoverSurplus(treasury, 10e6);
        vm.warp(start + DAY);
        vm.prank(governor);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.recoverSurplus(stranger, 10e6); // the recipient is fixed when it is scheduled
        vm.expectEmit(address(v2));
        emit SurplusRecovered(treasury, 10e6);
        vm.prank(governor);
        v2.recoverSurplus(treasury, 10e6);
        assertEq(asset.balanceOf(treasury), 10e6);
        assertEq(asset.balanceOf(address(v2)), owed());
        assertEq(v2.surplus(), 0);
    }

    function testOwedMoneyIsNeverSurplus() public {
        address treasury = makeAddr("treasury");
        strayTransfer(10e6);
        vm.prank(governor);
        v2.scheduleSurplusRecovery(treasury, 10e6 + 1);
        vm.warp(start + DAY);
        vm.prank(governor);
        vm.expectRevert(SettlementV2.InsufficientFunds.selector);
        v2.recoverSurplus(treasury, 10e6 + 1);
        assertEq(v2.totalRefundReserve(), 500e6);
        assertEq(v2.totalEscrow(), 100e6);
        // With no stray tokens there is nothing to take at all.
        vm.prank(governor);
        v2.scheduleSurplusRecovery(treasury, 10e6);
        vm.warp(start + 2 * DAY);
        vm.prank(governor);
        v2.recoverSurplus(treasury, 10e6);
        vm.prank(governor);
        v2.scheduleSurplusRecovery(treasury, 1);
        vm.warp(start + 3 * DAY);
        vm.prank(governor);
        vm.expectRevert(SettlementV2.InsufficientFunds.selector);
        v2.recoverSurplus(treasury, 1);
    }

    function testOnlyTheGovernorSchedulesAndOnlyItCancels() public {
        strayTransfer(10e6);
        vm.prank(stranger);
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.scheduleSurplusRecovery(stranger, 10e6);
        vm.startPrank(governor);
        vm.expectRevert(SettlementV2.InvalidParameters.selector);
        v2.scheduleSurplusRecovery(address(0), 10e6);
        vm.expectRevert(SettlementV2.InvalidParameters.selector);
        v2.scheduleSurplusRecovery(address(v2), 10e6);
        vm.expectRevert(SettlementV2.InvalidParameters.selector);
        v2.scheduleSurplusRecovery(address(asset), 10e6);
        vm.expectRevert(SettlementV2.InvalidParameters.selector);
        v2.scheduleSurplusRecovery(stranger, 0);
        bytes32 id = v2.scheduleSurplusRecovery(stranger, 10e6);
        vm.stopPrank();
        // A merchant has no say: the change is about no merchant.
        bytes memory veto = sign(MERCHANT_KEY, v2.changeCancelDigest(id));
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.cancelChangeBySignature(id, veto);
        vm.prank(stranger);
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.cancelChange(id);
        vm.prank(governor);
        v2.cancelChange(id);
        vm.warp(start + DAY);
        vm.prank(governor);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.recoverSurplus(stranger, 10e6);
    }

    /// @dev Any mix of payments, refunds, reserve exits, stray transfers and recoveries: the contract holds what it
    /// owes plus the surplus, and the reserve total is the sum of the merchants' reserves.
    function testFuzzBalanceIsOwedPlusSurplus(uint8[16] calldata steps) public {
        bytes32 other = bytes32(uint256(0x4d33));
        address otherPayout = makeAddr("other payout");
        vm.prank(governor);
        v2.registerMerchant(other, vm.addr(NEXT_KEY), otherPayout, makeAddr("other refund signer"));
        fundReserve(other, 50e6);
        uint256 orders;
        for (uint256 i; i < steps.length; ++i) {
            uint256 step = steps[i] % 7;
            if (step == 0 && v2.escrowBalance(payer, 1) >= 5e6) pay(++orders, 5e6);
            if (step == 1 && orders > 0) {
                try this.refundOnce(bytes32(orders), i) {} catch {}
            }
            if (step == 2) {
                vm.prank(beneficiary);
                try v2.requestReserveWithdrawal(MERCHANT, 20e6) {} catch {}
            }
            if (step == 3) {
                try v2.withdrawRefundReserve(MERCHANT) {} catch {}
            }
            if (step == 4) strayTransfer(1e6);
            if (step == 5) {
                uint256 extra = v2.surplus();
                if (extra > 0) {
                    vm.prank(governor);
                    try v2.scheduleSurplusRecovery(beneficiary, extra) {} catch {}
                }
                vm.prank(governor);
                try v2.recoverSurplus(beneficiary, extra) {} catch {}
            }
            vm.warp(block.timestamp + (step == 6 ? WAIT : DAY));
            assertEq(asset.balanceOf(address(v2)), owed() + v2.surplus());
            assertEq(v2.totalRefundReserve(), v2.refundReserve(MERCHANT) + v2.refundReserve(other));
        }
    }

    function refundOnce(bytes32 orderId, uint256 id) external {
        refund(orderId, id + 1, 1e6);
    }
}
