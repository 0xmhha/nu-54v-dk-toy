// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {console2} from "forge-std/Script.sol";
import {SettlementV2} from "../src/SettlementV2.sol";
import {DeployChecks} from "./DeployChecks.sol";

/// Deploys SettlementV2 on the StableNet test network and reads its roles back.
///   NU54_V2_DEPLOYER       the broadcasting account (keystore nu54-deploy-stablenet); holds no role afterwards
///   NU54_V2_ASSET          the dollar test token (tUSDC) the contract settles in; one of NU54_SYSTEM_TOKENS
///   NU54_USDC_OWNER        the owner tUSDC must report (the operator's usdc-owner account): a look-alike token
///                          deployed by anyone else is refused
///   NU54_V2_GOVERNOR       the governor seat: a multisig contract, never the deployer or the token's owner
///   NU54_V2_DIRECT         true to allow direct payments by owner payers
///   NU54_SEAT_CHECK        the SeatCheck (script/DeploySeatCheck.s.sol) the governor multisig sent `confirm()` to
///   NU54_SYSTEM_TOKENS     the test tokens deployed before (DeployTestTokens' log), comma-separated; the other
///                          NU54_SYSTEM_* (DeployChecks) are optional here. The governor shares no seat with them
///   NU54_ALLOW_KEY_SEATS   optional, local and test runs only: accept a key as the governor, ask no confirmation,
///                          and allow the deployed contracts to be left out
///
///   NU54_V2_DEPLOYER=0x… NU54_V2_ASSET=0x… NU54_V2_GOVERNOR=0x… NU54_V2_DIRECT=false NU54_SEAT_CHECK=0x… \
///   NU54_SYSTEM_TOKENS=0x…,0x…,0x… \
///     script/testnet-forge.sh script/DeploySettlementV2.s.sol deploy-stablenet
/// Merchants and payers are registered afterwards by the governor multisig.
contract DeploySettlementV2 is DeployChecks {
    struct Inputs {
        address deployer;
        address asset;
        address assetOwner;
        address governor;
        bool directEnabled;
        bool allowKeySeats;
        address seatCheck;
        System system;
    }

    function run() external returns (SettlementV2) {
        return deploy(
            Inputs({
                deployer: vm.envAddress("NU54_V2_DEPLOYER"),
                asset: vm.envAddress("NU54_V2_ASSET"),
                assetOwner: vm.envAddress("NU54_USDC_OWNER"),
                governor: vm.envAddress("NU54_V2_GOVERNOR"),
                directEnabled: vm.envBool("NU54_V2_DIRECT"),
                allowKeySeats: vm.envOr("NU54_ALLOW_KEY_SEATS", false),
                seatCheck: vm.envOr("NU54_SEAT_CHECK", address(0)),
                system: _systemFromEnv()
            })
        );
    }

    function deploy(Inputs memory input) public returns (SettlementV2 settlement) {
        require(block.chainid == 8283, "not the StableNet test network");
        require(input.deployer != address(0), "role missing");
        require(input.governor != input.deployer, "the governor is not the deployer");
        _seat(input.governor, input.allowKeySeats, input.seatCheck, "governor");
        // The dollar test token: six decimals and its list of trusted senders (it holds payouts to refusing accounts).
        require(input.asset.code.length != 0, "the asset has no code");
        require(
            uint256(_word(input.asset, abi.encodeWithSignature("decimals()"))) == 6,
            "the asset is not a 6-decimal dollar token"
        );
        require(
            _answers(input.asset, abi.encodeWithSignature("trustedSender(address)", address(0))),
            "the asset is not tUSDC"
        );
        // Any account can deploy a token of the same code: the asset must be the system's tUSDC, owned by the owner
        // this operator gave it.
        require(
            input.assetOwner != address(0) && _ownerOf(input.asset) == input.assetOwner,
            "the asset is not the expected tUSDC: its owner is not NU54_USDC_OWNER"
        );
        require(
            input.system.tokens.length == 0 || _contains(input.system.tokens, input.asset),
            "the asset is not one of NU54_SYSTEM_TOKENS"
        );
        // The governor against every seat of the system deployed so far, read from the chain.
        _requireSystem(input.system, input.allowKeySeats, false);
        Seat[] memory fresh = new Seat[](2);
        fresh[0] = Seat(input.governor, "SettlementV2 governor", THIS_RUN);
        fresh[1] = Seat(input.deployer, DEPLOYER, THIS_RUN);
        input.system.tokens = _append(input.system.tokens, input.asset);
        _refuseShared(fresh, _systemSeats(input.system), input.allowKeySeats);
        vm.startBroadcast(input.deployer);
        settlement = new SettlementV2(input.asset, input.governor, input.directEnabled);
        vm.stopBroadcast();
        // Read the roles back from the chain, not from the inputs.
        require(settlement.governor() == input.governor, "governor differs");
        require(settlement.pendingGovernor() == address(0), "a governor is nominated");
        require(settlement.asset() == input.asset, "asset differs");
        require(settlement.directEnabled() == input.directEnabled, "direct payments differ");
        console2.log("SettlementV2", address(settlement));
        console2.log("governor", settlement.governor());
    }
}
