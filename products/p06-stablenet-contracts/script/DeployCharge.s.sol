// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {console2} from "forge-std/Script.sol";
import {DeployChecks} from "./DeployChecks.sol";
import {ChargeDeposit} from "../src/charge/ChargeDeposit.sol";
import {ChargeGovernance} from "../src/charge/ChargeGovernance.sol";
import {FixedRateProvider} from "../src/charge/FixedRateProvider.sol";
import {WonPool} from "../src/charge/WonPool.sol";

/// Deploys the top-up pair in the one order in which neither side can name a wrong counterpart.
///
/// `run` does the step of the chain it runs on.
/// 1. On the source chain (keystore nu54-deploy-base). The deposit contract must name the pool before
///    the pool exists, so it takes the pool deployer and the exact nonce of the pool's creation and computes the
///    address. It logs that address.
/// 2. On StableNet (keystore nu54-deploy-stablenet). It refuses unless the deployer's nonce on the chain is
///    still the one step 1 used and the computed address is the one step 1 logged, deploys the pool as that very
///    transaction and checks the address again. So a nonce used in between stops the run instead of creating the pool
///    somewhere the deposit contract does not point. The pool names the deposit contract of step 1 as its origin.
///
/// Both runs read the same key variables. The quoter in particular must be the same key on both chains: the deposit
/// contract accepts a quote that the pool later pays, and the pool checks the same signature.
///   keys (both runs): NU54_CHARGE_RELAY (the chain's sponsor keystore: nu54-sponsor-base or nu54-sponsor-stablenet),
///     NU54_CHARGE_QUOTER, NU54_CHARGE_WITNESS, NU54_CHARGE_PAUSER, NU54_CHARGE_SIGNER_0..2
///   NU54_CHARGE_DEPLOYER   the broadcasting account of this run; never one of the keys
///   NU54_CHARGE_TREASURY   an account the operator can use on this chain
///   NU54_CHARGE_RATE       the fixed rate (minimum = maximum), in 0.01 won for one USDC
///   NU54_CHARGE_MIN_WON    in 0.01 won
///   NU54_CHARGE_POOL_DEPLOYER, NU54_CHARGE_POOL_NONCE   the StableNet deployer and the nonce of the pool's creation
///   source chain: NU54_CHARGE_USDC, NU54_CHARGE_WON (the won asset on StableNet), NU54_CHARGE_MAX_WON
///   StableNet: NU54_CHARGE_ASSET, NU54_CHARGE_ASSET_DECIMALS, NU54_CHARGE_ASSET_IS_COIN, NU54_CHARGE_LIMITS (five
///     comma-separated: per payout, per account a day, all a day, fast per payout, fast a day),
///     NU54_CHARGE_ORIGIN_CHAIN, NU54_CHARGE_DEPOSIT (step 1's address), NU54_CHARGE_EXPECTED_POOL (step 1's log),
///     NU54_CHARGE_RATE_NAME (optional: also deploys the FixedRateProvider the quote server reads),
///     NU54_CHARGE_DEPOSIT_KEYS (step 1's log: the deposit contract's quoter, witness, pauser and three signers,
///     comma-separated; the pool refuses other keys)
contract DeployCharge is DeployChecks {
    uint256 internal constant STABLENET = 8283;

    struct Shared {
        address deployer;
        ChargeGovernance.Keys keys;
        address treasury;
        uint256 rate;
        uint256 minWon;
        address poolDeployer;
        uint64 poolNonce;
    }

    function run() external returns (ChargeDeposit deposit, WonPool pool, FixedRateProvider rates) {
        if (block.chainid == STABLENET) (pool, rates) = _runPool();
        else deposit = _runDeposit();
    }

    function _runDeposit() private returns (ChargeDeposit) {
        Shared memory shared = _shared();
        return deployDeposit(
            shared,
            ChargeDeposit.Config({
                usdc: vm.envAddress("NU54_CHARGE_USDC"),
                chainId: block.chainid,
                wonChainId: STABLENET,
                pool: poolAddress(shared.poolDeployer, shared.poolNonce),
                won: vm.envAddress("NU54_CHARGE_WON"),
                treasury: shared.treasury,
                minWon: shared.minWon,
                maxWon: vm.envUint("NU54_CHARGE_MAX_WON"),
                minRate: shared.rate,
                maxRate: shared.rate
            })
        );
    }

    function _runPool() private returns (WonPool pool, FixedRateProvider rates) {
        Shared memory shared = _shared();
        uint256[] memory limits = vm.envUint("NU54_CHARGE_LIMITS", ",");
        require(limits.length == 5, "five limits");
        WonPool.Config memory config = WonPool.Config({
            asset: vm.envAddress("NU54_CHARGE_ASSET"),
            assetDecimals: uint8(vm.envUint("NU54_CHARGE_ASSET_DECIMALS")),
            assetIsCoin: vm.envBool("NU54_CHARGE_ASSET_IS_COIN"),
            treasury: shared.treasury,
            chainId: block.chainid,
            minWon: shared.minWon,
            minRate: shared.rate,
            maxRate: shared.rate,
            limits: WonPool.Limits(limits[0], limits[1], limits[2], limits[3], limits[4]),
            origin: WonPool.Origin(vm.envUint("NU54_CHARGE_ORIGIN_CHAIN"), vm.envAddress("NU54_CHARGE_DEPOSIT"))
        });
        address[] memory keys = vm.envAddress("NU54_CHARGE_DEPOSIT_KEYS", ",");
        require(keys.length == 6, "six deposit keys");
        return deployPool(
            shared,
            config,
            vm.envAddress("NU54_CHARGE_EXPECTED_POOL"),
            vm.envOr("NU54_CHARGE_RATE_NAME", string("")),
            [keys[0], keys[1], keys[2], keys[3], keys[4], keys[5]]
        );
    }

    function poolAddress(address poolDeployer, uint64 nonce) public pure returns (address) {
        return vm.computeCreateAddress(poolDeployer, nonce);
    }

    function deployDeposit(Shared memory shared, ChargeDeposit.Config memory config)
        public
        returns (ChargeDeposit deposit)
    {
        require(block.chainid != STABLENET, "the deposit contract lives on the source chain");
        _checkRoles(shared);
        // The deposit pulls USDC with the wallet's signed receipt.
        require(uint256(_word(config.usdc, abi.encodeWithSignature("decimals()"))) == 6, "the USDC is not 6 decimals");
        require(
            _answers(config.usdc, abi.encodeWithSignature("RECEIVE_WITH_AUTHORIZATION_TYPEHASH()")),
            "the USDC does not take signed receipts"
        );
        vm.startBroadcast(shared.deployer);
        deposit = new ChargeDeposit(shared.keys, config);
        vm.stopBroadcast();
        _readBackKeys(deposit, shared);
        require(deposit.pool() == config.pool && deposit.won() == config.won, "counterpart differs");
        require(deposit.wonChainId() == STABLENET && deposit.usdc() == config.usdc, "chain or token differs");
        console2.log("ChargeDeposit", address(deposit));
        console2.log(
            "pool it pays through (run this script on StableNet with this nonce)", config.pool, shared.poolNonce
        );
        ChargeGovernance.Keys memory k = shared.keys;
        console2.log("NU54_CHARGE_DEPOSIT_KEYS for the pool run, in this order:");
        console2.log(k.quoter, k.witness, k.pauser);
        console2.log(k.signers[0], k.signers[1], k.signers[2]);
    }

    function deployPool(
        Shared memory shared,
        WonPool.Config memory config,
        address expected,
        string memory rateName,
        address[6] memory depositKeys
    ) public returns (WonPool pool, FixedRateProvider rates) {
        require(block.chainid == STABLENET, "not the StableNet test network");
        _checkRoles(shared);
        // The pool pays what the deposit contract accepted: one quoter on both chains, and the same keys that confirm,
        // stop and sign. Only the relay and the treasury belong to the chain.
        ChargeGovernance.Keys memory k = shared.keys;
        require(depositKeys[0] == k.quoter, "the quoter differs from the deposit contract's");
        require(
            depositKeys[1] == k.witness && depositKeys[2] == k.pauser && depositKeys[3] == k.signers[0]
                && depositKeys[4] == k.signers[1] && depositKeys[5] == k.signers[2],
            "the keys differ from the deposit contract's"
        );
        require(shared.deployer == shared.poolDeployer, "the pool deployer must broadcast");
        require(vm.getNonce(shared.deployer) == shared.poolNonce, "the pool nonce was used: deploy the deposit again");
        require(poolAddress(shared.deployer, shared.poolNonce) == expected, "not the pool the deposit names");
        require(config.origin.deposit != address(0) && config.origin.chainId != STABLENET, "origin missing");
        vm.startBroadcast(shared.deployer);
        pool = new WonPool(shared.keys, config);
        if (bytes(rateName).length != 0) rates = new FixedRateProvider(shared.rate, rateName);
        vm.stopBroadcast();
        require(address(pool) == expected, "pool landed elsewhere");
        _readBackKeys(pool, shared);
        require(pool.isOrigin(config.origin.chainId, config.origin.deposit), "origin differs");
        require(pool.asset() == config.asset, "asset differs");
        console2.log("WonPool", address(pool));
        if (address(rates) != address(0)) console2.log("FixedRateProvider", address(rates));
    }

    function _shared() private view returns (Shared memory shared) {
        shared.deployer = vm.envAddress("NU54_CHARGE_DEPLOYER");
        shared.keys = ChargeGovernance.Keys({
            relay: vm.envAddress("NU54_CHARGE_RELAY"),
            quoter: vm.envAddress("NU54_CHARGE_QUOTER"),
            witness: vm.envAddress("NU54_CHARGE_WITNESS"),
            pauser: vm.envAddress("NU54_CHARGE_PAUSER"),
            signers: [
                vm.envAddress("NU54_CHARGE_SIGNER_0"),
                vm.envAddress("NU54_CHARGE_SIGNER_1"),
                vm.envAddress("NU54_CHARGE_SIGNER_2")
            ]
        });
        shared.treasury = vm.envAddress("NU54_CHARGE_TREASURY");
        shared.rate = vm.envUint("NU54_CHARGE_RATE");
        shared.minWon = vm.envUint("NU54_CHARGE_MIN_WON");
        shared.poolDeployer = vm.envAddress("NU54_CHARGE_POOL_DEPLOYER");
        shared.poolNonce = uint64(vm.envUint("NU54_CHARGE_POOL_NONCE"));
    }

    /// The constructors refuse keys that repeat; this also keeps the deployer out of every seat.
    function _checkRoles(Shared memory shared) private pure {
        ChargeGovernance.Keys memory k = shared.keys;
        address[8] memory seats =
            [k.relay, k.quoter, k.witness, k.pauser, k.signers[0], k.signers[1], k.signers[2], shared.treasury];
        require(shared.deployer != address(0), "role missing");
        for (uint256 i; i < seats.length; i++) {
            require(seats[i] != address(0), "role missing");
            require(seats[i] != shared.deployer, "a seat is the deployer");
        }
    }

    function _readBackKeys(ChargeGovernance target, Shared memory shared) private view {
        ChargeGovernance.Keys memory k = shared.keys;
        require(target.relay() == k.relay && target.quoter() == k.quoter, "relay or quoter differs");
        require(target.witness() == k.witness && target.pauser() == k.pauser, "witness or pauser differs");
        for (uint256 i; i < 3; i++) {
            require(target.signers(i) == k.signers[i], "signer differs");
        }
        require(target.treasury() == shared.treasury, "treasury differs");
        require(target.minRate() == shared.rate && target.maxRate() == shared.rate, "rate differs");
    }
}
