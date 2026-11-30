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
import {TestUSDC3009} from "../src/test-token/TestUSDC3009.sol";
import {DeployCharge} from "../script/DeployCharge.s.sol";
import {DeployGasSponsor} from "../script/DeployGasSponsor.s.sol";
import {DeployOrderEscrow} from "../script/DeployOrderEscrow.s.sol";
import {DeploySettlementV2} from "../script/DeploySettlementV2.s.sol";

/// The deployment scripts are called through their `deploy` functions with explicit inputs, so these tests never
/// share environment variables with each other or with the scripts' own tests.
contract DeployScriptsTest is Test {
    address internal deployer = makeAddr("deployer");
    address internal governor = makeAddr("governor multisig");
    address internal arbiter = makeAddr("arbiter multisig");
    address internal usdcOwner = makeAddr("dollar token owner");
    address internal krwOwner = makeAddr("won token owner");

    function setUp() public {
        vm.chainId(8283);
        vm.warp(1_800_000_000);
    }

    function testSettlementV2IsDeployedWithTheGovernorItWasGiven() public {
        TestUSDC3009 usdc = new TestUSDC3009(usdcOwner);
        DeploySettlementV2 script = new DeploySettlementV2();
        SettlementV2 v2 = script.deploy(DeploySettlementV2.Inputs(deployer, address(usdc), governor, false));
        assertEq(v2.governor(), governor);
        vm.expectRevert(bytes("the governor is not the deployer"));
        script.deploy(DeploySettlementV2.Inputs(deployer, address(usdc), deployer, false));
        vm.chainId(84532);
        vm.expectRevert(bytes("not the StableNet test network"));
        script.deploy(DeploySettlementV2.Inputs(deployer, address(usdc), governor, false));
    }

    function _escrowInputs(address usdc, bytes32 merchant) internal returns (DeployOrderEscrow.Inputs memory) {
        return DeployOrderEscrow.Inputs({
            deployer: deployer,
            governor: governor,
            arbiter: arbiter,
            usdc: usdc,
            usdcOwner: usdcOwner,
            krwOwner: krwOwner,
            merchant: DeployOrderEscrow.Merchant(
                merchant, makeAddr("store key"), makeAddr("store payout"), 2 days, 7 days
            )
        });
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
        address owner = makeAddr("sponsor multisig");
        DeployGasSponsor script = new DeployGasSponsor();
        GasSponsor sponsor = script.deploy(DeployGasSponsor.Inputs(deployer, owner, relays, escrows));
        assertFalse(sponsor.setupOpen());
        assertTrue(sponsor.relays(relays[1]));
        assertTrue(sponsor.actions(escrows[1], OrderEscrow.lock.selector) == GasSponsor.Kind.SIGNED);
        assertTrue(
            sponsor.actions(address(krw), TestUSDC3009.transferWithAuthorization.selector) == GasSponsor.Kind.SIGNED
        );
        assertEq(sponsor.pendingOwner(), owner);
        vm.prank(owner);
        sponsor.acceptOwnership();
        assertEq(sponsor.owner(), owner);
        // After the setup, the deployer cannot widen anything at once.
        vm.prank(deployer);
        vm.expectRevert(GasSponsor.NotOwner.selector);
        sponsor.setRelay(deployer, true);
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
            deposit.pool(),
            "fixed"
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
        address expected = deposit.pool();
        vm.expectRevert(bytes("the pool nonce was used: deploy the deposit again"));
        script.deployPool(shared, config, expected, "");
    }

    function testAPoolForAnotherDepositAddressIsRefused() public {
        DeployCharge script = new DeployCharge();
        address poolDeployer = makeAddr("stablenet deployer");
        TestKRW3009 krw = new TestKRW3009(krwOwner);
        uint64 nonce = vm.getNonce(poolDeployer);
        ChargeDeposit deposit = _deposit(script, address(krw), nonce);
        DeployCharge.Shared memory shared = _shared(poolDeployer, poolDeployer, nonce);
        WonPool.Config memory config = _poolConfig(address(krw), address(deposit));
        vm.expectRevert(bytes("not the pool the deposit names"));
        script.deployPool(shared, config, makeAddr("somewhere else"), "");
        shared.keys.relay = poolDeployer;
        address expected = deposit.pool();
        vm.expectRevert(bytes("a seat is the deployer"));
        script.deployPool(shared, config, expected, "");
    }
}
