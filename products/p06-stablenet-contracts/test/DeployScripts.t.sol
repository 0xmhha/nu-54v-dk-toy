// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";
import {ChargeDeposit} from "../src/charge/ChargeDeposit.sol";
import {ChargeGovernance} from "../src/charge/ChargeGovernance.sol";
import {FixedRateProvider} from "../src/charge/FixedRateProvider.sol";
import {WonPool} from "../src/charge/WonPool.sol";
import {GasSponsor} from "../src/GasSponsor.sol";
import {OrderEscrow} from "../src/OrderEscrow.sol";
import {SettlementV2} from "../src/SettlementV2.sol";
import {TestChargeUSDC} from "../src/test-token/TestChargeUSDC.sol";
import {TestKRW3009} from "../src/test-token/TestKRW3009.sol";
import {TestToken3009} from "../src/test-token/TestToken3009.sol";
import {TestUSDC3009} from "../src/test-token/TestUSDC3009.sol";
import {DeployCharge} from "../script/DeployCharge.s.sol";
import {DeployGasSponsor} from "../script/DeployGasSponsor.s.sol";
import {DeployOrderEscrow} from "../script/DeployOrderEscrow.s.sol";
import {DeployChecks} from "../script/DeployChecks.sol";
import {DeploySeatCheck} from "../script/DeploySeatCheck.s.sol";
import {DeployTestTokens} from "../script/DeployTestTokens.s.sol";
import {DeploySettlementV2} from "../script/DeploySettlementV2.s.sol";
import {SeatCheck} from "../src/governance/SeatCheck.sol";

/// Stands in for a multisig wallet: an address with code.
contract SeatStandIn {}

/// Answers `confirmed` with true for every address.
contract SeatCheckLookAlike {
    function confirmed(address) external pure returns (bool) {
        return true;
    }
}

/// Confirms while it is being created, then can send nothing.
contract ConfirmsFromItsConstructor {
    constructor(SeatCheck seatCheck) {
        seatCheck.confirm();
    }
}

/// The deployment scripts are called through their `deploy` functions with explicit inputs, so these tests never
/// share environment variables with each other or with the scripts' own tests.
contract DeployScriptsTest is Test {
    address internal deployer = makeAddr("deployer");
    address internal governor = makeAddr("governor multisig");
    address internal arbiter = makeAddr("arbiter multisig");
    address internal usdcOwner = makeAddr("dollar token owner");
    address internal krwOwner = makeAddr("won token owner");

    address internal settlementGovernor = makeAddr("settlement governor multisig");
    address internal usdtOwner = makeAddr("tUSDT owner");

    SeatCheck internal seatCheck;
    // Contracts of the system deployed in earlier steps.
    TestToken3009 internal systemUsdt;
    SettlementV2 internal settlement;

    function setUp() public {
        vm.chainId(8283);
        vm.warp(1_800_000_000);
        seatCheck = new SeatCheck();
        systemUsdt = new TestToken3009(usdtOwner, "NU54 Test USDT", "tUSDT", 6);
        settlement = new SettlementV2(address(new TestUSDC3009(usdcOwner)), settlementGovernor, false);
    }

    /// The system deployed before the escrows and the sponsor: the test tokens and SettlementV2.
    function _system() internal view returns (DeployChecks.System memory system) {
        system.tokens = new address[](1);
        system.tokens[0] = address(systemUsdt);
        system.settlement = address(settlement);
    }

    /// A stand-in multisig that has sent `confirm()` to the SeatCheck.
    function _confirmedSeat() internal returns (address seat) {
        seat = address(new SeatStandIn());
        vm.prank(seat);
        seatCheck.confirm();
    }

    function _v2(address asset, address seat, bool allowKey) internal view returns (DeploySettlementV2.Inputs memory) {
        // Only the test tokens are deployed before SettlementV2; the asset is one of them.
        DeployChecks.System memory system;
        system.tokens = new address[](2);
        system.tokens[0] = address(systemUsdt);
        system.tokens[1] = asset;
        return DeploySettlementV2.Inputs({
            deployer: deployer,
            asset: asset,
            assetOwner: usdcOwner,
            governor: seat,
            directEnabled: false,
            allowKeySeats: allowKey,
            seatCheck: address(seatCheck),
            system: system
        });
    }

    function testSettlementV2IsDeployedWithTheGovernorItWasGiven() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeploySettlementV2 script = new DeploySettlementV2();
        SettlementV2 v2 = script.deploy(_v2(address(usdc), governor, true));
        assertEq(v2.governor(), governor);
        // A multisig seat that confirmed it can send; then no setting is needed.
        address multisig = _confirmedSeat();
        assertEq(script.deploy(_v2(address(usdc), multisig, false)).governor(), multisig);
        vm.expectRevert(bytes("the governor is not the deployer"));
        script.deploy(_v2(address(usdc), deployer, true));
        vm.chainId(84532);
        vm.expectRevert(bytes("not the StableNet test network"));
        script.deploy(_v2(address(usdc), governor, true));
    }

    function testSettlementV2RefusesWrongInputs() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        TestToken3009 usdt = new TestToken3009(usdcOwner, "NU54 Test USDT", "tUSDT", 6);
        DeploySettlementV2 script = new DeploySettlementV2();
        // A mistyped governor is an address without code.
        vm.expectRevert(bytes("governor has no code: give the multisig address"));
        script.deploy(_v2(address(usdc), address(0xdEaD), false));
        vm.expectRevert(bytes("the asset is not tUSDC"));
        script.deploy(_v2(address(usdt), governor, true));
        vm.expectRevert(bytes("the asset has no code"));
        script.deploy(_v2(makeAddr("no token"), governor, true));
        vm.expectRevert(bytes("one address holds two seats: SettlementV2 governor and token owner"));
        script.deploy(_v2(address(usdc), usdcOwner, true));
    }

    /// Code at the address does not show that the seat can act: a contract that can send nothing (the Anvil re-test
    /// of 61bf992 accepted one as the governor) never confirms, so it is refused.
    function testASeatThatHasNotSentATransactionIsRefused() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeploySettlementV2 script = new DeploySettlementV2();
        address deadEnd = address(new SeatStandIn());
        vm.expectRevert(bytes("governor has not confirmed: send confirm() to the SeatCheck from that wallet"));
        script.deploy(_v2(address(usdc), deadEnd, false));
        // A look-alike that reports every address as confirmed is not the SeatCheck.
        DeploySettlementV2.Inputs memory input = _v2(address(usdc), deadEnd, false);
        input.seatCheck = address(new SeatCheckLookAlike());
        vm.expectRevert(bytes("NU54_SEAT_CHECK is not a SeatCheck"));
        script.deploy(input);
        input.seatCheck = address(0);
        vm.expectRevert(bytes("NU54_SEAT_CHECK is not a SeatCheck"));
        script.deploy(input);
        // A key cannot confirm (it needs no confirmation), nor can a contract from its constructor.
        vm.prank(makeAddr("a key"));
        vm.expectRevert(SeatCheck.NotAWalletContract.selector);
        seatCheck.confirm();
        vm.expectRevert(SeatCheck.NotAWalletContract.selector);
        new ConfirmsFromItsConstructor(seatCheck);
        // The confirmation records the wallet and the block.
        vm.roll(77);
        address multisig = _confirmedSeat();
        assertEq(seatCheck.confirmedAt(multisig), 77);
        assertEq(script.deploy(_v2(address(usdc), multisig, false)).governor(), multisig);
    }

    function _escrowInputs(address usdc, bytes32 merchant) internal returns (DeployOrderEscrow.Inputs memory input) {
        // The SettlementV2 deployed before settles in the same dollar token.
        DeployChecks.System memory system = _system();
        system.settlement = address(new SettlementV2(usdc, settlementGovernor, false));
        input = DeployOrderEscrow.Inputs({
            deployer: deployer,
            governor: governor,
            arbiter: arbiter,
            usdc: usdc,
            usdcOwner: usdcOwner,
            krwOwner: krwOwner,
            merchant: DeployOrderEscrow.Merchant(
                merchant, makeAddr("store key"), makeAddr("store payout"), 2 days, 7 days
            ),
            allowKeySeats: true,
            seatCheck: address(seatCheck),
            system: system
        });
    }

    function testTheEscrowScriptRefusesWrongInputs() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeployOrderEscrow script = new DeployOrderEscrow();
        DeployOrderEscrow.Inputs memory input = _escrowInputs(address(usdc), 0);
        input.allowKeySeats = false;
        vm.expectRevert(bytes("governor has no code: give the multisig address"));
        script.deploy(input);
        input = _escrowInputs(address(new TestToken3009(usdcOwner, "NU54 Test USDT", "tUSDT", 6)), 0);
        input.usdcOwner = address(0);
        vm.expectRevert(bytes("the dollar token does not take signed receipts"));
        script.deploy(input);
        input = _escrowInputs(address(usdc), 0);
        input.krwOwner = governor;
        vm.expectRevert(bytes("one address holds two seats: token owner and escrow governor"));
        script.deploy(input);
    }

    function testTheEscrowSeatsMustHaveConfirmed() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeployOrderEscrow script = new DeployOrderEscrow();
        DeployOrderEscrow.Inputs memory input = _escrowInputs(address(usdc), 0);
        input.allowKeySeats = false;
        input.governor = _confirmedSeat();
        input.arbiter = address(new SeatStandIn());
        vm.expectRevert(bytes("arbiter has not confirmed: send confirm() to the SeatCheck from that wallet"));
        script.deploy(input);
        input.arbiter = _confirmedSeat();
        DeployOrderEscrow.Deployed memory out = script.deploy(input);
        assertEq(out.usd.arbiter(), input.arbiter);
        assertEq(out.won.governor(), input.governor);
    }

    function testTheSeatCheckIsDeployedOnStableNetOnly() public {
        DeploySeatCheck script = new DeploySeatCheck();
        SeatCheck deployed = script.run();
        assertEq(keccak256(address(deployed).code), keccak256(type(SeatCheck).runtimeCode));
        vm.chainId(84532);
        vm.expectRevert(bytes("not the StableNet test network"));
        script.run();
    }

    function testTheEscrowsTheWonTokenTheTrustAndTheMerchantAreSetAndReadBack() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeployOrderEscrow script = new DeployOrderEscrow();
        DeployOrderEscrow.Deployed memory out = script.deploy(_escrowInputs(address(usdc), bytes32(uint256(50))));
        assertTrue(usdc.trustedSender(address(out.usd)));
        assertEq(out.krw.owner(), krwOwner);
        assertEq(out.won.asset(), address(out.krw));
        assertEq(out.usd.governor(), governor);
        assertEq(out.won.arbiter(), arbiter);
        (address signer,,,,,, bool active) = out.won.merchants(bytes32(uint256(50)));
        assertEq(signer, makeAddr("store key"));
        assertTrue(active);
    }

    function testTheEscrowScriptRefusesSharedSeats() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeployOrderEscrow script = new DeployOrderEscrow();
        DeployOrderEscrow.Inputs memory input = _escrowInputs(address(usdc), 0);
        input.arbiter = governor;
        vm.expectRevert(bytes("roles overlap"));
        script.deploy(input);
        input = _escrowInputs(address(usdc), 0);
        input.governor = deployer;
        vm.expectRevert(bytes("a seat is the deployer"));
        script.deploy(input);
        input = _escrowInputs(address(usdc), 0);
        input.krwOwner = usdcOwner;
        vm.expectRevert(bytes("token owners overlap"));
        script.deploy(input);
    }

    function testOneSponsorServesTwoStoresAndHandsItsSeatToTheMultisig() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        TestKRW3009 krw = new TestKRW3009(krwOwner);
        address[] memory escrows = new address[](2);
        escrows[0] = address(new OrderEscrow(address(usdc), governor, arbiter));
        escrows[1] = address(new OrderEscrow(address(krw), governor, arbiter));
        address[] memory relays = new address[](2);
        relays[0] = makeAddr("relay one");
        relays[1] = makeAddr("relay two");
        // The owner is a multisig: the script deploys with it as owner and only prints the setup.
        address owner = _confirmedSeat();
        DeployGasSponsor script = new DeployGasSponsor();
        (GasSponsor sponsor, DeployGasSponsor.Call[] memory setup) = script.deploy(_sponsor(owner, relays, escrows));
        assertEq(sponsor.owner(), owner);
        assertEq(sponsor.pendingOwner(), address(0));
        assertTrue(sponsor.setupOpen());
        assertFalse(sponsor.relays(relays[0]));
        // The deployer holds no seat at any moment.
        vm.prank(deployer);
        vm.expectRevert(GasSponsor.NotOwner.selector);
        sponsor.setRelay(deployer, true);
        assertEq(setup.length, 2 + 2 * 2 + 1);
        // The multisig sends the printed transactions in order; the last one ends the setup.
        for (uint256 i; i < setup.length; i++) {
            vm.prank(owner);
            (bool ok,) = setup[i].to.call(setup[i].data);
            assertTrue(ok);
        }
        assertFalse(sponsor.setupOpen());
        assertTrue(sponsor.relays(relays[1]));
        assertTrue(sponsor.actions(escrows[1], OrderEscrow.lock.selector) == GasSponsor.Kind.SIGNED);
        assertTrue(
            sponsor.actions(address(krw), TestUSDC3009.transferWithAuthorization.selector) == GasSponsor.Kind.SIGNED
        );
    }

    function testAKeyOwnerSendsItsOwnSetupAndTheDeployerIsNeverTheOwner() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        address[] memory escrows = new address[](1);
        escrows[0] = address(new OrderEscrow(address(usdc), governor, arbiter));
        address[] memory relays = new address[](1);
        relays[0] = makeAddr("relay one");
        address owner = makeAddr("sponsor owner key");
        DeployGasSponsor script = new DeployGasSponsor();
        (GasSponsor sponsor,) = script.deploy(_sponsor(owner, relays, escrows));
        assertEq(sponsor.owner(), owner);
        assertFalse(sponsor.setupOpen());
        assertTrue(sponsor.relays(relays[0]));
        vm.expectRevert(bytes("the owner is not the deployer"));
        script.deploy(_sponsor(deployer, relays, escrows));
    }

    /// A relay's first sponsored call ends the setup. The printed setup lists every action before any relay, so a
    /// relay cannot end the setup while an action is still missing (the Anvil re-test of 61bf992 ended it after 2 of 4).
    function testARelayCannotEndTheSponsorSetupBeforeEveryActionIsListed() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        address[] memory escrows = new address[](1);
        escrows[0] = address(new OrderEscrow(address(usdc), governor, arbiter));
        address[] memory relays = new address[](2);
        relays[0] = makeAddr("relay one");
        relays[1] = makeAddr("relay two");
        address owner = _confirmedSeat();
        DeployGasSponsor script = new DeployGasSponsor();
        (GasSponsor sponsor, DeployGasSponsor.Call[] memory setup) = script.deploy(_sponsor(owner, relays, escrows));
        // Actions first, then the relays, then `endSetup`.
        assertEq(setup.length, 2 + 2 + 1);
        for (uint256 i; i < 2; i++) {
            assertEq(bytes4(setup[i].data), GasSponsor.setActions.selector);
        }
        assertEq(bytes4(setup[2].data), GasSponsor.setRelay.selector);
        assertEq(bytes4(setup[3].data), GasSponsor.setRelay.selector);
        assertEq(bytes4(setup[4].data), GasSponsor.endSetup.selector);
        // The call that closed the setup on Anvil: a claim that succeeds and pays nothing.
        bytes32[] memory none = new bytes32[](1);
        none[0] = keccak256("unknown order");
        bytes memory claim = abi.encodeCall(OrderEscrow.claimBatch, (bytes32(uint256(50)), relays[0], none));
        // While any action is missing, no relay is registered, so the call is refused and the setup stays open.
        for (uint256 i; i < 2; i++) {
            vm.prank(owner);
            (bool sent,) = setup[i].to.call(setup[i].data);
            assertTrue(sent);
            vm.prank(relays[0]);
            vm.expectRevert(GasSponsor.NotRelay.selector);
            sponsor.sponsor(escrows[0], claim);
            assertTrue(sponsor.setupOpen());
        }
        // Once the first relay is in, it can end the setup early, but every action is already listed.
        vm.prank(owner);
        (bool ok,) = setup[2].to.call(setup[2].data);
        assertTrue(ok);
        vm.prank(relays[0]);
        sponsor.sponsor(escrows[0], claim);
        assertFalse(sponsor.setupOpen());
        assertTrue(sponsor.actions(escrows[0], OrderEscrow.claimBatch.selector) == GasSponsor.Kind.SIGNED);
        assertTrue(
            sponsor.actions(address(usdc), TestUSDC3009.transferWithAuthorization.selector) == GasSponsor.Kind.SIGNED
        );
        // What is left is a second relay (now scheduled with a day's wait) and `endSetup`, which the multisig avoids
        // by sending the setup as one batch.
        vm.prank(owner);
        (ok,) = setup[3].to.call(setup[3].data);
        assertFalse(ok);
    }

    function testTheSponsorOwnerSeatIsAMultisigUnlessAKeyIsAllowed() public {
        DeployGasSponsor script = new DeployGasSponsor();
        address key = makeAddr("sponsor owner key");
        vm.expectRevert(bytes("sponsor owner has no code: give the multisig address"));
        script.checkOwner(key, false, address(seatCheck));
        vm.expectRevert(bytes("sponsor owner missing"));
        script.checkOwner(address(0), true, address(seatCheck));
        script.checkOwner(key, true, address(0));
        script.checkOwner(_confirmedSeat(), false, address(seatCheck));
        address unconfirmed = address(new SeatStandIn());
        vm.expectRevert(bytes("sponsor owner has not confirmed: send confirm() to the SeatCheck from that wallet"));
        script.checkOwner(unconfirmed, false, address(seatCheck));
    }

    function _sponsor(address owner, address[] memory relays, address[] memory escrows)
        internal
        view
        returns (DeployGasSponsor.Inputs memory)
    {
        // A key owner only in a run that allows keys.
        return DeployGasSponsor.Inputs({
            deployer: deployer,
            owner: owner,
            relays: relays,
            escrows: escrows,
            allowKeySeats: owner.code.length == 0,
            seatCheck: address(seatCheck),
            system: _system()
        });
    }

    function testTheSponsorScriptRefusesWrongTargetsAndSharedSeats() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        address[] memory relays = new address[](1);
        relays[0] = makeAddr("relay one");
        address owner = _confirmedSeat();
        DeployGasSponsor script = new DeployGasSponsor();
        address[] memory wrong = new address[](1);
        wrong[0] = address(new SettlementV2(address(usdc), governor, false));
        vm.expectRevert(bytes("an escrow target is not an OrderEscrow"));
        script.deploy(_sponsor(owner, relays, wrong));
        wrong[0] = makeAddr("not deployed yet");
        vm.expectRevert(bytes("an escrow target is not an OrderEscrow"));
        script.deploy(_sponsor(owner, relays, wrong));
        address[] memory escrows = new address[](1);
        escrows[0] = address(new OrderEscrow(address(usdc), owner, arbiter));
        vm.expectRevert(bytes("one address holds two seats: sponsor owner and escrow governor"));
        script.deploy(_sponsor(owner, relays, escrows));
        escrows[0] = address(new OrderEscrow(address(usdc), governor, relays[0]));
        vm.expectRevert(bytes("one address holds two seats: sponsor relay and escrow arbiter"));
        script.deploy(_sponsor(owner, relays, escrows));
    }

    // ---- seats shared with other contracts of the system (the Anvil re-test of 61bf992 passed each of these) ----

    function testTheDeployingAccountOwnsNoTestToken() public {
        DeployTestTokens script = new DeployTestTokens();
        vm.expectRevert(bytes("a token owner is the deploying account"));
        script.refuseDeployerAsOwner(deployer, deployer, usdtOwner, krwOwner);
        vm.expectRevert(bytes("a token owner is the deploying account"));
        script.refuseDeployerAsOwner(deployer, usdcOwner, usdtOwner, deployer);
        script.refuseDeployerAsOwner(deployer, usdcOwner, usdtOwner, krwOwner);
    }

    function testSettlementV2RefusesASeatOfAnotherContract() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeploySettlementV2 script = new DeploySettlementV2();
        // The owner of another test token.
        vm.expectRevert(bytes("one address holds two seats: SettlementV2 governor and token owner"));
        script.deploy(_v2(address(usdc), usdtOwner, true));
        // The governor of an escrow deployed before it.
        DeploySettlementV2.Inputs memory input = _v2(address(usdc), governor, true);
        input.system.escrows = new address[](1);
        input.system.escrows[0] = address(new OrderEscrow(address(usdc), governor, arbiter));
        vm.expectRevert(bytes("one address holds two seats: SettlementV2 governor and escrow governor"));
        script.deploy(input);
        // Without NU54_ALLOW_KEY_SEATS the test tokens deployed before must be given.
        input = _v2(address(usdc), _confirmedSeat(), false);
        input.system.tokens = new address[](0);
        vm.expectRevert(bytes("NU54_SYSTEM_TOKENS missing: give the deployed test tokens"));
        script.deploy(input);
    }

    function testTheEscrowRefusesASeatOfAnotherContract() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeployOrderEscrow script = new DeployOrderEscrow();
        // Its governor is SettlementV2's governor.
        DeployOrderEscrow.Inputs memory input = _escrowInputs(address(usdc), 0);
        input.governor = settlementGovernor;
        vm.expectRevert(bytes("one address holds two seats: escrow governor and SettlementV2 governor"));
        script.deploy(input);
        // The new won token's owner owns another test token (tKRWC).
        input = _escrowInputs(address(usdc), 0);
        address krwcOwner = makeAddr("tKRWC owner");
        input.system.tokens = new address[](2);
        input.system.tokens[0] = address(systemUsdt);
        input.system.tokens[1] = address(new TestToken3009(krwcOwner, "NU54 Test KRWC", "tKRWC", 18));
        input.krwOwner = krwcOwner;
        vm.expectRevert(bytes("one address holds two seats: token owner of two contracts"));
        script.deploy(input);
        // The sponsor's owner and relays, when a sponsor exists already.
        input = _escrowInputs(address(usdc), 0);
        address relay = makeAddr("relay one");
        GasSponsor sponsor = new GasSponsor(address(this));
        sponsor.setRelay(relay, true);
        input.system.sponsor = address(sponsor);
        input.system.relays = new address[](1);
        input.system.relays[0] = relay;
        input.arbiter = relay;
        vm.expectRevert(bytes("one address holds two seats: escrow arbiter and sponsor relay"));
        script.deploy(input);
        // A relay the sponsor does not have is refused rather than trusted.
        input.arbiter = arbiter;
        input.system.relays[0] = makeAddr("not a relay");
        vm.expectRevert(bytes("a system relay is not a relay of NU54_SYSTEM_SPONSOR"));
        script.deploy(input);
        // Without NU54_ALLOW_KEY_SEATS the SettlementV2 deployed before must be given.
        input = _escrowInputs(address(usdc), 0);
        (input.allowKeySeats, input.governor, input.arbiter) = (false, _confirmedSeat(), _confirmedSeat());
        input.system.settlement = address(0);
        vm.expectRevert(bytes("NU54_SYSTEM_SETTLEMENT missing: give the deployed SettlementV2"));
        script.deploy(input);
    }

    /// The one overlap the design allows: the escrows of one operator share their governor and their arbiter.
    function testEscrowsOfOneOperatorShareTheirGovernorAndArbiterOnly() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeployOrderEscrow script = new DeployOrderEscrow();
        DeployOrderEscrow.Inputs memory input = _escrowInputs(address(usdc), 0);
        input.system.escrows = new address[](1);
        input.system.escrows[0] = address(new OrderEscrow(address(usdc), governor, arbiter));
        DeployOrderEscrow.Deployed memory out = script.deploy(input);
        assertEq(out.usd.governor(), governor);
        assertEq(out.won.arbiter(), arbiter);
        // But one escrow's arbiter is not another's governor.
        input.system.escrows[0] = address(new OrderEscrow(address(usdc), arbiter, makeAddr("other arbiter")));
        vm.expectRevert(bytes("one address holds two seats: escrow arbiter and escrow governor"));
        script.deploy(input);
    }

    function testTheSponsorRefusesASeatOfAnotherContract() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        address[] memory escrows = new address[](1);
        escrows[0] = address(new OrderEscrow(address(usdc), governor, arbiter));
        address[] memory relays = new address[](1);
        relays[0] = makeAddr("relay one");
        DeployGasSponsor script = new DeployGasSponsor();
        // Its owner is SettlementV2's governor.
        DeployGasSponsor.Inputs memory input = _sponsor(_confirmedSeat(), relays, escrows);
        input.owner = settlementGovernor;
        input.allowKeySeats = true;
        vm.expectRevert(bytes("one address holds two seats: sponsor owner and SettlementV2 governor"));
        script.deploy(input);
        // Its relay owns the dollar token of a target escrow.
        relays[0] = usdcOwner;
        input = _sponsor(_confirmedSeat(), relays, escrows);
        vm.expectRevert(bytes("one address holds two seats: sponsor relay and token owner"));
        script.deploy(input);
        // Its relay owns another test token.
        relays[0] = usdtOwner;
        input = _sponsor(_confirmedSeat(), relays, escrows);
        vm.expectRevert(bytes("one address holds two seats: sponsor relay and token owner"));
        script.deploy(input);
        // Without NU54_ALLOW_KEY_SEATS the contracts deployed before must be given.
        relays[0] = makeAddr("relay one");
        input = _sponsor(_confirmedSeat(), relays, escrows);
        input.system.tokens = new address[](0);
        vm.expectRevert(bytes("NU54_SYSTEM_TOKENS missing: give the deployed test tokens"));
        script.deploy(input);
        // The same inputs with the system given pass.
        input.system = _system();
        (GasSponsor sponsor,) = script.deploy(input);
        assertEq(sponsor.owner(), input.owner);
    }

    // ---- the dollar token is the system's tUSDC ----

    /// The Anvil re-test of 61bf992 accepted a TestUSDC3009 a stranger deployed as SettlementV2's asset.
    function testSettlementV2RefusesALookAlikeDollarToken() public {
        DeploySettlementV2 script = new DeploySettlementV2();
        TestUSDC3009 strangers = new TestUSDC3009(makeAddr("stranger"));
        vm.expectRevert(bytes("the asset is not the expected tUSDC: its owner is not NU54_USDC_OWNER"));
        script.deploy(_v2(address(strangers), governor, true));
        // Owned by the right account but not one of the system's tokens.
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeploySettlementV2.Inputs memory input = _v2(address(usdc), governor, true);
        input.system.tokens[1] = address(new TestUSDC3009(usdcOwner));
        vm.expectRevert(bytes("the asset is not one of NU54_SYSTEM_TOKENS"));
        script.deploy(input);
        // No expected owner given.
        input = _v2(address(usdc), governor, true);
        input.assetOwner = address(0);
        vm.expectRevert(bytes("the asset is not the expected tUSDC: its owner is not NU54_USDC_OWNER"));
        script.deploy(input);
        assertEq(script.deploy(_v2(address(usdc), governor, true)).asset(), address(usdc));
    }

    function testTheEscrowRefusesALookAlikeDollarToken() public {
        DeployOrderEscrow script = new DeployOrderEscrow();
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        // A token of the same code with another owner.
        DeployOrderEscrow.Inputs memory input = _escrowInputs(address(new TestUSDC3009(makeAddr("stranger"))), 0);
        vm.expectRevert(bytes("not the dollar token's owner"));
        script.deploy(input);
        // The right owner, but not the token SettlementV2 settles in.
        input = _escrowInputs(address(usdc), 0);
        input.usdc = address(new TestUSDC3009(usdcOwner));
        vm.expectRevert(bytes("the dollar token is not the asset of NU54_SYSTEM_SETTLEMENT"));
        script.deploy(input);
        // Without NU54_ALLOW_KEY_SEATS the expected owner must be given.
        input = _escrowInputs(address(usdc), 0);
        (input.allowKeySeats, input.governor, input.arbiter, input.usdcOwner) =
        (false, _confirmedSeat(), _confirmedSeat(), address(0));
        vm.expectRevert(bytes("NU54_USDC_OWNER missing: the dollar token's owner"));
        script.deploy(input);
    }

    // ---- the top-up pair ----

    uint256 internal constant SOURCE = 84532;
    uint256 internal constant RATE = 134_500;

    function _shared(address runner, address poolDeployer, uint64 nonce)
        internal
        returns (DeployCharge.Shared memory shared)
    {
        shared.deployer = runner;
        shared.keys = ChargeGovernance.Keys({
            relay: makeAddr("relay"),
            quoter: makeAddr("quoter"),
            witness: makeAddr("witness"),
            pauser: makeAddr("pauser"),
            signers: [makeAddr("signer 0"), makeAddr("signer 1"), makeAddr("signer 2")]
        });
        shared.treasury = makeAddr("treasury");
        shared.rate = RATE;
        shared.minWon = 1_000_00;
        shared.poolDeployer = poolDeployer;
        shared.poolNonce = nonce;
    }

    function _poolConfig(address asset, address deposit) internal returns (WonPool.Config memory) {
        return WonPool.Config({
            asset: asset,
            assetDecimals: 2,
            assetIsCoin: false,
            treasury: makeAddr("treasury"),
            chainId: 8283,
            minWon: 1_000_00,
            minRate: RATE,
            maxRate: RATE,
            limits: WonPool.Limits(300_000_00, 300_000_00, 3_000_000_00, 50_000_00, 500_000_00),
            origin: WonPool.Origin(SOURCE, deposit)
        });
    }

    function _deposit(DeployCharge script, address won, uint64 nonce) internal returns (ChargeDeposit deposit) {
        address baseDeployer = makeAddr("base deployer");
        address poolDeployer = makeAddr("stablenet deployer");
        vm.chainId(SOURCE);
        TestChargeUSDC usdc = new TestChargeUSDC(usdcOwner);
        deposit = script.deployDeposit(
            _shared(baseDeployer, poolDeployer, nonce),
            ChargeDeposit.Config({
                usdc: address(usdc),
                chainId: SOURCE,
                wonChainId: 8283,
                pool: script.poolAddress(poolDeployer, nonce),
                won: won,
                treasury: makeAddr("treasury"),
                minWon: 1_000_00,
                maxWon: 300_000_00,
                minRate: RATE,
                maxRate: RATE
            })
        );
        vm.chainId(8283);
    }

    function testThePoolLandsWhereTheDepositContractPoints() public {
        DeployCharge script = new DeployCharge();
        address poolDeployer = makeAddr("stablenet deployer");
        TestKRW3009 krw = new TestKRW3009(krwOwner);
        uint64 nonce = vm.getNonce(poolDeployer);
        ChargeDeposit deposit = _deposit(script, address(krw), nonce);
        (WonPool pool, FixedRateProvider rates) = script.deployPool(
            _shared(poolDeployer, poolDeployer, nonce),
            _poolConfig(address(krw), address(deposit)),
            "fixed",
            _handoff(script, deposit, nonce)
        );
        assertEq(address(pool), deposit.pool());
        assertTrue(pool.isOrigin(SOURCE, address(deposit)));
        assertEq(pool.quoter(), deposit.quoter());
        assertEq(rates.rate(), RATE);
    }

    function testAUsedNonceStopsThePoolInsteadOfMisplacingIt() public {
        DeployCharge script = new DeployCharge();
        address poolDeployer = makeAddr("stablenet deployer");
        TestKRW3009 krw = new TestKRW3009(krwOwner);
        uint64 nonce = vm.getNonce(poolDeployer);
        ChargeDeposit deposit = _deposit(script, address(krw), nonce);
        vm.setNonce(poolDeployer, nonce + 1); // something else was sent from the pool deployer
        DeployCharge.Shared memory shared = _shared(poolDeployer, poolDeployer, nonce);
        WonPool.Config memory config = _poolConfig(address(krw), address(deposit));
        DeployCharge.Handoff memory handoff = _handoff(script, deposit, nonce);
        vm.expectRevert(bytes("the pool nonce was used: deploy the deposit again"));
        script.deployPool(shared, config, "", handoff);
    }

    /// The pool run takes the deposit contract's keys and refuses another quoter or another signer.
    function testThePoolRefusesKeysThatDifferFromTheDepositContract() public {
        DeployCharge script = new DeployCharge();
        address poolDeployer = makeAddr("stablenet deployer");
        TestKRW3009 krw = new TestKRW3009(krwOwner);
        uint64 nonce = vm.getNonce(poolDeployer);
        ChargeDeposit deposit = _deposit(script, address(krw), nonce);
        DeployCharge.Shared memory shared = _shared(poolDeployer, poolDeployer, nonce);
        WonPool.Config memory config = _poolConfig(address(krw), address(deposit));
        DeployCharge.Handoff memory handoff = _handoff(script, deposit, nonce);
        shared.keys.quoter = makeAddr("another quoter");
        vm.expectRevert(bytes("the quoter differs from the deposit contract's"));
        script.deployPool(shared, config, "", handoff);
        shared = _shared(poolDeployer, poolDeployer, nonce);
        shared.keys.signers[2] = makeAddr("another signer");
        vm.expectRevert(bytes("the keys differ from the deposit contract's"));
        script.deployPool(shared, config, "", handoff);
    }

    /// The Anvil re-test of 61bf992 passed the same wrong quoter typed in the pool run's keys and in its copy of the
    /// deposit contract's list. The list now comes from the deposit step's file, read back from the deposit contract.
    function testTheSameWrongQuoterTypedTwiceIsRefused() public {
        DeployCharge script = new DeployCharge();
        address poolDeployer = makeAddr("stablenet deployer");
        TestKRW3009 krw = new TestKRW3009(krwOwner);
        uint64 nonce = vm.getNonce(poolDeployer);
        ChargeDeposit deposit = _deposit(script, address(krw), nonce);
        DeployCharge.Shared memory shared = _shared(poolDeployer, poolDeployer, nonce);
        WonPool.Config memory config = _poolConfig(address(krw), address(deposit));
        DeployCharge.Handoff memory handoff = _handoff(script, deposit, nonce);
        assertEq(handoff.quoter, deposit.quoter());
        shared.keys.quoter = makeAddr("wrong quoter");
        vm.expectRevert(bytes("the quoter differs from the deposit contract's"));
        script.deployPool(shared, config, "", handoff);
    }

    /// Every other value the pool shares with the deposit contract is compared with the file too.
    function testThePoolRefusesAnyOtherDifferenceFromTheDepositFile() public {
        DeployCharge script = new DeployCharge();
        address poolDeployer = makeAddr("stablenet deployer");
        TestKRW3009 krw = new TestKRW3009(krwOwner);
        uint64 nonce = vm.getNonce(poolDeployer);
        ChargeDeposit deposit = _deposit(script, address(krw), nonce);
        WonPool.Config memory config = _poolConfig(address(krw), address(deposit));
        DeployCharge.Handoff memory handoff = _handoff(script, deposit, nonce);
        DeployCharge.Shared memory shared = _shared(poolDeployer, poolDeployer, nonce);
        shared.treasury = makeAddr("another treasury");
        vm.expectRevert(bytes("the treasury differs from the deposit contract's"));
        script.deployPool(shared, config, "", handoff);
        shared = _shared(poolDeployer, poolDeployer, nonce);
        shared.rate = RATE + 1;
        vm.expectRevert(bytes("the rate or the minimum differs from the deposit contract's"));
        script.deployPool(shared, config, "", handoff);
        shared = _shared(poolDeployer, poolDeployer, nonce);
        shared.minWon = 2_000_00;
        vm.expectRevert(bytes("the rate or the minimum differs from the deposit contract's"));
        script.deployPool(shared, config, "", handoff);
        shared = _shared(poolDeployer, poolDeployer, nonce + 1);
        vm.expectRevert(bytes("the pool deployer or nonce differs from the deposit step's"));
        script.deployPool(shared, config, "", handoff);
        shared = _shared(poolDeployer, poolDeployer, nonce);
        config.asset = address(new TestKRW3009(krwOwner));
        vm.expectRevert(bytes("the won asset is not the one the deposit contract names"));
        script.deployPool(shared, config, "", handoff);
        // The pool's origin is the deposit contract of the file, whatever the config says.
        config = _poolConfig(address(krw), makeAddr("another deposit"));
        (WonPool pool,) = script.deployPool(shared, config, "", handoff);
        assertTrue(pool.isOrigin(SOURCE, address(deposit)));
    }

    /// The file holds what the deposit contract reports, and reads back to the same record.
    function testTheDepositFileRoundTrips() public {
        DeployCharge script = new DeployCharge();
        address poolDeployer = makeAddr("stablenet deployer");
        uint64 nonce = vm.getNonce(poolDeployer);
        ChargeDeposit deposit = _deposit(script, address(new TestKRW3009(krwOwner)), nonce);
        DeployCharge.Handoff memory read = script.handoffOf(deposit, poolDeployer, nonce);
        string memory json = script.handoffJson(read);
        DeployCharge.Handoff memory back = script.parseHandoff(json);
        assertEq(abi.encode(back), abi.encode(read));
        assertEq(back.chainId, SOURCE);
        assertEq(back.deposit, address(deposit));
        assertEq(back.pool, deposit.pool());
        assertEq(back.signers[2], deposit.signers(2));
        assertEq(back.treasury, deposit.treasury());
        // A deposit contract that names another pool than the deployer and nonce give is not written.
        vm.expectRevert(bytes("the deposit names another pool"));
        script.handoffOf(deposit, poolDeployer, nonce + 1);
    }

    function testTheDepositRefusesAUsdcWithoutSignedReceipts() public {
        DeployCharge script = new DeployCharge();
        address poolDeployer = makeAddr("stablenet deployer");
        vm.chainId(SOURCE);
        TestToken3009 usdt = new TestToken3009(usdcOwner, "NU54 Test USDT", "tUSDT", 6);
        DeployCharge.Shared memory shared = _shared(makeAddr("base deployer"), poolDeployer, 0);
        ChargeDeposit.Config memory config = ChargeDeposit.Config({
            usdc: address(usdt),
            chainId: SOURCE,
            wonChainId: 8283,
            pool: script.poolAddress(poolDeployer, 0),
            won: makeAddr("won token"),
            treasury: makeAddr("treasury"),
            minWon: 1_000_00,
            maxWon: 300_000_00,
            minRate: RATE,
            maxRate: RATE
        });
        vm.expectRevert(bytes("the USDC does not take signed receipts"));
        script.deployDeposit(shared, config);
    }

    /// What the deposit step writes to its file and the pool step reads: read back from the deposit contract, through
    /// the JSON the file holds.
    function _handoff(DeployCharge script, ChargeDeposit deposit, uint64 nonce)
        internal
        returns (DeployCharge.Handoff memory)
    {
        return script.parseHandoff(script.handoffJson(script.handoffOf(deposit, makeAddr("stablenet deployer"), nonce)));
    }

    function testAPoolForAnotherDepositAddressIsRefused() public {
        DeployCharge script = new DeployCharge();
        address poolDeployer = makeAddr("stablenet deployer");
        TestKRW3009 krw = new TestKRW3009(krwOwner);
        uint64 nonce = vm.getNonce(poolDeployer);
        ChargeDeposit deposit = _deposit(script, address(krw), nonce);
        DeployCharge.Shared memory shared = _shared(poolDeployer, poolDeployer, nonce);
        WonPool.Config memory config = _poolConfig(address(krw), address(deposit));
        DeployCharge.Handoff memory handoff = _handoff(script, deposit, nonce);
        handoff.pool = makeAddr("somewhere else");
        vm.expectRevert(bytes("not the pool the deposit names"));
        script.deployPool(shared, config, "", handoff);
        shared.keys.relay = poolDeployer;
        handoff = _handoff(script, deposit, nonce);
        vm.expectRevert(bytes("a seat is the deployer"));
        script.deployPool(shared, config, "", handoff);
    }
}
