// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Script, console2} from "forge-std/Script.sol";
import {SettlementV2} from "../src/SettlementV2.sol";

/// Deploys SettlementV2 on the StableNet test network and reads its roles back.
///   NU54_V2_DEPLOYER  the broadcasting account (keystore nu54-deploy-stablenet); holds no role afterwards
///   NU54_V2_ASSET     the dollar test token the contract settles in
///   NU54_V2_GOVERNOR  the governor seat: a multisig address, never the deployer
///   NU54_V2_DIRECT    true to allow direct payments by owner payers
///
///   NU54_V2_DEPLOYER=0x… NU54_V2_ASSET=0x… NU54_V2_GOVERNOR=0x… NU54_V2_DIRECT=false \
///     script/testnet-forge.sh script/DeploySettlementV2.s.sol deploy-stablenet
/// Merchants and payers are registered afterwards by the governor multisig.
contract DeploySettlementV2 is Script {
    struct Inputs {
        address deployer;
        address asset;
        address governor;
        bool directEnabled;
    }

    function run() external returns (SettlementV2) {
        return deploy(
            Inputs({
                deployer: vm.envAddress("NU54_V2_DEPLOYER"),
                asset: vm.envAddress("NU54_V2_ASSET"),
                governor: vm.envAddress("NU54_V2_GOVERNOR"),
                directEnabled: vm.envBool("NU54_V2_DIRECT")
            })
        );
    }

    function deploy(Inputs memory input) public returns (SettlementV2 settlement) {
        require(block.chainid == 8283, "not the StableNet test network");
        require(input.deployer != address(0) && input.governor != address(0), "role missing");
        require(input.governor != input.deployer, "the governor is not the deployer");
        require(input.asset.code.length != 0, "the asset has no code");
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
