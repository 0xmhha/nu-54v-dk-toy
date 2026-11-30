// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Script, console2} from "forge-std/Script.sol";
import {TestToken3009} from "../src/test-token/TestToken3009.sol";
import {TestUSDC3009} from "../src/test-token/TestUSDC3009.sol";

/// Deploys the wallet's test tokens on one public test network: tUSDC, tUSDT and tKRWC. Each token has an owner of
/// its own, the only account that mints it; no two tokens share one, so one leaked owner key mints one token.
///   NU54_USDC_OWNER  the owner of tUSDC
///   NU54_USDT_OWNER  the owner of tUSDT
///   NU54_KRWC_OWNER  the owner of tKRWC
/// Refuses every chain that is not a test network of this product or the local sandbox, refuses an owner that is the
/// broadcasting account, and reads the owners back.
contract DeployTestTokens is Script {
    function refuseDeployerAsOwner(address broadcaster, address usdcOwner, address usdtOwner, address krwcOwner)
        public
        pure
    {
        require(
            broadcaster != usdcOwner && broadcaster != usdtOwner && broadcaster != krwcOwner,
            "a token owner is the deploying account"
        );
    }

    function run() external returns (TestUSDC3009 usdc, TestToken3009 usdt, TestToken3009 krwc) {
        require(
            block.chainid == 8283 || block.chainid == 11155111 || block.chainid == 84532 || block.chainid == 31337,
            "not a test network"
        );
        address usdcOwner = vm.envAddress("NU54_USDC_OWNER");
        address usdtOwner = vm.envAddress("NU54_USDT_OWNER");
        address krwcOwner = vm.envAddress("NU54_KRWC_OWNER");
        require(usdcOwner != usdtOwner && usdcOwner != krwcOwner && usdtOwner != krwcOwner, "token owners overlap");
        vm.startBroadcast();
        // The deploying account mints nothing: it is never a token's owner.
        (, address broadcaster,) = vm.readCallers();
        refuseDeployerAsOwner(broadcaster, usdcOwner, usdtOwner, krwcOwner);
        usdc = new TestUSDC3009(usdcOwner); // the one OrderEscrow and the board already know
        usdt = new TestToken3009(usdtOwner, "NU54 Test USDT", "tUSDT", 6);
        krwc = new TestToken3009(krwcOwner, "NU54 Test KRWC", "tKRWC", 18);
        vm.stopBroadcast();
        require(usdc.owner() == usdcOwner && usdt.owner() == usdtOwner && krwc.owner() == krwcOwner, "owner differs");
        console2.log("chainId", block.chainid);
        console2.log("tUSDC", address(usdc));
        console2.log("tUSDT", address(usdt));
        console2.log("tKRWC", address(krwc));
    }
}
