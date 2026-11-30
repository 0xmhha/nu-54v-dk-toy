// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Script, console2} from "forge-std/Script.sol";
import {GasSponsor} from "../src/GasSponsor.sol";
import {OrderEscrow} from "../src/OrderEscrow.sol";
import {TestUSDC3009} from "../src/test-token/TestUSDC3009.sol";

/// Deploys the contract that pays the gas of users' signed actions, lists what it may run for one or more
/// stores, ends its setup and reads the lists back.
///   NU54_SPONSOR_OWNER     the owner seat (a multisig address); it keeps the lists
///   NU54_SPONSOR_RELAY     a store's gas account (keystore nu54-sponsor-stablenet)
///   NU54_SPONSOR_RELAYS    optional, comma-separated: more gas accounts
///   NU54_ORDER_ESCROW      the OrderEscrow of a store
///   NU54_ORDER_ESCROWS     optional, comma-separated: the OrderEscrows of more stores
///   NU54_SPONSOR_DEPLOYER  optional: the broadcasting account (keystore nu54-deploy-stablenet). It sets the lists
///                          during the setup and nominates the owner, who accepts with `acceptOwnership`. Without
///                          it the owner itself broadcasts, which works only for an owner that is a key.
/// The escrow's `resolve` is left out: it asks for the arbiter itself. Once the setup has ended, a relay or an
/// action is added only by `scheduleRelay`/`scheduleActions` and a day's wait.
contract DeployGasSponsor is Script {
    struct Inputs {
        address deployer;
        address owner;
        address[] relays;
        address[] escrows;
    }

    function run() external returns (GasSponsor sponsor) {
        address owner = vm.envAddress("NU54_SPONSOR_OWNER");
        address[] memory relays =
            _join(vm.envAddress("NU54_SPONSOR_RELAY"), vm.envOr("NU54_SPONSOR_RELAYS", ",", new address[](0)));
        address[] memory escrows =
            _join(vm.envAddress("NU54_ORDER_ESCROW"), vm.envOr("NU54_ORDER_ESCROWS", ",", new address[](0)));
        return deploy(Inputs(vm.envOr("NU54_SPONSOR_DEPLOYER", owner), owner, relays, escrows));
    }

    function deploy(Inputs memory input) public returns (GasSponsor sponsor) {
        require(block.chainid == 8283, "not the StableNet test network");
        require(input.owner != address(0) && input.deployer != address(0) && input.relays.length != 0, "role missing");
        for (uint256 i; i < input.relays.length; i++) {
            require(input.relays[i] != input.owner && input.relays[i] != input.deployer, "roles overlap");
        }
        vm.startBroadcast(input.deployer);
        sponsor = new GasSponsor(input.deployer);
        for (uint256 i; i < input.relays.length; i++) {
            sponsor.setRelay(input.relays[i], true);
        }
        bytes4[] memory transfer = new bytes4[](1);
        transfer[0] = TestUSDC3009.transferWithAuthorization.selector;
        for (uint256 i; i < input.escrows.length; i++) {
            OrderEscrow escrow = OrderEscrow(input.escrows[i]);
            sponsor.setActions(address(escrow), escrowActions(), GasSponsor.Kind.SIGNED);
            sponsor.setActions(escrow.asset(), transfer, GasSponsor.Kind.SIGNED);
        }
        if (input.owner != input.deployer) sponsor.nominateOwner(input.owner);
        sponsor.endSetup();
        vm.stopBroadcast();
        _readBack(sponsor, input);
        console2.log("GasSponsor", address(sponsor));
    }

    function escrowActions() public pure returns (bytes4[] memory list) {
        list = new bytes4[](9);
        list[0] = OrderEscrow.lock.selector;
        list[1] = OrderEscrow.markDelivered.selector;
        list[2] = OrderEscrow.release.selector;
        list[3] = OrderEscrow.withdrawDispute.selector;
        list[4] = OrderEscrow.dispute.selector;
        list[5] = OrderEscrow.refundExpiredDispute.selector;
        list[6] = OrderEscrow.cancel.selector;
        list[7] = OrderEscrow.refundUndelivered.selector;
        list[8] = OrderEscrow.claimBatch.selector;
    }

    function _readBack(GasSponsor sponsor, Inputs memory input) private view {
        require(!sponsor.setupOpen(), "setup still open");
        if (input.owner == input.deployer) {
            require(sponsor.owner() == input.owner, "owner differs");
        } else {
            require(sponsor.owner() == input.deployer && sponsor.pendingOwner() == input.owner, "owner not nominated");
        }
        require(!sponsor.relays(input.owner), "the owner relays");
        for (uint256 i; i < input.relays.length; i++) {
            require(sponsor.relays(input.relays[i]), "relay missing");
        }
        bytes4[] memory list = escrowActions();
        for (uint256 i; i < input.escrows.length; i++) {
            for (uint256 j; j < list.length; j++) {
                require(sponsor.actions(input.escrows[i], list[j]) == GasSponsor.Kind.SIGNED, "action missing");
            }
            require(
                sponsor.actions(input.escrows[i], OrderEscrow.resolve.selector) == GasSponsor.Kind.NONE,
                "resolve listed"
            );
        }
    }

    function _join(address first, address[] memory more) private pure returns (address[] memory list) {
        list = new address[](more.length + 1);
        list[0] = first;
        for (uint256 i; i < more.length; i++) {
            list[i + 1] = more[i];
        }
    }
}
