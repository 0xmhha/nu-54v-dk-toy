// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {console2} from "forge-std/Script.sol";
import {DeployChecks} from "./DeployChecks.sol";
import {ChargeDeposit} from "../src/charge/ChargeDeposit.sol";
import {ChargeGovernance} from "../src/charge/ChargeGovernance.sol";
import {WonRedeem} from "../src/charge/WonRedeem.sol";
import {WonReturnVault} from "../src/charge/WonReturnVault.sol";

/// Deploys the reverse-swap pair (`WonReturnVault` on StableNet 8283 and `WonRedeem` on the source
/// chain such as Sepolia 11155111) for local dual-Anvil and testnet environments.
///
/// Step 1 (StableNet 8283): deploys `WonReturnVault`, verifies its keys/asset/sink back from chain,
/// and writes a handoff JSON file (`NU54_REDEEM_HANDOFF`, default `deployments/redeem-vault.json`).
/// Step 2 (Source chain / Sepolia 11155111): reads the handoff file, checks that all shared keys,
/// treasury and rate bounds match both the handoff AND the already-deployed `ChargeDeposit`, deploys
/// `WonRedeem`, and prints its `codehash` so 2-of-3 signers can call `ChargeDeposit.propose` /
/// `ChargeDeposit.setSpender(address(wonRedeem), address(wonRedeem).codehash, salt)`.
contract DeployRedeem is DeployChecks {
    uint256 internal constant STABLENET = 8283;
    string internal constant HANDOFF = "deployments/redeem-vault.json";

    struct Shared {
        address deployer;
        ChargeGovernance.Keys keys;
        address treasury;
        uint256 minRate;
        uint256 maxRate;
    }

    struct Handoff {
        uint256 sourceChainId;
        address vault;
        address asset;
        uint8 assetDecimals;
        address reserveSink;
        uint256 minWon;
        uint256 maxWon;
        uint256 minRate;
        uint256 maxRate;
        address quoter;
        address witness;
        address pauser;
        address[3] signers;
        address treasury;
    }

    function run() external returns (WonReturnVault vault, WonRedeem redeem) {
        if (block.chainid == STABLENET) vault = _runVault();
        else redeem = _runRedeem();
    }

    function _runVault() private returns (WonReturnVault vault) {
        Shared memory shared = _shared();
        vault = deployVault(
            shared,
            WonReturnVault.Config({
                asset: vm.envAddress("NU54_REDEEM_ASSET"),
                assetDecimals: uint8(vm.envUint("NU54_REDEEM_ASSET_DECIMALS")),
                reserveSink: vm.envAddress("NU54_REDEEM_RESERVE_SINK"),
                treasury: shared.treasury,
                chainId: block.chainid,
                minWon: vm.envUint("NU54_REDEEM_MIN_WON"),
                maxWon: vm.envUint("NU54_REDEEM_MAX_WON"),
                minRate: shared.minRate,
                maxRate: shared.maxRate
            })
        );
        string memory path = vm.envOr("NU54_REDEEM_HANDOFF", string(HANDOFF));
        vm.writeJson(handoffJson(handoffOf(vault)), path);
        console2.log("hand this file to the WonRedeem run on the source chain:", path);
    }

    function _runRedeem() private returns (WonRedeem redeem) {
        Shared memory shared = _shared();
        uint256[] memory lim = vm.envUint("NU54_REDEEM_USDC_LIMITS", ",");
        require(lim.length == 3, "three USDC limits: perTx, accountDaily, totalDaily");
        Handoff memory handoff = parseHandoff(vm.readFile(vm.envOr("NU54_REDEEM_HANDOFF", string(HANDOFF))));
        WonRedeem.Config memory config = WonRedeem.Config({
            chargeDeposit: vm.envAddress("NU54_REDEEM_CHARGE_DEPOSIT"),
            chainId: block.chainid,
            sourceChainId: handoff.sourceChainId,
            sourceVault: handoff.vault,
            treasury: shared.treasury,
            minRate: shared.minRate,
            maxRate: shared.maxRate,
            limits: WonRedeem.Limits({perTxMaxUsdc: lim[0], accountDailyUsdc: lim[1], totalDailyUsdc: lim[2]})
        });
        redeem = deployRedeem(shared, config, handoff);
    }

    function deployVault(Shared memory shared, WonReturnVault.Config memory config)
        public
        returns (WonReturnVault vault)
    {
        require(block.chainid == STABLENET, "WonReturnVault lives on StableNet (8283)");
        _checkRoles(shared);
        require(
            uint256(_word(config.asset, abi.encodeWithSignature("decimals()"))) == config.assetDecimals,
            "asset decimals differ"
        );
        vm.startBroadcast(shared.deployer);
        vault = new WonReturnVault(shared.keys, config);
        vm.stopBroadcast();
        _readBackKeys(vault, shared);
        require(vault.asset() == config.asset, "asset differs");
        require(vault.reserveSink() == config.reserveSink, "reserveSink differs");
        console2.log("WonReturnVault", address(vault));
    }

    function deployRedeem(Shared memory shared, WonRedeem.Config memory config, Handoff memory handoff)
        public
        returns (WonRedeem redeem)
    {
        require(block.chainid != STABLENET, "WonRedeem lives on the source chain");
        _checkRoles(shared);
        _matchHandoff(shared, config, handoff);
        _matchDeposit(shared, ChargeDeposit(config.chargeDeposit));
        vm.startBroadcast(shared.deployer);
        redeem = new WonRedeem(shared.keys, config);
        vm.stopBroadcast();
        _readBackKeys(redeem, shared);
        require(redeem.chargeDeposit() == config.chargeDeposit, "chargeDeposit differs");
        require(redeem.sourceVault() == handoff.vault, "sourceVault differs");
        require(redeem.sourceChainId() == handoff.sourceChainId, "sourceChainId differs");
        console2.log("WonRedeem", address(redeem));
        console2.logBytes32(address(redeem).codehash);
    }

    function handoffOf(WonReturnVault vault) public view returns (Handoff memory h) {
        h.sourceChainId = vault.chainId();
        h.vault = address(vault);
        h.asset = vault.asset();
        h.assetDecimals = vault.assetDecimals();
        h.reserveSink = vault.reserveSink();
        h.minWon = vault.minWon();
        h.maxWon = vault.maxWon();
        h.minRate = vault.minRate();
        h.maxRate = vault.maxRate();
        h.quoter = vault.quoter();
        h.witness = vault.witness();
        h.pauser = vault.pauser();
        h.signers = [vault.signers(0), vault.signers(1), vault.signers(2)];
        h.treasury = vault.treasury();
    }

    function handoffJson(Handoff memory h) public returns (string memory json) {
        string memory o = "redeem vault handoff";
        vm.serializeUint(o, "sourceChainId", h.sourceChainId);
        vm.serializeAddress(o, "vault", h.vault);
        vm.serializeAddress(o, "asset", h.asset);
        vm.serializeUint(o, "assetDecimals", h.assetDecimals);
        vm.serializeAddress(o, "reserveSink", h.reserveSink);
        vm.serializeUint(o, "minWon", h.minWon);
        vm.serializeUint(o, "maxWon", h.maxWon);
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
        h.sourceChainId = vm.parseJsonUint(json, ".sourceChainId");
        h.vault = vm.parseJsonAddress(json, ".vault");
        h.asset = vm.parseJsonAddress(json, ".asset");
        h.assetDecimals = uint8(vm.parseJsonUint(json, ".assetDecimals"));
        h.reserveSink = vm.parseJsonAddress(json, ".reserveSink");
        h.minWon = vm.parseJsonUint(json, ".minWon");
        h.maxWon = vm.parseJsonUint(json, ".maxWon");
        h.minRate = vm.parseJsonUint(json, ".minRate");
        h.maxRate = vm.parseJsonUint(json, ".maxRate");
        h.quoter = vm.parseJsonAddress(json, ".quoter");
        h.witness = vm.parseJsonAddress(json, ".witness");
        h.pauser = vm.parseJsonAddress(json, ".pauser");
        address[] memory signers = vm.parseJsonAddressArray(json, ".signers");
        require(signers.length == 3, "three signers in handoff");
        h.signers = [signers[0], signers[1], signers[2]];
        h.treasury = vm.parseJsonAddress(json, ".treasury");
    }

    function _matchHandoff(Shared memory shared, WonRedeem.Config memory config, Handoff memory h) private pure {
        ChargeGovernance.Keys memory k = shared.keys;
        require(h.sourceChainId == STABLENET, "vault must be on StableNet");
        require(h.vault != address(0) && config.sourceVault == h.vault, "sourceVault differs from handoff");
        require(config.sourceChainId == h.sourceChainId, "sourceChainId differs from handoff");
        require(h.quoter == k.quoter && h.witness == k.witness && h.pauser == k.pauser, "keys differ from vault");
        require(
            h.signers[0] == k.signers[0] && h.signers[1] == k.signers[1] && h.signers[2] == k.signers[2],
            "signers differ from vault"
        );
        require(h.treasury == shared.treasury, "treasury differs from vault");
        require(h.minRate == shared.minRate && h.maxRate == shared.maxRate, "rates differ from vault");
    }

    function _matchDeposit(Shared memory shared, ChargeDeposit deposit) private view {
        require(address(deposit).code.length != 0, "chargeDeposit has no code");
        require(deposit.chainId() == block.chainid, "chargeDeposit chain differs");
        require(deposit.wonChainId() == STABLENET, "chargeDeposit wonChainId differs");
        require(deposit.treasury() == shared.treasury, "treasury differs from ChargeDeposit");
    }

    function _shared() private view returns (Shared memory shared) {
        shared.deployer = vm.envAddress("NU54_REDEEM_DEPLOYER");
        shared.keys = ChargeGovernance.Keys({
            relay: vm.envAddress("NU54_REDEEM_RELAY"),
            quoter: vm.envAddress("NU54_REDEEM_QUOTER"),
            witness: vm.envAddress("NU54_REDEEM_WITNESS"),
            pauser: vm.envAddress("NU54_REDEEM_PAUSER"),
            signers: [
                vm.envAddress("NU54_REDEEM_SIGNER_0"),
                vm.envAddress("NU54_REDEEM_SIGNER_1"),
                vm.envAddress("NU54_REDEEM_SIGNER_2")
            ]
        });
        shared.treasury = vm.envAddress("NU54_REDEEM_TREASURY");
        uint256 rate = vm.envOr("NU54_REDEEM_RATE", uint256(0));
        shared.minRate = rate != 0 ? rate : vm.envUint("NU54_REDEEM_MIN_RATE");
        shared.maxRate = rate != 0 ? rate : vm.envUint("NU54_REDEEM_MAX_RATE");
    }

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
        require(target.minRate() == shared.minRate && target.maxRate() == shared.maxRate, "rate differs");
    }
}
