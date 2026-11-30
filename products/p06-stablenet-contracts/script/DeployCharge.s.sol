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
///    address. It then reads the deposit contract back from the chain and writes what the pool step needs to a file
///    (NU54_CHARGE_HANDOFF): the deposit contract's address and chain, the pool address it names, the won asset, its
///    quoter, witness, pauser, three signers, treasury, rates and minimum.
/// 2. On StableNet (keystore nu54-deploy-stablenet). It reads that file instead of typed addresses and refuses any
///    difference from its own inputs: its keys, treasury, rate and minimum, the pool deployer and nonce, and the won
///    asset must be the ones the deposit contract holds. It also refuses unless the deployer's nonce on the chain is
///    still the one step 1 used, deploys the pool as that very transaction and checks the address again. So a nonce
///    used in between stops the run instead of creating the pool somewhere the deposit contract does not point. The
///    pool names the deposit contract of the file as its origin.
///
/// Both runs read the same key variables. The quoter in particular must be the same key on both chains: the deposit
/// contract accepts a quote that the pool later pays, and the pool checks the same signature. A key typed wrong in
/// both runs is not caught by comparing the two runs; it is caught because step 2 compares with what step 1 read
/// back from the deposit contract.
///   keys (both runs): NU54_CHARGE_RELAY (the chain's sponsor keystore: nu54-sponsor-base or nu54-sponsor-stablenet),
///     NU54_CHARGE_QUOTER, NU54_CHARGE_WITNESS, NU54_CHARGE_PAUSER, NU54_CHARGE_SIGNER_0..2
///   NU54_CHARGE_DEPLOYER   the broadcasting account of this run; never one of the keys
///   NU54_CHARGE_TREASURY   an account the operator can use on both chains (the pool refuses another than the deposit's)
///   NU54_CHARGE_RATE       the fixed rate (minimum = maximum), in 0.01 won for one USDC
///   NU54_CHARGE_MIN_WON    in 0.01 won
///   NU54_CHARGE_POOL_DEPLOYER, NU54_CHARGE_POOL_NONCE   the StableNet deployer and the nonce of the pool's creation
///   NU54_CHARGE_HANDOFF    optional (both runs): the file step 1 writes and step 2 reads, default
///     deployments/charge-deposit.json; hand it from the first run to the second unchanged
///   source chain: NU54_CHARGE_USDC, NU54_CHARGE_WON (the won asset on StableNet), NU54_CHARGE_MAX_WON
///   StableNet: NU54_CHARGE_ASSET, NU54_CHARGE_ASSET_DECIMALS, NU54_CHARGE_ASSET_IS_COIN, NU54_CHARGE_LIMITS (five
///     comma-separated: per payout, per account a day, all a day, fast per payout, fast a day),
///     NU54_CHARGE_RATE_NAME (optional: also deploys the FixedRateProvider the quote server reads)
contract DeployCharge is DeployChecks {
    uint256 internal constant STABLENET = 8283;
    string internal constant HANDOFF = "deployments/charge-deposit.json";

    struct Shared {
        address deployer;
        ChargeGovernance.Keys keys;
        address treasury;
        uint256 rate;
        uint256 minWon;
        address poolDeployer;
        uint64 poolNonce;
    }

    /// What the deposit step read back from the deposit contract, handed to the pool step in a file.
    struct Handoff {
        uint256 chainId;
        address deposit;
        address pool;
        address poolDeployer;
        uint64 poolNonce;
        address won;
        uint256 wonChainId;
        uint256 minWon;
        uint256 minRate;
        uint256 maxRate;
        address quoter;
        address witness;
        address pauser;
        address[3] signers;
        address treasury;
    }

    function run() external returns (ChargeDeposit deposit, WonPool pool, FixedRateProvider rates) {
        if (block.chainid == STABLENET) (pool, rates) = _runPool();
        else deposit = _runDeposit();
    }

    function _runDeposit() private returns (ChargeDeposit deposit) {
        Shared memory shared = _shared();
        deposit = deployDeposit(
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
        string memory path = vm.envOr("NU54_CHARGE_HANDOFF", string(HANDOFF));
        vm.writeJson(handoffJson(handoffOf(deposit, shared.poolDeployer, shared.poolNonce)), path);
        console2.log("hand this file to the pool run on StableNet, unchanged:", path);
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
            origin: WonPool.Origin(0, address(0)) // the deposit contract of the file
        });
        Handoff memory handoff = parseHandoff(vm.readFile(vm.envOr("NU54_CHARGE_HANDOFF", string(HANDOFF))));
        return deployPool(shared, config, vm.envOr("NU54_CHARGE_RATE_NAME", string("")), handoff);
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
    }

    /// Reads the deposit contract back from the chain. Only the pool deployer and nonce are the run's inputs, and the
    /// pool address the deposit contract names was computed from them.
    function handoffOf(ChargeDeposit deposit, address poolDeployer, uint64 poolNonce)
        public
        view
        returns (Handoff memory h)
    {
        require(deposit.pool() == poolAddress(poolDeployer, poolNonce), "the deposit names another pool");
        h.chainId = deposit.chainId();
        h.deposit = address(deposit);
        h.pool = deposit.pool();
        h.poolDeployer = poolDeployer;
        h.poolNonce = poolNonce;
        h.won = deposit.won();
        h.wonChainId = deposit.wonChainId();
        h.minWon = deposit.minWon();
        h.minRate = deposit.minRate();
        h.maxRate = deposit.maxRate();
        h.quoter = deposit.quoter();
        h.witness = deposit.witness();
        h.pauser = deposit.pauser();
        h.signers = [deposit.signers(0), deposit.signers(1), deposit.signers(2)];
        h.treasury = deposit.treasury();
    }

    function handoffJson(Handoff memory h) public returns (string memory json) {
        string memory o = "charge deposit handoff";
        vm.serializeUint(o, "chainId", h.chainId);
        vm.serializeAddress(o, "deposit", h.deposit);
        vm.serializeAddress(o, "pool", h.pool);
        vm.serializeAddress(o, "poolDeployer", h.poolDeployer);
        vm.serializeUint(o, "poolNonce", h.poolNonce);
        vm.serializeAddress(o, "won", h.won);
        vm.serializeUint(o, "wonChainId", h.wonChainId);
        vm.serializeUint(o, "minWon", h.minWon);
        vm.serializeUint(o, "minRate", h.minRate);
        vm.serializeUint(o, "maxRate", h.maxRate);
        vm.serializeAddress(o, "quoter", h.quoter);
        vm.serializeAddress(o, "witness", h.witness);
        vm.serializeAddress(o, "pauser", h.pauser);
        address[] memory signers = new address[](3);
        (signers[0], signers[1], signers[2]) = (h.signers[0], h.signers[1], h.signers[2]);
        vm.serializeAddress(o, "signers", signers);
        json = vm.serializeAddress(o, "treasury", h.treasury);
    }

    function parseHandoff(string memory json) public pure returns (Handoff memory h) {
        h.chainId = vm.parseJsonUint(json, ".chainId");
        h.deposit = vm.parseJsonAddress(json, ".deposit");
        h.pool = vm.parseJsonAddress(json, ".pool");
        h.poolDeployer = vm.parseJsonAddress(json, ".poolDeployer");
        h.poolNonce = uint64(vm.parseJsonUint(json, ".poolNonce"));
        h.won = vm.parseJsonAddress(json, ".won");
        h.wonChainId = vm.parseJsonUint(json, ".wonChainId");
        h.minWon = vm.parseJsonUint(json, ".minWon");
        h.minRate = vm.parseJsonUint(json, ".minRate");
        h.maxRate = vm.parseJsonUint(json, ".maxRate");
        h.quoter = vm.parseJsonAddress(json, ".quoter");
        h.witness = vm.parseJsonAddress(json, ".witness");
        h.pauser = vm.parseJsonAddress(json, ".pauser");
        address[] memory signers = vm.parseJsonAddressArray(json, ".signers");
        require(signers.length == 3, "three signers in the file");
        h.signers = [signers[0], signers[1], signers[2]];
        h.treasury = vm.parseJsonAddress(json, ".treasury");
    }

    function deployPool(
        Shared memory shared,
        WonPool.Config memory config,
        string memory rateName,
        Handoff memory handoff
    ) public returns (WonPool pool, FixedRateProvider rates) {
        require(block.chainid == STABLENET, "not the StableNet test network");
        _checkRoles(shared);
        _matchHandoff(shared, config, handoff);
        config.origin = WonPool.Origin(handoff.chainId, handoff.deposit);
        address expected = handoff.pool;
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

    /// The pool pays what the deposit contract accepted: one quoter on both chains, the same keys that confirm, stop
    /// and sign, the same treasury, rate and minimum, and the won asset the deposit contract names. Only the relay
    /// belongs to the chain. Every value on the left was read from the deposit contract by step 1.
    function _matchHandoff(Shared memory shared, WonPool.Config memory config, Handoff memory h) private pure {
        ChargeGovernance.Keys memory k = shared.keys;
        require(h.wonChainId == STABLENET, "the deposit contract pays on another chain");
        require(h.quoter == k.quoter, "the quoter differs from the deposit contract's");
        require(
            h.witness == k.witness && h.pauser == k.pauser && h.signers[0] == k.signers[0]
                && h.signers[1] == k.signers[1] && h.signers[2] == k.signers[2],
            "the keys differ from the deposit contract's"
        );
        require(h.treasury == shared.treasury, "the treasury differs from the deposit contract's");
        require(
            h.minRate == shared.rate && h.maxRate == shared.rate && h.minWon == shared.minWon,
            "the rate or the minimum differs from the deposit contract's"
        );
        require(
            h.poolDeployer == shared.poolDeployer && h.poolNonce == shared.poolNonce,
            "the pool deployer or nonce differs from the deposit step's"
        );
        require(h.won == config.asset, "the won asset is not the one the deposit contract names");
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
