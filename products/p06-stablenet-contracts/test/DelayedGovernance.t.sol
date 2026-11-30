// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";
import {DelayedChanges} from "../src/governance/DelayedChanges.sol";
import {GasSponsor} from "../src/GasSponsor.sol";
import {OrderEscrow} from "../src/OrderEscrow.sol";
import {PaymentTypesV2 as Types} from "../src/PaymentTypesV2.sol";
import {SettlementV2} from "../src/SettlementV2.sol";
import {TestUSDC} from "../src/test-token/TestUSDC.sol";
import {TestUSDC3009} from "../src/test-token/TestUSDC3009.sol";

/// Signing helpers shared by the three suites.
abstract contract GovernanceBase is Test {
    uint256 internal constant DAY = 24 hours;
    uint256 internal constant WINDOW = 3 days;
    uint256 internal start = 1_800_000_000;

    function sign(uint256 key, bytes32 digest) internal pure returns (bytes memory) {
        (uint8 v, bytes32 r, bytes32 s) = vm.sign(key, digest);
        return abi.encodePacked(r, s, v);
    }
}

contract SettlementV2GovernanceTest is GovernanceBase {
    uint256 internal constant MERCHANT_KEY = 301;
    uint256 internal constant PAYER_KEY = 302;
    uint256 internal constant REFUND_KEY = 303;
    uint256 internal constant ATTACKER_KEY = 304;
    uint256 internal constant ATTACKER_REFUND_KEY = 305;
    uint256 internal constant OTHER_MERCHANT_KEY = 306;
    bytes32 internal constant MERCHANT = bytes32(uint256(70));
    bytes32 internal constant OTHER = bytes32(uint256(71));

    TestUSDC internal asset;
    SettlementV2 internal v2;
    address internal multisig = makeAddr("governor multisig");
    address internal beneficiary = makeAddr("store beneficiary");
    address internal thief = makeAddr("thief beneficiary");

    function setUp() public {
        vm.chainId(8283);
        vm.warp(start);
        asset = new TestUSDC(address(this));
        v2 = new SettlementV2(address(asset), multisig, false);
        vm.startPrank(multisig);
        v2.registerMerchant(MERCHANT, vm.addr(MERCHANT_KEY), beneficiary, vm.addr(REFUND_KEY));
        v2.registerMerchant(OTHER, vm.addr(OTHER_MERCHANT_KEY), beneficiary, vm.addr(REFUND_KEY));
        vm.stopPrank();
        asset.mint(address(this), 1_000);
        asset.approve(address(v2), 1_000);
        v2.fundRefundReserve(MERCHANT, 500);
    }

    function _scheduleRotation(address signer, address payout) internal returns (bytes32 id) {
        vm.prank(multisig);
        id = v2.scheduleMerchantRotation(MERCHANT, signer, payout);
    }

    function _rotate(address signer, address payout) internal {
        vm.prank(multisig);
        v2.rotateMerchant(MERCHANT, signer, payout, new bytes32[](0));
    }

    function _merchantCancel(uint256 key, bytes32 id) internal {
        v2.cancelChangeBySignature(id, sign(key, v2.changeCancelDigest(id)));
    }

    function testTheGovernorAloneCannotRotateAMerchantInOneBlock() public {
        vm.startPrank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateMerchant(MERCHANT, vm.addr(ATTACKER_KEY), thief, new bytes32[](0));
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateRefundSigner(MERCHANT, vm.addr(ATTACKER_REFUND_KEY));
        vm.stopPrank();
        (uint64 keyVersion,, uint64 refundVersion, address refundSigner,) = v2.merchants(MERCHANT);
        assertEq(keyVersion, 1);
        assertEq(refundVersion, 1);
        assertEq(refundSigner, vm.addr(REFUND_KEY));
    }

    function testARotationWaitsExactlyADayAndLapsesAfterThreeMore() public {
        _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        vm.warp(start + DAY - 1);
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotReady.selector);
        v2.rotateMerchant(MERCHANT, vm.addr(ATTACKER_KEY), thief, new bytes32[](0));
        vm.warp(start + DAY + WINDOW + 1);
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeLapsed.selector);
        v2.rotateMerchant(MERCHANT, vm.addr(ATTACKER_KEY), thief, new bytes32[](0));
        // A lapsed change can be scheduled again, and is then applied on the last second of its window.
        uint256 again = block.timestamp;
        _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        vm.warp(again + DAY + WINDOW);
        _rotate(vm.addr(ATTACKER_KEY), thief);
        (uint64 keyVersion, uint64 beneficiaryVersion,,,) = v2.merchants(MERCHANT);
        assertEq(keyVersion, 2);
        assertEq(beneficiaryVersion, 2);
    }

    function testARotationIsAppliedOnTheFirstReadySecondAndOnlyAsScheduled() public {
        _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        vm.warp(start + DAY);
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateMerchant(MERCHANT, vm.addr(ATTACKER_KEY), makeAddr("another payout"), new bytes32[](0));
        _rotate(vm.addr(ATTACKER_KEY), thief);
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateMerchant(MERCHANT, vm.addr(MERCHANT_KEY), beneficiary, new bytes32[](0));
    }

    function testOneKeyWaitsOnceAtATime() public {
        _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeWaiting.selector);
        v2.scheduleMerchantRotation(MERCHANT, vm.addr(ATTACKER_KEY), thief);
    }

    function testTheMerchantSignerCancelsByASignatureAnyoneSends() public {
        bytes32 id = _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        vm.prank(makeAddr("anyone"));
        _merchantCancel(MERCHANT_KEY, id);
        vm.warp(start + DAY);
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateMerchant(MERCHANT, vm.addr(ATTACKER_KEY), thief, new bytes32[](0));
    }

    function testARefundSignerRotationIsCancelledByTheMerchantNotByTheRefundSigner() public {
        vm.prank(multisig);
        bytes32 id = v2.scheduleRefundSignerRotation(MERCHANT, vm.addr(ATTACKER_REFUND_KEY));
        bytes memory refundSignerCancel = sign(REFUND_KEY, v2.changeCancelDigest(id));
        vm.expectRevert(SettlementV2.InvalidSignature.selector);
        v2.cancelChangeBySignature(id, refundSignerCancel);
        _merchantCancel(MERCHANT_KEY, id);
    }

    function testOnlyTheSeatsThatMayCancelDo() public {
        bytes32 id = _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        // Another merchant's signer, a stranger, and a direct call by anyone but the governor.
        bytes memory other = sign(OTHER_MERCHANT_KEY, v2.changeCancelDigest(id));
        vm.expectRevert(SettlementV2.InvalidSignature.selector);
        v2.cancelChangeBySignature(id, other);
        vm.prank(vm.addr(MERCHANT_KEY));
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.cancelChange(id);
        // The governor cancels its own; nothing is left for the merchant to cancel.
        bytes memory merchant = sign(MERCHANT_KEY, v2.changeCancelDigest(id));
        vm.prank(multisig);
        v2.cancelChange(id);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.cancelChangeBySignature(id, merchant);
    }

    function testACancelSignatureStopsOnlyTheSchedulingItWasMadeFor() public {
        bytes32 first = _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        bytes memory cancelFirst = sign(MERCHANT_KEY, v2.changeCancelDigest(first));
        v2.cancelChangeBySignature(first, cancelFirst);
        bytes32 second = _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        assertTrue(first != second);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.cancelChangeBySignature(first, cancelFirst);
        vm.warp(start + DAY);
        _rotate(vm.addr(ATTACKER_KEY), thief);
    }

    function testRevokingTheKeyDoesNotTakeTheMerchantsSayAway() public {
        vm.prank(multisig);
        v2.revokeMerchantKey(MERCHANT, 1);
        bytes32 id = _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        _merchantCancel(MERCHANT_KEY, id);
        (bytes32 waiting,) = v2.pendingChange(v2.ROTATE_MERCHANT(), abi.encode(MERCHANT, vm.addr(ATTACKER_KEY), thief));
        assertEq(waiting, bytes32(0));
    }

    function testAGovernorChangeHasNoMerchantSeat() public {
        vm.prank(multisig);
        bytes32 id = v2.nominateGovernor(makeAddr("next multisig"));
        bytes memory merchant = sign(MERCHANT_KEY, v2.changeCancelDigest(id));
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.cancelChangeBySignature(id, merchant);
    }

    function testTheGovernorSeatMovesInTwoSteps() public {
        address next = makeAddr("next multisig");
        vm.prank(multisig);
        v2.nominateGovernor(next);
        assertEq(v2.pendingGovernor(), next);
        vm.prank(next);
        vm.expectRevert(DelayedChanges.ChangeNotReady.selector);
        v2.acceptGovernor();
        vm.warp(start + DAY);
        vm.prank(makeAddr("typo"));
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.acceptGovernor();
        vm.prank(next);
        v2.acceptGovernor();
        assertEq(v2.governor(), next);
        assertEq(v2.pendingGovernor(), address(0));
        vm.prank(multisig);
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.setMerchantActive(MERCHANT, false);
        vm.prank(next);
        v2.setMerchantActive(MERCHANT, false);
    }

    function testANominationIsCancelledReplacedAndLapses() public {
        address first = makeAddr("first nominee");
        address second = makeAddr("second nominee");
        vm.startPrank(multisig);
        bytes32 id = v2.nominateGovernor(first);
        v2.cancelChange(id);
        assertEq(v2.pendingGovernor(), address(0));
        v2.nominateGovernor(first);
        v2.nominateGovernor(second); // replaces the first
        vm.stopPrank();
        vm.warp(start + DAY);
        vm.prank(first);
        vm.expectRevert(SettlementV2.Unauthorized.selector);
        v2.acceptGovernor();
        vm.warp(start + DAY + WINDOW + 1);
        vm.prank(second);
        vm.expectRevert(DelayedChanges.ChangeLapsed.selector);
        v2.acceptGovernor();
        assertEq(v2.governor(), multisig);
    }

    function testImmediateSettingsStayImmediate() public {
        address payer = vm.addr(PAYER_KEY);
        vm.startPrank(multisig);
        v2.registerMerchant(bytes32(uint256(72)), vm.addr(ATTACKER_KEY), thief, vm.addr(ATTACKER_REFUND_KEY));
        v2.registerPayer(payer, 1, v2.RENTER(), makeAddr("withdrawal"));
        v2.deactivatePayer(payer);
        v2.setMerchantActive(MERCHANT, false);
        v2.setMerchantActive(MERCHANT, true);
        v2.revokeMerchantKey(MERCHANT, 1);
        vm.stopPrank();
        (,,,, bool active) = v2.merchants(MERCHANT);
        assertTrue(active);
    }

    /// The audit's one-block drain: rotate the merchant to itself, rotate the refund signer, pay itself and refund
    /// from the victim's reserve. Now both rotations wait a day, and the merchant's signer stops them.
    function testTheRefundReserveDrainIsRefusedAndStoppable() public {
        vm.startPrank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateMerchant(MERCHANT, vm.addr(ATTACKER_KEY), thief, new bytes32[](0));
        bytes32 rotation = v2.scheduleMerchantRotation(MERCHANT, vm.addr(ATTACKER_KEY), thief);
        bytes32 refund = v2.scheduleRefundSignerRotation(MERCHANT, vm.addr(ATTACKER_REFUND_KEY));
        vm.stopPrank();
        _merchantCancel(MERCHANT_KEY, rotation);
        _merchantCancel(MERCHANT_KEY, refund);
        vm.warp(start + DAY);
        vm.startPrank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateMerchant(MERCHANT, vm.addr(ATTACKER_KEY), thief, new bytes32[](0));
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        v2.rotateRefundSigner(MERCHANT, vm.addr(ATTACKER_REFUND_KEY));
        vm.stopPrank();
        assertEq(v2.refundReserve(MERCHANT), 500);
    }

    function testAnAppliedRefundSignerRotationIsAnnounced() public {
        vm.prank(multisig);
        v2.scheduleRefundSignerRotation(MERCHANT, vm.addr(ATTACKER_REFUND_KEY));
        vm.warp(start + DAY);
        vm.expectEmit(address(v2));
        emit SettlementV2.RefundSignerChanged(MERCHANT, vm.addr(ATTACKER_REFUND_KEY), 2);
        vm.prank(multisig);
        v2.rotateRefundSigner(MERCHANT, vm.addr(ATTACKER_REFUND_KEY));
    }

    function testAScheduledChangeIsAnnouncedWithItsMerchant() public {
        bytes memory arguments = abi.encode(MERCHANT, vm.addr(ATTACKER_KEY), thief);
        bytes32 key = keccak256(abi.encode(v2.ROTATE_MERCHANT(), arguments));
        bytes32 id = keccak256(abi.encode(key, uint64(1)));
        vm.expectEmit(address(v2));
        emit SettlementV2.ChangeScheduled(
            id, v2.ROTATE_MERCHANT(), MERCHANT, arguments, uint64(start + DAY), uint64(start + DAY + WINDOW)
        );
        _scheduleRotation(vm.addr(ATTACKER_KEY), thief);
        (bytes32 waiting, uint64 readyAt) = v2.pendingChange(v2.ROTATE_MERCHANT(), arguments);
        assertEq(waiting, id);
        assertEq(readyAt, start + DAY);
    }
}

contract OrderEscrowGovernanceTest is GovernanceBase {
    uint256 internal constant MERCHANT_KEY = 401;
    uint256 internal constant WALLET_KEY = 402;
    uint256 internal constant PHONE_KEY = 403;
    uint256 internal constant NEXT_KEY = 404;
    bytes32 internal constant MERCHANT = bytes32(uint256(80));
    uint256 internal constant PRICE = 1_000_000;

    TestUSDC3009 internal token;
    OrderEscrow internal escrow;
    address internal multisig = makeAddr("escrow governor");
    address internal arbiter = makeAddr("arbiter");
    address internal store = makeAddr("store payout");
    address internal wallet;
    address internal phone;

    function setUp() public {
        vm.chainId(8283);
        vm.warp(start);
        wallet = vm.addr(WALLET_KEY);
        phone = vm.addr(PHONE_KEY);
        token = new TestUSDC3009(address(this));
        escrow = new OrderEscrow(address(token), multisig, arbiter);
        vm.prank(multisig);
        escrow.configureMerchant(MERCHANT, vm.addr(MERCHANT_KEY), store, 2 days, 7 days);
        token.mint(wallet, 100 * PRICE);
    }

    function _quote(uint256 order, uint64 keyVersion) internal view returns (Types.MerchantQuote memory q) {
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
        q.merchantKeyVersion = keyVersion;
        q.beneficiaryVersion = 1;
        q.payerGeneration = 1;
        q.issuedAt = uint64(vm.getBlockTimestamp());
        q.expiresAt = uint64(vm.getBlockTimestamp() + 120);
        q.mode = 1;
        q.payerRole = 1;
    }

    function _lock(uint256 order, uint256 merchantKey, uint64 keyVersion) internal returns (bytes32) {
        Types.MerchantQuote memory q = _quote(order, keyVersion);
        bytes32 structHash = keccak256(
            abi.encode(
                token.RECEIVE_WITH_AUTHORIZATION_TYPEHASH(),
                q.payer,
                address(escrow),
                q.amount,
                uint256(0),
                uint256(q.expiresAt),
                escrow.lockNonce(q, phone)
            )
        );
        bytes memory w = sign(WALLET_KEY, keccak256(abi.encodePacked(hex"1901", token.DOMAIN_SEPARATOR(), structHash)));
        escrow.lock(q, phone, sign(merchantKey, escrow.quoteDigest(q)), w);
        return q.orderId;
    }

    function _action(uint256 key, bytes32 typehash, bytes32 order) internal view returns (bytes memory) {
        return sign(key, escrow.actionDigest(typehash, MERCHANT, order));
    }

    function _scheduleNextKey() internal returns (bytes32 id) {
        vm.prank(multisig);
        id = escrow.scheduleMerchantConfiguration(MERCHANT, vm.addr(NEXT_KEY), store, 2 days, 7 days);
    }

    function testAnExistingMerchantChangesOnlyAfterADay() public {
        vm.startPrank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        escrow.configureMerchant(MERCHANT, vm.addr(NEXT_KEY), store, 2 days, 7 days);
        vm.expectRevert(OrderEscrow.InvalidMerchant.selector);
        escrow.scheduleMerchantConfiguration(bytes32(uint256(81)), vm.addr(NEXT_KEY), store, 2 days, 7 days);
        vm.stopPrank();
        _scheduleNextKey();
        vm.warp(start + DAY - 1);
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotReady.selector);
        escrow.configureMerchant(MERCHANT, vm.addr(NEXT_KEY), store, 2 days, 7 days);
        vm.warp(start + DAY);
        vm.prank(multisig);
        escrow.configureMerchant(MERCHANT, vm.addr(NEXT_KEY), store, 2 days, 7 days);
        (address signer,, uint64 keyVersion,,,,) = escrow.merchants(MERCHANT);
        assertEq(signer, vm.addr(NEXT_KEY));
        assertEq(keyVersion, 2);
    }

    function testANewMerchantIsConfiguredAtOnce() public {
        vm.prank(multisig);
        escrow.configureMerchant(bytes32(uint256(81)), vm.addr(NEXT_KEY), store, 2 days, 7 days);
        (address signer,,,,,, bool active) = escrow.merchants(bytes32(uint256(81)));
        assertEq(signer, vm.addr(NEXT_KEY));
        assertTrue(active);
    }

    function testTheMerchantSignerStopsAChangeOfItsMerchant() public {
        bytes32 id = _scheduleNextKey();
        bytes memory stranger = sign(NEXT_KEY, escrow.changeCancelDigest(id));
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.cancelChangeBySignature(id, stranger);
        escrow.cancelChangeBySignature(id, sign(MERCHANT_KEY, escrow.changeCancelDigest(id)));
        vm.warp(start + DAY);
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        escrow.configureMerchant(MERCHANT, vm.addr(NEXT_KEY), store, 2 days, 7 days);
    }

    function testOpenOrdersKeepTheKeyTheyWerePaidUnder() public {
        bytes32 open = _lock(1, MERCHANT_KEY, 1);
        _scheduleNextKey();
        vm.warp(start + DAY);
        vm.prank(multisig);
        escrow.configureMerchant(MERCHANT, vm.addr(NEXT_KEY), store, 2 days, 7 days);
        bytes32 later = _lock(2, NEXT_KEY, 2);
        assertEq(escrow.orderSigner(MERCHANT, open), vm.addr(MERCHANT_KEY));
        assertEq(escrow.orderSigner(MERCHANT, later), vm.addr(NEXT_KEY));
        bytes memory newOnOld = _action(NEXT_KEY, escrow.CANCEL_TYPEHASH(), open);
        bytes memory oldOnNew = _action(MERCHANT_KEY, escrow.CANCEL_TYPEHASH(), later);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.cancel(MERCHANT, open, newOnOld);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.cancel(MERCHANT, later, oldOnNew);
        escrow.cancel(MERCHANT, open, _action(MERCHANT_KEY, escrow.CANCEL_TYPEHASH(), open));
        escrow.markDelivered(MERCHANT, later, _action(NEXT_KEY, escrow.DELIVERY_TYPEHASH(), later));
    }

    /// The audit's key swap and arbiter swap: both wait a day now, and the swapped key never reaches open orders.
    function testTheGovernorCannotTakeOverOpenOrdersOrDisputes() public {
        address attacker = makeAddr("attacker");
        bytes32 order = _lock(1, MERCHANT_KEY, 1);
        vm.startPrank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        escrow.configureMerchant(MERCHANT, vm.addr(NEXT_KEY), store, 2 days, 7 days);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        escrow.setArbiter(attacker);
        escrow.scheduleArbiter(attacker);
        vm.stopPrank();
        vm.warp(start + DAY - 1);
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotReady.selector);
        escrow.setArbiter(attacker);
        // Even a key swap the merchant let pass leaves the open order with the store's own key.
        _scheduleNextKey();
        vm.warp(start + 2 * DAY);
        vm.prank(multisig);
        escrow.configureMerchant(MERCHANT, vm.addr(NEXT_KEY), store, 2 days, 7 days);
        bytes memory swapped = _action(NEXT_KEY, escrow.CANCEL_TYPEHASH(), order);
        vm.expectRevert(OrderEscrow.InvalidSignature.selector);
        escrow.cancel(MERCHANT, order, swapped);
    }

    function testTheArbiterCannotStopItsOwnReplacement() public {
        vm.prank(multisig);
        bytes32 id = escrow.scheduleArbiter(makeAddr("next arbiter"));
        vm.prank(arbiter);
        vm.expectRevert(OrderEscrow.Unauthorized.selector);
        escrow.cancelChange(id);
        bytes memory merchant = sign(MERCHANT_KEY, escrow.changeCancelDigest(id));
        vm.expectRevert(OrderEscrow.Unauthorized.selector);
        escrow.cancelChangeBySignature(id, merchant);
        vm.warp(start + DAY);
        vm.prank(multisig);
        escrow.setArbiter(makeAddr("next arbiter"));
        assertEq(escrow.arbiter(), makeAddr("next arbiter"));
    }

    function testTheGovernorSeatMovesInTwoSteps() public {
        address next = makeAddr("next governor");
        vm.prank(multisig);
        escrow.nominateGovernor(next);
        vm.prank(next);
        vm.expectRevert(DelayedChanges.ChangeNotReady.selector);
        escrow.acceptGovernor();
        vm.warp(start + DAY);
        vm.prank(next);
        escrow.acceptGovernor();
        assertEq(escrow.governor(), next);
        vm.prank(multisig);
        vm.expectRevert(OrderEscrow.Unauthorized.selector);
        escrow.setMerchantActive(MERCHANT, false);
    }

    function testStoppingAMerchantStaysImmediate() public {
        vm.prank(multisig);
        escrow.setMerchantActive(MERCHANT, false);
        (,,,,,, bool active) = escrow.merchants(MERCHANT);
        assertFalse(active);
    }
}

contract SponsorTarget {
    uint256 public calls;

    function ping() external {
        calls += 1;
    }
}

contract GasSponsorGovernanceTest is GovernanceBase {
    GasSponsor internal sponsor;
    SponsorTarget internal target;
    address internal deployer = makeAddr("deployer");
    address internal multisig = makeAddr("sponsor owner");
    address internal relay = makeAddr("relay");

    function setUp() public {
        vm.chainId(8283);
        vm.warp(start);
        target = new SponsorTarget();
        sponsor = new GasSponsor(deployer);
    }

    function _one() internal pure returns (bytes4[] memory list) {
        list = new bytes4[](1);
        list[0] = SponsorTarget.ping.selector;
    }

    function testDuringSetupTheListsAndTheHandOverAreImmediate() public {
        assertTrue(sponsor.setupOpen());
        vm.startPrank(deployer);
        sponsor.setRelay(relay, true);
        sponsor.setActions(address(target), _one(), GasSponsor.Kind.SIGNED);
        sponsor.nominateOwner(multisig);
        sponsor.endSetup();
        vm.expectRevert(GasSponsor.InvalidParameters.selector);
        sponsor.endSetup();
        vm.stopPrank();
        assertFalse(sponsor.setupOpen());
        vm.prank(multisig);
        sponsor.acceptOwnership();
        assertEq(sponsor.owner(), multisig);
        assertTrue(sponsor.relays(relay));
    }

    function testTheFirstSponsoredCallEndsTheSetup() public {
        vm.startPrank(deployer);
        sponsor.setRelay(relay, true);
        sponsor.setActions(address(target), _one(), GasSponsor.Kind.SIGNED);
        vm.stopPrank();
        vm.prank(relay);
        sponsor.sponsor(address(target), abi.encodeCall(SponsorTarget.ping, ()));
        assertFalse(sponsor.setupOpen());
        vm.prank(deployer);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        sponsor.setRelay(makeAddr("second relay"), true);
    }

    function testAfterSetupWideningWaitsADayAndNarrowingDoesNot() public {
        address second = makeAddr("second relay");
        vm.startPrank(deployer);
        sponsor.setRelay(relay, true);
        sponsor.endSetup();
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        sponsor.setActions(address(target), _one(), GasSponsor.Kind.USER);
        sponsor.scheduleRelay(second);
        sponsor.scheduleActions(address(target), _one(), GasSponsor.Kind.USER);
        vm.expectRevert(DelayedChanges.ChangeNotReady.selector);
        sponsor.setRelay(second, true);
        vm.warp(start + DAY);
        sponsor.setRelay(second, true);
        sponsor.setActions(address(target), _one(), GasSponsor.Kind.USER);
        // Removing waits for nothing.
        sponsor.setRelay(second, false);
        sponsor.setActions(address(target), _one(), GasSponsor.Kind.NONE);
        vm.stopPrank();
        assertFalse(sponsor.relays(second));
        assertTrue(sponsor.actions(address(target), SponsorTarget.ping.selector) == GasSponsor.Kind.NONE);
    }

    function testOnlyTheOwnerCancelsAndARelayCannotSchedule() public {
        vm.startPrank(deployer);
        sponsor.endSetup();
        bytes32 id = sponsor.scheduleRelay(relay);
        vm.stopPrank();
        vm.prank(relay);
        vm.expectRevert(GasSponsor.NotOwner.selector);
        sponsor.cancelChange(id);
        vm.prank(relay);
        vm.expectRevert(GasSponsor.NotOwner.selector);
        sponsor.scheduleRelay(relay);
        vm.prank(deployer);
        sponsor.cancelChange(id);
        vm.warp(start + DAY);
        vm.prank(deployer);
        vm.expectRevert(DelayedChanges.ChangeNotScheduled.selector);
        sponsor.setRelay(relay, true);
    }

    function testAfterSetupTheOwnerSeatWaitsADay() public {
        vm.startPrank(deployer);
        sponsor.endSetup();
        sponsor.nominateOwner(multisig);
        vm.stopPrank();
        vm.prank(multisig);
        vm.expectRevert(DelayedChanges.ChangeNotReady.selector);
        sponsor.acceptOwnership();
        vm.warp(start + DAY);
        vm.prank(makeAddr("typo"));
        vm.expectRevert(GasSponsor.NotOwner.selector);
        sponsor.acceptOwnership();
        vm.prank(multisig);
        sponsor.acceptOwnership();
        assertEq(sponsor.owner(), multisig);
        assertEq(sponsor.pendingOwner(), address(0));
    }
}
