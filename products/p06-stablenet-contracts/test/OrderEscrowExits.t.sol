// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";
import {OrderEscrow} from "../src/OrderEscrow.sol";
import {PaymentTypesV2 as Types} from "../src/PaymentTypesV2.sol";
import {DelayedChanges} from "../src/governance/DelayedChanges.sol";
import {TestUSDC3009} from "../src/test-token/TestUSDC3009.sol";
import {NativeCoinStandIn} from "./NativeCoinStandIn.sol";

/// @notice One dollar token (which can hold a transfer to an account that refuses), one order contract, one store,
/// one buyer. Every role is its own address.
abstract contract DollarEscrowBase is Test {
    uint256 internal constant MERCHANT_KEY = 0xA001;
    uint256 internal constant WALLET_KEY = 0xA002; // the board account
    uint256 internal constant PHONE_KEY = 0xA003;
    bytes32 internal constant MERCHANT = bytes32(uint256(50));
    uint256 internal constant PRICE = 6_500_000;
    uint256 internal constant DEPOSIT = 1_000_000_000;
    uint64 internal constant DAY = 24 hours;
    bytes32 internal constant RECEIVE_TYPEHASH = keccak256(
        "ReceiveWithAuthorization(address from,address to,uint256 value,uint256 validAfter,uint256 validBefore,bytes32 nonce)"
    );

    TestUSDC3009 internal token;
    OrderEscrow internal escrow;
    address internal governor = makeAddr("governor");
    address internal arbiter = makeAddr("arbiter");
    address internal store = makeAddr("store payout");
    address internal relay = makeAddr("relay");
    address internal attacker = makeAddr("attacker");
    address internal wallet;
    address internal phone;
    uint256 internal start = 1_800_000_000;

    event OrderReleased(
        bytes32 indexed merchantId,
        bytes32 indexed orderId,
        address beneficiary,
        uint256 amount,
        OrderEscrow.Payout reason
    );
    event OrderCancelled(
        bytes32 indexed merchantId, bytes32 indexed orderId, address payer, uint256 amount, OrderEscrow.Refund reason
    );
    event OrderCredited(bytes32 indexed merchantId, bytes32 indexed orderId, address account, uint256 amount);
    event ClaimableWithdrawn(address indexed account, address indexed to, uint256 amount);
    event SurplusRecovered(address indexed to, uint256 amount);

    function setUp() public virtual {
        vm.chainId(8283);
        vm.warp(start);
        wallet = vm.addr(WALLET_KEY);
        phone = vm.addr(PHONE_KEY);
        token = new TestUSDC3009(address(this));
        escrow = new OrderEscrow(address(token), governor, arbiter);
        vm.prank(governor);
        escrow.configureMerchant(MERCHANT, vm.addr(MERCHANT_KEY), store, 2 days, 7 days);
        token.setTrustedSender(address(escrow), true);
        token.mint(wallet, DEPOSIT);
    }

    function quoteFor(uint256 order) internal view returns (Types.MerchantQuote memory q) {
        q.quoteId = bytes32(order + 1000);
        q.tenantCommitment = bytes32(uint256(2));
        q.branchCommitment = bytes32(uint256(3));
        q.orderId = bytes32(order);
        q.merchantId = MERCHANT;
        q.claimCommitment = bytes32(uint256(4));
        q.intentCommitment = bytes32(uint256(5));
        q.payer = wallet;
        q.asset = address(token);
        q.beneficiary = store;
        q.amount = PRICE;
        q.nonce = order;
        q.merchantKeyVersion = 1;
        q.beneficiaryVersion = 1;
        q.payerGeneration = 1;
        q.issuedAt = uint64(vm.getBlockTimestamp());
        q.expiresAt = uint64(vm.getBlockTimestamp() + 120);
        q.mode = 1;
        q.payerRole = 1;
    }

    function sig(uint256 key, bytes32 digest) internal pure returns (bytes memory) {
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(key, digest);
        return abi.encodePacked(r, s, v);
    }

    function lockOrder(uint256 order) internal returns (bytes32) {
        Types.MerchantQuote memory q = quoteFor(order);
        bytes32 structHash = keccak256(
            abi.encode(
                RECEIVE_TYPEHASH, wallet, address(escrow), q.amount, uint256(0), q.expiresAt, escrow.lockNonce(q, phone)
            )
        );
        bytes memory w = sig(WALLET_KEY, keccak256(abi.encodePacked(hex"1901", token.DOMAIN_SEPARATOR(), structHash)));
        vm.prank(relay);
        escrow.lock(q, phone, sig(MERCHANT_KEY, escrow.quoteDigest(q)), w);
        return q.orderId;
    }

    function storeSig(bytes32 typehash, bytes32 order) internal view returns (bytes memory) {
        return sig(MERCHANT_KEY, escrow.actionDigest(typehash, MERCHANT, order));
    }

    function buyerSig(bytes32 typehash, bytes32 order) internal view returns (bytes memory) {
        return sig(PHONE_KEY, escrow.buyerDigest(typehash, MERCHANT, order));
    }

    function deliver(bytes32 order) internal {
        escrow.markDelivered(MERCHANT, order, storeSig(escrow.DELIVERY_TYPEHASH(), order));
    }

    function state(bytes32 order) internal view returns (OrderEscrow.State s) {
        (,,,,,,,, s) = escrow.orders(MERCHANT, order);
    }

    function assertBacked() internal view {
        assertEq(
            token.balanceOf(address(escrow)), escrow.totalHeld() + escrow.totalClaimable() + escrow.surplus(), "backing"
        );
    }
}

/// @notice Defect B: the store's two signatures named only the merchant and the order. They now name the order state.
contract OrderEscrowStoreSignatureTest is DollarEscrowBase {
    /// The audit proof: a cancel that never reached a block, used two days later on a delivered order.
    function testAnOldCancelNoLongerTakesBackADeliveredOrder() public {
        bytes32 order = lockOrder(1);
        bytes memory dropped = storeSig(escrow.CANCEL_TYPEHASH(), order);
        vm.warp(start + 10 minutes);
        deliver(order);
        vm.warp(start + 10 minutes + 2 days - 1);
        vm.prank(attacker);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.cancel(MERCHANT, order, dropped);
        vm.warp(start + 10 minutes + 2 days);
        escrow.claim(MERCHANT, order);
        assertEq(token.balanceOf(store), PRICE, "the store is paid for the goods it handed over");
        assertEq(token.balanceOf(wallet), DEPOSIT - PRICE);
    }

    /// The audit proof: the same old cancel overriding the dispute the arbiter was deciding.
    function testAnOldCancelNoLongerOverridesADispute() public {
        bytes32 order = lockOrder(1);
        bytes memory beforeDelivery = storeSig(escrow.CANCEL_TYPEHASH(), order);
        deliver(order);
        bytes memory beforeDispute = storeSig(escrow.CANCEL_TYPEHASH(), order);
        escrow.dispute(MERCHANT, order, buyerSig(escrow.DISPUTE_TYPEHASH(), order));
        vm.startPrank(attacker);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.cancel(MERCHANT, order, beforeDelivery);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.cancel(MERCHANT, order, beforeDispute);
        vm.stopPrank();
        vm.prank(arbiter);
        escrow.resolve(MERCHANT, order, true);
        assertEq(token.balanceOf(store), PRICE);
    }

    /// The store still cancels in every open state with a signature made in that state.
    function testTheStoreCancelsInEachOpenState() public {
        bytes32 locked = lockOrder(1);
        escrow.cancel(MERCHANT, locked, storeSig(escrow.CANCEL_TYPEHASH(), locked));
        bytes32 delivered = lockOrder(2);
        deliver(delivered);
        escrow.cancel(MERCHANT, delivered, storeSig(escrow.CANCEL_TYPEHASH(), delivered));
        bytes32 disputed = lockOrder(3);
        deliver(disputed);
        escrow.dispute(MERCHANT, disputed, buyerSig(escrow.DISPUTE_TYPEHASH(), disputed));
        escrow.cancel(MERCHANT, disputed, storeSig(escrow.CANCEL_TYPEHASH(), disputed));
        assertEq(token.balanceOf(wallet), DEPOSIT);
        assertBacked();
    }

    /// Signatures of the earlier form, without the state, are refused for both actions.
    function testOldFormatSignaturesAreRefused() public {
        bytes32 order = lockOrder(1);
        bytes32 oldDelivered = keccak256("OrderDelivered(bytes32 merchantId,bytes32 orderId)");
        bytes32 oldCancel = keccak256("OrderCancel(bytes32 merchantId,bytes32 orderId)");
        bytes memory mark = sig(
            MERCHANT_KEY, Types.digest(escrow.domainSeparator(), keccak256(abi.encode(oldDelivered, MERCHANT, order)))
        );
        bytes memory stop = sig(
            MERCHANT_KEY, Types.digest(escrow.domainSeparator(), keccak256(abi.encode(oldCancel, MERCHANT, order)))
        );
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.markDelivered(MERCHANT, order, mark);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.cancel(MERCHANT, order, stop);
        assertEq(uint8(state(order)), uint8(OrderEscrow.State.Locked));
    }

    /// A delivery mark signed for another state (here: as if disputed) is refused; the action names its type too.
    function testTheStateAndTheTypeMustMatch() public {
        bytes32 order = lockOrder(1);
        bytes memory wrongState = sig(
            MERCHANT_KEY,
            escrow.storeActionDigest(escrow.DELIVERY_TYPEHASH(), MERCHANT, order, OrderEscrow.State.Disputed)
        );
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.markDelivered(MERCHANT, order, wrongState);
        bytes memory swapped = storeSig(escrow.CANCEL_TYPEHASH(), order);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.markDelivered(MERCHANT, order, swapped);
        deliver(order);
    }

    function testTheDigestNamesTheCurrentState() public {
        bytes32 order = bytes32(uint256(1));
        bytes32 typehash = escrow.CANCEL_TYPEHASH();
        bytes32 asLocked = escrow.storeActionDigest(typehash, MERCHANT, order, OrderEscrow.State.Locked);
        assertEq(escrow.actionDigest(typehash, MERCHANT, order), asLocked, "an order not yet paid counts as Locked");
        lockOrder(1);
        assertEq(escrow.actionDigest(typehash, MERCHANT, order), asLocked);
        deliver(order);
        bytes32 asDelivered = escrow.storeActionDigest(typehash, MERCHANT, order, OrderEscrow.State.Delivered);
        assertEq(escrow.actionDigest(typehash, MERCHANT, order), asDelivered);
        assertTrue(asDelivered != asLocked);
        assertEq(
            asDelivered,
            Types.digest(
                escrow.domainSeparator(),
                keccak256(
                    abi.encode(
                        keccak256("OrderCancel(bytes32 merchantId,bytes32 orderId,uint8 state)"),
                        MERCHANT,
                        order,
                        uint8(2)
                    )
                )
            )
        );
    }

    /// Residual, recorded on purpose: a signature made before the order exists counts as made in the Locked state,
    /// so it works while the order is Locked, and never after.
    function testASignatureMadeBeforeTheOrderOnlyWorksWhileLocked() public {
        bytes32 future = bytes32(uint256(77));
        bytes memory early = storeSig(escrow.CANCEL_TYPEHASH(), future);
        bytes32 order = lockOrder(77);
        deliver(order);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.cancel(MERCHANT, order, early);
    }
}

/// @notice Defect C with the dollar token: an account that refuses transfers once the escrow is no longer trusted.
contract OrderEscrowRefusedPayoutTest is DollarEscrowBase {
    function refuse(address account) internal {
        vm.startPrank(account);
        token.setRefusalMode(true);
        token.setTrustOptOut(address(escrow), true);
        vm.stopPrank();
    }

    /// The existing call still waits (unchanged); closeOrCredit closes the order and credits the store.
    function testARefusedClaimIsCreditedAndNothingIsHeldInTheToken() public {
        bytes32 order = lockOrder(1);
        deliver(order);
        vm.warp(start + 2 days);
        refuse(store);
        vm.expectRevert(OrderEscrow.TokenBalanceMismatch.selector);
        escrow.claim(MERCHANT, order);
        uint256 heldBefore = token.nextHeldId();

        vm.expectEmit(address(escrow));
        emit OrderReleased(MERCHANT, order, store, PRICE, OrderEscrow.Payout.Claim);
        vm.expectEmit(address(escrow));
        emit OrderCredited(MERCHANT, order, store, PRICE);
        vm.prank(relay);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.claim, (MERCHANT, order)));
        assertEq(uint8(state(order)), uint8(OrderEscrow.State.Paid));
        assertEq(escrow.claimable(store), PRICE);
        assertEq(escrow.totalClaimable(), PRICE);
        assertEq(escrow.totalHeld(), 0);
        assertEq(token.nextHeldId(), heldBefore, "the refused transfer was undone, not held");
        assertEq(token.balanceOf(address(escrow)), PRICE);
        assertBacked();

        // The store sends its money to another address it names.
        address other = makeAddr("store's other account");
        vm.expectEmit(address(escrow));
        emit ClaimableWithdrawn(store, other, PRICE);
        vm.prank(store);
        escrow.withdrawClaimable(store, other, 0, "");
        assertEq(token.balanceOf(other), PRICE);
        assertEq(escrow.totalClaimable(), 0);
        assertBacked();
    }

    /// When the transfer works, closeOrCredit is exactly the direct call: paid, no credit.
    function testAWorkingTransferIsPaidAsBefore() public {
        bytes32 order = lockOrder(1);
        deliver(order);
        bytes memory receipt = buyerSig(escrow.RECEIPT_TYPEHASH(), order);
        vm.recordLogs();
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.release, (MERCHANT, order, receipt)));
        assertEq(vm.getRecordedLogs().length, 2, "OrderReleased and the token Transfer only");
        assertEq(token.balanceOf(store), PRICE);
        assertEq(escrow.claimable(store), 0);
        bytes32 next = lockOrder(2);
        bytes memory stop = storeSig(escrow.CANCEL_TYPEHASH(), next);
        bytes memory result = escrow.closeOrCredit(abi.encodeCall(OrderEscrow.cancel, (MERCHANT, next, stop)));
        assertEq(result.length, 0);
        assertEq(token.balanceOf(wallet), DEPOSIT - PRICE);
    }

    /// closeOrCredit keeps every check of the call it runs: state, signature, caller, time.
    function testTheCallKeepsItsChecks() public {
        bytes32 order = lockOrder(1);
        refuse(wallet);
        bytes memory forged = sig(0xBAD, escrow.actionDigest(escrow.CANCEL_TYPEHASH(), MERCHANT, order));
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.cancel, (MERCHANT, order, forged)));
        vm.expectRevert(OrderEscrow.InvalidTime.selector);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.refundUndelivered, (MERCHANT, order)));
        vm.expectRevert(OrderEscrow.InvalidState.selector);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.claim, (MERCHANT, order)));
        deliver(order);
        escrow.dispute(MERCHANT, order, buyerSig(escrow.DISPUTE_TYPEHASH(), order));
        vm.prank(attacker); // only the arbiter decides, also through closeOrCredit
        vm.expectRevert(OrderEscrow.Unauthorized.selector);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.resolve, (MERCHANT, order, false)));
        vm.prank(arbiter);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.resolve, (MERCHANT, order, false)));
        assertEq(escrow.claimable(wallet), PRICE);
        assertEq(uint8(state(order)), uint8(OrderEscrow.State.Refunded));
    }

    function testOnlyClosingCallsAreAccepted() public {
        bytes32 order = lockOrder(1);
        bytes[6] memory others = [
            abi.encodeCall(OrderEscrow.markDelivered, (MERCHANT, order, bytes(""))),
            abi.encodeCall(OrderEscrow.dispute, (MERCHANT, order, bytes(""))),
            abi.encodeCall(OrderEscrow.withdrawClaimable, (wallet, wallet, 0, bytes(""))),
            abi.encodeCall(OrderEscrow.closeOrCredit, (bytes(""))),
            abi.encodeCall(OrderEscrow.pushOut, (attacker, PRICE)),
            abi.encodeCall(OrderEscrow.setMerchantActive, (MERCHANT, false))
        ];
        for (uint256 i; i < others.length; ++i) {
            vm.expectRevert(OrderEscrow.InvalidParameters.selector);
            escrow.closeOrCredit(others[i]);
        }
        vm.expectRevert(OrderEscrow.InvalidParameters.selector);
        escrow.closeOrCredit(hex"aabbcc");
        vm.prank(attacker);
        vm.expectRevert(OrderEscrow.Unauthorized.selector);
        escrow.pushOut(attacker, PRICE);
        assertEq(escrow.totalHeld(), PRICE);
    }

    /// A transfer that fails without a reason (as running out of gas does) is not credited: the call reverts.
    function testAFailureWithoutAReasonIsNotCredited() public {
        bytes32 order = lockOrder(1);
        deliver(order);
        vm.warp(start + 2 days);
        vm.mockCallRevert(address(token), abi.encodeWithSelector(token.transfer.selector), "");
        vm.expectRevert(OrderEscrow.TokenTransferFailed.selector);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.claim, (MERCHANT, order)));
        vm.clearMockedCalls();
        assertEq(uint8(state(order)), uint8(OrderEscrow.State.Delivered));
        assertEq(escrow.totalClaimable(), 0);
    }

    function testABatchToARefusingStoreCreditsEachOrder() public {
        bytes32 a = lockOrder(1);
        bytes32 b = lockOrder(2);
        deliver(a);
        deliver(b);
        vm.warp(start + 2 days);
        refuse(store);
        bytes32[] memory list = new bytes32[](3);
        (list[0], list[1], list[2]) = (a, b, a);
        vm.expectEmit(address(escrow));
        emit OrderCredited(MERCHANT, a, store, PRICE);
        vm.expectEmit(address(escrow));
        emit OrderCredited(MERCHANT, b, store, PRICE);
        bytes memory result = escrow.closeOrCredit(abi.encodeCall(OrderEscrow.claimBatch, (MERCHANT, store, list)));
        assertEq(abi.decode(result, (uint256)), 2 * PRICE);
        assertEq(escrow.claimable(store), 2 * PRICE);
        assertEq(escrow.totalHeld(), 0);
        assertBacked();
    }

    function testWithdrawingCreditedMoney() public {
        bytes32 order = lockOrder(1);
        refuse(wallet);
        escrow.closeOrCredit(
            abi.encodeCall(OrderEscrow.cancel, (MERCHANT, order, storeSig(escrow.CANCEL_TYPEHASH(), order)))
        );
        assertEq(escrow.claimable(wallet), PRICE);
        address home = makeAddr("wallet's home account");

        vm.expectRevert(OrderEscrow.InvalidParameters.selector);
        escrow.withdrawClaimable(store, store, 0, "");
        vm.expectRevert(OrderEscrow.InvalidParameters.selector);
        escrow.withdrawClaimable(wallet, address(escrow), 0, "");
        vm.expectRevert(OrderEscrow.InvalidParameters.selector);
        escrow.withdrawClaimable(wallet, address(token), 0, "");
        vm.expectRevert(OrderEscrow.InvalidParameters.selector);
        escrow.withdrawClaimable(wallet, address(0), 0, "");
        // To itself anyone may send it, but the token still refuses: it waits.
        vm.prank(relay);
        vm.expectRevert(OrderEscrow.TokenBalanceMismatch.selector);
        escrow.withdrawClaimable(wallet, wallet, 0, "");
        // Elsewhere only with the account's signature.
        uint64 until = uint64(start + 10 minutes);
        bytes memory forged = sig(0xBAD, escrow.claimableWithdrawalDigest(wallet, attacker, until));
        vm.prank(attacker);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.withdrawClaimable(wallet, attacker, until, forged);
        bytes memory toHome = sig(WALLET_KEY, escrow.claimableWithdrawalDigest(wallet, home, until));
        vm.prank(relay);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.withdrawClaimable(wallet, attacker, until, toHome); // a signature names its destination
        vm.warp(until);
        vm.prank(relay);
        vm.expectRevert(OrderEscrow.InvalidTime.selector);
        escrow.withdrawClaimable(wallet, home, until, toHome);
        vm.warp(start);
        vm.prank(relay); // the board has no gas; the relay sends its signature
        escrow.withdrawClaimable(wallet, home, until, toHome);
        assertEq(token.balanceOf(home), PRICE);
        assertEq(escrow.claimableNonce(wallet), 1);

        // The same signature cannot move a later credit.
        bytes32 next = lockOrder(2);
        escrow.closeOrCredit(
            abi.encodeCall(OrderEscrow.cancel, (MERCHANT, next, storeSig(escrow.CANCEL_TYPEHASH(), next)))
        );
        vm.prank(relay);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.withdrawClaimable(wallet, home, until, toHome);
        // Once the account receives again, anyone sends the money to it.
        vm.prank(wallet);
        token.setRefusalMode(false);
        vm.prank(relay);
        escrow.withdrawClaimable(wallet, wallet, 0, "");
        assertEq(token.balanceOf(wallet), DEPOSIT - PRICE);
        assertBacked();
    }

    /// @dev Any mix of outcomes, direct or credited, with refusing accounts, withdrawals and stray transfers: the
    /// contract holds exactly the open orders, the credited money and the surplus.
    function testFuzzHeldIsOpenOrdersPlusCreditsPlusSurplus(uint8[16] calldata steps) public {
        uint256 orders;
        for (uint256 i; i < steps.length; ++i) {
            uint256 step = steps[i] % 10;
            if (step == 0) lockOrder(++orders);
            bytes32 order = bytes32(orders);
            if (step == 1 && orders > 0 && state(order) == OrderEscrow.State.Locked) deliver(order);
            if (step == 2 && orders > 0) {
                bytes memory stop = storeSig(escrow.CANCEL_TYPEHASH(), order);
                try escrow.closeOrCredit(abi.encodeCall(OrderEscrow.cancel, (MERCHANT, order, stop))) {} catch {}
            }
            if (step == 3 && orders > 0) {
                try escrow.closeOrCredit(abi.encodeCall(OrderEscrow.claim, (MERCHANT, order))) {} catch {}
            }
            if (step == 4) {
                vm.prank(i % 2 == 0 ? wallet : store);
                token.setRefusalMode(true);
            }
            if (step == 5) {
                vm.prank(i % 2 == 0 ? wallet : store);
                token.setRefusalMode(false);
            }
            if (step == 6) {
                address who = i % 2 == 0 ? wallet : store;
                vm.prank(who);
                token.setTrustOptOut(address(escrow), true);
            }
            if (step == 7) {
                try escrow.withdrawClaimable(wallet, wallet, 0, "") {} catch {}
                try escrow.withdrawClaimable(store, store, 0, "") {} catch {}
            }
            if (step == 8) {
                vm.prank(wallet);
                require(token.transfer(address(escrow), 1000));
            }
            if (step == 9) vm.warp(block.timestamp + 3 days);
            uint256 open;
            for (uint256 j = 1; j <= orders; ++j) {
                OrderEscrow.State s = state(bytes32(j));
                if (s == OrderEscrow.State.Locked || s == OrderEscrow.State.Delivered) open += PRICE;
            }
            assertEq(escrow.totalHeld(), open, "held is the open orders");
            assertEq(escrow.totalClaimable(), escrow.claimable(wallet) + escrow.claimable(store), "credits");
            assertBacked();
        }
    }
}

/// @notice Defect C with StableNet's coin, the audit proof BlockedAccountLocksMoney: every state it left without an
/// exit now closes through closeOrCredit, and the direct calls still wait as before.
contract OrderEscrowBlockedCoinTest is Test {
    uint256 internal constant MERCHANT_KEY = 0xA11CE;
    uint256 internal constant WALLET_KEY = 0xB0A2D;
    uint256 internal constant PHONE_KEY = 0xF0E;
    bytes32 internal constant MERCHANT = bytes32(uint256(7));
    bytes32 internal constant ORDER = bytes32(uint256(5));
    address internal constant STORE = address(0x1003);
    uint256 internal constant PRICE = 6_500 ether;
    string internal constant BLOCKED = "NativeCoinAdapter: account is blacklisted";
    NativeCoinStandIn internal constant COIN = NativeCoinStandIn(address(0x1000));
    OrderEscrow internal escrow;
    address internal arbiter = makeAddr("arbiter");
    address internal relay = makeAddr("relay");
    address internal wallet;
    address internal phone;
    uint256 internal start = 1_800_000_000;
    bytes internal sigDelivered;

    function setUp() public {
        vm.chainId(8283);
        vm.warp(start);
        vm.etch(address(COIN), type(NativeCoinStandIn).runtimeCode);
        escrow = new OrderEscrow(address(COIN), address(this), arbiter);
        wallet = vm.addr(WALLET_KEY);
        phone = vm.addr(PHONE_KEY);
        escrow.configureMerchant(MERCHANT, vm.addr(MERCHANT_KEY), STORE, 2 days, 7 days);
        COIN.mint(wallet, 10_000 ether);
        _lock();
        sigDelivered = _store(escrow.DELIVERY_TYPEHASH());
    }

    function testALockedOrderOfABlockedPayerClosesAfterTheDeliveryTime() public {
        COIN.setBlacklisted(wallet, true);
        vm.warp(start + 7 days);
        vm.expectRevert(bytes(BLOCKED));
        escrow.refundUndelivered(MERCHANT, ORDER); // unchanged: the direct call waits
        vm.prank(relay);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.refundUndelivered, (MERCHANT, ORDER)));
        assertEq(escrow.totalHeld(), 0);
        assertEq(escrow.claimable(wallet), PRICE);
        // While the account is blocked its money waits in the contract; a signed withdrawal goes elsewhere.
        vm.expectRevert(bytes(BLOCKED));
        escrow.withdrawClaimable(wallet, wallet, 0, "");
        address home = makeAddr("home");
        uint64 until = uint64(start + 8 days);
        bytes memory toHome = _sign(WALLET_KEY, escrow.claimableWithdrawalDigest(wallet, home, until));
        vm.prank(relay);
        escrow.withdrawClaimable(wallet, home, until, toHome);
        assertEq(COIN.balanceOf(home), PRICE);
        assertEq(COIN.balanceOf(address(escrow)), 0);
    }

    function testADisputedOrderOfABlockedPayerIsRefundedAsTheArbiterDecided() public {
        escrow.markDelivered(MERCHANT, ORDER, sigDelivered);
        escrow.dispute(MERCHANT, ORDER, _buyer(escrow.DISPUTE_TYPEHASH()));
        COIN.setBlacklisted(wallet, true);
        vm.prank(arbiter);
        vm.expectRevert(bytes(BLOCKED));
        escrow.resolve(MERCHANT, ORDER, false); // unchanged
        vm.prank(arbiter);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.resolve, (MERCHANT, ORDER, false)));
        assertEq(escrow.claimable(wallet), PRICE);
        assertEq(COIN.balanceOf(STORE), 0, "the decision stands: the store gets nothing");
    }

    function testAnExpiredDisputeOfABlockedPayerCloses() public {
        escrow.markDelivered(MERCHANT, ORDER, sigDelivered);
        escrow.dispute(MERCHANT, ORDER, _buyer(escrow.DISPUTE_TYPEHASH()));
        COIN.setBlacklisted(wallet, true);
        vm.warp(start + 14 days);
        vm.expectRevert(bytes(BLOCKED));
        escrow.refundExpiredDispute(MERCHANT, ORDER);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.refundExpiredDispute, (MERCHANT, ORDER)));
        assertEq(escrow.claimable(wallet), PRICE);
        COIN.setBlacklisted(wallet, false);
        escrow.withdrawClaimable(wallet, wallet, 0, "");
        assertEq(COIN.balanceOf(wallet), 10_000 ether);
    }

    function testBothAccountsBlockedStillClose() public {
        escrow.markDelivered(MERCHANT, ORDER, sigDelivered);
        COIN.setBlacklisted(wallet, true);
        COIN.setBlacklisted(STORE, true);
        vm.warp(start + 2 days);
        vm.expectRevert(bytes(BLOCKED));
        escrow.claim(MERCHANT, ORDER);
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.claim, (MERCHANT, ORDER)));
        assertEq(escrow.claimable(STORE), PRICE);
        assertEq(uint8(_state()), uint8(OrderEscrow.State.Paid));
    }

    /// The store's receipt-signed payout to a blocked store closes as well.
    function testAReceiptToABlockedStoreIsCredited() public {
        escrow.markDelivered(MERCHANT, ORDER, sigDelivered);
        COIN.setBlacklisted(STORE, true);
        bytes memory receipt = _buyer(escrow.RECEIPT_TYPEHASH());
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.release, (MERCHANT, ORDER, receipt)));
        assertEq(escrow.claimable(STORE), PRICE);
    }

    /// A blocked order contract: orders still close, and the money leaves once the contract is free again.
    function testABlockedOrderContractClosesOrdersAndPaysLater() public {
        COIN.setBlacklisted(address(escrow), true);
        bytes memory stop = _store(escrow.CANCEL_TYPEHASH());
        escrow.closeOrCredit(abi.encodeCall(OrderEscrow.cancel, (MERCHANT, ORDER, stop)));
        assertEq(escrow.claimable(wallet), PRICE);
        vm.expectRevert(bytes(BLOCKED));
        escrow.withdrawClaimable(wallet, wallet, 0, "");
        COIN.setBlacklisted(address(escrow), false);
        escrow.withdrawClaimable(wallet, wallet, 0, "");
        assertEq(COIN.balanceOf(wallet), 10_000 ether);
    }

    function _state() private view returns (OrderEscrow.State s) {
        (,,,,,,,, s) = escrow.orders(MERCHANT, ORDER);
    }

    function _lock() private {
        Types.MerchantQuote memory q = Types.MerchantQuote({
            quoteId: bytes32(uint256(2)),
            tenantCommitment: bytes32(uint256(3)),
            branchCommitment: bytes32(uint256(4)),
            orderId: ORDER,
            merchantId: MERCHANT,
            claimCommitment: bytes32(uint256(8)),
            intentCommitment: bytes32(uint256(9)),
            payer: wallet,
            asset: address(COIN),
            beneficiary: STORE,
            amount: PRICE,
            nonce: 11,
            merchantKeyVersion: 1,
            beneficiaryVersion: 1,
            payerGeneration: 1,
            issuedAt: uint64(start),
            expiresAt: uint64(start + 120),
            mode: 1,
            payerRole: 1
        });
        bytes32 content = keccak256(
            abi.encode(
                COIN.RECEIVE_WITH_AUTHORIZATION_TYPEHASH(),
                wallet,
                address(escrow),
                q.amount,
                uint256(0),
                uint256(q.expiresAt),
                escrow.lockNonce(q, phone)
            )
        );
        bytes memory payer = _sign(WALLET_KEY, keccak256(abi.encodePacked(hex"1901", COIN.DOMAIN_SEPARATOR(), content)));
        escrow.lock(q, phone, _sign(MERCHANT_KEY, escrow.quoteDigest(q)), payer);
    }

    function _store(bytes32 typehash) private view returns (bytes memory) {
        return _sign(MERCHANT_KEY, escrow.actionDigest(typehash, MERCHANT, ORDER));
    }

    function _buyer(bytes32 typehash) private view returns (bytes memory) {
        return _sign(PHONE_KEY, escrow.buyerDigest(typehash, MERCHANT, ORDER));
    }

    function _sign(uint256 key, bytes32 digest) private pure returns (bytes memory) {
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(key, digest);
        return abi.encodePacked(r, s, v);
    }
}

/// @notice Tokens that reach the order contract outside `lock` (the audit proof StrayTokens) leave by a change the
/// governor schedules a day ahead; open orders and credited money are never touched.
contract OrderEscrowSurplusTest is DollarEscrowBase {
    function testAPlainTransferLeavesByAScheduledChange() public {
        address treasury = makeAddr("treasury");
        bytes32 order = lockOrder(1);
        vm.prank(wallet);
        require(token.transfer(address(escrow), 1_000_000));
        assertEq(escrow.surplus(), 1_000_000);
        vm.prank(attacker);
        vm.expectRevert(OrderEscrow.Unauthorized.selector);
        escrow.scheduleSurplusRecovery(attacker, 1_000_000);
        vm.prank(governor);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        escrow.recoverSurplus(treasury, 1_000_000);
        vm.prank(governor);
        escrow.scheduleSurplusRecovery(treasury, 1_000_001);
        vm.prank(governor);
        bytes32 id = escrow.scheduleSurplusRecovery(treasury, 1_000_000);
        vm.warp(start + DAY - 1);
        vm.prank(governor);
        vm.expectRevert(DelayedChanges.ChangeNotReady.selector);
        escrow.recoverSurplus(treasury, 1_000_000);
        vm.warp(start + DAY);
        vm.prank(governor);
        vm.expectRevert(OrderEscrow.InvalidParameters.selector); // more than the surplus: the order's money stays
        escrow.recoverSurplus(treasury, 1_000_001);
        vm.expectEmit(address(escrow));
        emit SurplusRecovered(treasury, 1_000_000);
        vm.prank(governor);
        escrow.recoverSurplus(treasury, 1_000_000);
        assertEq(token.balanceOf(treasury), 1_000_000);
        assertEq(token.balanceOf(address(escrow)), PRICE);
        assertEq(uint8(state(order)), uint8(OrderEscrow.State.Locked));
        (bytes32 gone,) = escrow.pendingChange(escrow.RECOVER_SURPLUS(), abi.encode(treasury, 1_000_000));
        assertEq(gone, 0);
        assertTrue(id != 0);
    }

    function testCreditedMoneyIsNotSurplusAndTheGovernorCancels() public {
        bytes32 order = lockOrder(1);
        vm.startPrank(wallet);
        token.setRefusalMode(true);
        token.setTrustOptOut(address(escrow), true);
        vm.stopPrank();
        escrow.closeOrCredit(
            abi.encodeCall(OrderEscrow.cancel, (MERCHANT, order, storeSig(escrow.CANCEL_TYPEHASH(), order)))
        );
        assertEq(escrow.surplus(), 0);
        vm.startPrank(governor);
        vm.expectRevert(OrderEscrow.InvalidParameters.selector);
        escrow.scheduleSurplusRecovery(address(escrow), 1);
        vm.expectRevert(OrderEscrow.InvalidParameters.selector);
        escrow.scheduleSurplusRecovery(governor, 0);
        bytes32 id = escrow.scheduleSurplusRecovery(governor, PRICE);
        vm.stopPrank();
        bytes memory veto = sig(MERCHANT_KEY, escrow.changeCancelDigest(id));
        vm.expectRevert(OrderEscrow.Unauthorized.selector); // about no merchant
        escrow.cancelChangeBySignature(id, veto);
        vm.warp(start + DAY);
        vm.prank(governor);
        vm.expectRevert(OrderEscrow.InvalidParameters.selector);
        escrow.recoverSurplus(governor, PRICE);
        vm.prank(governor);
        escrow.cancelChange(id);
        assertEq(escrow.claimable(wallet), PRICE);
        assertBacked();
    }
}
