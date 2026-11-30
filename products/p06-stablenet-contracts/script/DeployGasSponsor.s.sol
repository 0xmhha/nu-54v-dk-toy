// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {console2} from "forge-std/Script.sol";
import {GasSponsor} from "../src/GasSponsor.sol";
import {OrderEscrow} from "../src/OrderEscrow.sol";
import {TestUSDC3009} from "../src/test-token/TestUSDC3009.sol";
import {DeployChecks} from "./DeployChecks.sol";

/// Deploys the contract that pays the gas of users' signed actions, for one or more stores. The owner seat is given
/// to the constructor, so the deploying account holds no seat at any moment. The setup (actions, relays, `endSetup`)
/// is the owner's: a multisig owner gets the exact transactions printed to send in this order, as one batch if the
/// wallet can; an owner that is a key (local and test runs) sends them in this run.
///   NU54_SPONSOR_OWNER   the owner seat (a multisig address); never the deployer, an escrow's governor or arbiter
///   NU54_SPONSOR_RELAY   a store's gas account (keystore nu54-sponsor-stablenet)
///   NU54_SPONSOR_RELAYS  optional, comma-separated: more gas accounts
///   NU54_ORDER_ESCROW    the OrderEscrow of a store
///   NU54_ORDER_ESCROWS   optional, comma-separated: the OrderEscrows of more stores
///   NU54_SEAT_CHECK      the SeatCheck (script/DeploySeatCheck.s.sol) the owner multisig sent `confirm()` to
///   NU54_ALLOW_KEY_SEATS optional, local and test runs only: accept a key as the owner, ask no confirmation
/// The broadcasting account (keystore nu54-deploy-stablenet) is the run's sender. The escrow's `resolve` is left out:
/// it asks for the arbiter itself. Once the setup has ended, a relay or an action is added only by
/// `scheduleRelay`/`scheduleActions` and a day's wait. The server refuses a sponsor whose setup is still open.
contract DeployGasSponsor is DeployChecks {
    struct Inputs {
        address deployer;
        address owner;
        address[] relays;
        address[] escrows;
        bool allowKeySeats;
        address seatCheck;
    }

    /// One transaction of the setup, sent by the owner.
    struct Call {
        address to;
        bytes data;
    }

    function run() external returns (GasSponsor sponsor) {
        address[] memory relays =
            _join(vm.envAddress("NU54_SPONSOR_RELAY"), vm.envOr("NU54_SPONSOR_RELAYS", ",", new address[](0)));
        address[] memory escrows =
            _join(vm.envAddress("NU54_ORDER_ESCROW"), vm.envOr("NU54_ORDER_ESCROWS", ",", new address[](0)));
        (sponsor,) = deploy(
            Inputs({
                deployer: msg.sender,
                owner: vm.envAddress("NU54_SPONSOR_OWNER"),
                relays: relays,
                escrows: escrows,
                allowKeySeats: vm.envOr("NU54_ALLOW_KEY_SEATS", false),
                seatCheck: vm.envOr("NU54_SEAT_CHECK", address(0))
            })
        );
    }

    /// The owner seat is a multisig contract that confirmed it can send; a key only when the run allows it (local and
    /// test runs).
    function checkOwner(address owner, bool allowKey, address seatCheck) public view {
        _seat(owner, allowKey, seatCheck, "sponsor owner");
    }

    function deploy(Inputs memory input) public returns (GasSponsor sponsor, Call[] memory setup) {
        require(block.chainid == 8283, "not the StableNet test network");
        checkOwner(input.owner, input.allowKeySeats, input.seatCheck);
        require(input.owner != address(0) && input.deployer != address(0) && input.relays.length != 0, "role missing");
        require(input.owner != input.deployer, "the owner is not the deployer");
        // The sponsor's seats (its owner and relays) against the escrows' seats (governor and arbiter).
        address[] memory seats = new address[](1 + input.relays.length + 2 * input.escrows.length);
        seats[0] = input.owner;
        for (uint256 i; i < input.relays.length; i++) {
            require(input.relays[i] != input.owner && input.relays[i] != input.deployer, "roles overlap");
            seats[1 + i] = input.relays[i];
        }
        for (uint256 i; i < input.escrows.length; i++) {
            OrderEscrow escrow = OrderEscrow(input.escrows[i]);
            // Only an OrderEscrow answers this view with its order lock type.
            require(
                _word(address(escrow), abi.encodeWithSignature("LOCK_TYPEHASH()"))
                    == keccak256("OrderLock(bytes32 quoteDigest,address confirmer)"),
                "an escrow target is not an OrderEscrow"
            );
            require(
                _answers(escrow.asset(), abi.encodeWithSignature("TRANSFER_WITH_AUTHORIZATION_TYPEHASH()")),
                "an escrow's token takes no signed transfer"
            );
            seats[1 + input.relays.length + 2 * i] = escrow.governor();
            seats[2 + input.relays.length + 2 * i] = escrow.arbiter();
        }
        _distinctFromEscrows(seats, 1 + input.relays.length);

        vm.broadcast(input.deployer);
        sponsor = new GasSponsor(input.owner);
        setup = setupCalls(sponsor, input);
        if (input.owner.code.length == 0) {
            // A key owner (local and test runs) sends its own setup now.
            vm.startBroadcast(input.owner);
            for (uint256 i; i < setup.length; i++) {
                (bool ok, bytes memory answer) = setup[i].to.call(setup[i].data);
                require(ok, string(answer));
            }
            vm.stopBroadcast();
            _readBack(sponsor, input);
        } else {
            require(sponsor.owner() == input.owner && sponsor.setupOpen(), "owner differs");
            console2.log("send these from the owner multisig in this order, as one batch if the wallet can;");
            console2.log("a relay's first sponsored call ends the setup, so the relays come after every action");
            for (uint256 i; i < setup.length; i++) {
                console2.log(setup[i].to);
                console2.logBytes(setup[i].data);
            }
        }
        console2.log("GasSponsor", address(sponsor));
    }

    /// The owner's setup: every escrow's actions and its token's signed transfer, then every relay, then `endSetup`.
    /// The relays come last: the first sponsored call that succeeds ends the setup, so a relay registered before the
    /// actions could end it halfway and leave the remaining actions to a day's wait.
    function setupCalls(GasSponsor sponsor, Inputs memory input) public view returns (Call[] memory calls) {
        calls = new Call[](input.relays.length + 2 * input.escrows.length + 1);
        uint256 n;
        bytes4[] memory transfer = new bytes4[](1);
        transfer[0] = TestUSDC3009.transferWithAuthorization.selector;
        for (uint256 i; i < input.escrows.length; i++) {
            calls[n++] = Call(
                address(sponsor),
                abi.encodeCall(GasSponsor.setActions, (input.escrows[i], escrowActions(), GasSponsor.Kind.SIGNED))
            );
            address token = OrderEscrow(input.escrows[i]).asset();
            calls[n++] = Call(
                address(sponsor), abi.encodeCall(GasSponsor.setActions, (token, transfer, GasSponsor.Kind.SIGNED))
            );
        }
        for (uint256 i; i < input.relays.length; i++) {
            calls[n++] = Call(address(sponsor), abi.encodeCall(GasSponsor.setRelay, (input.relays[i], true)));
        }
        calls[n] = Call(address(sponsor), abi.encodeCall(GasSponsor.endSetup, ()));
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
        require(sponsor.owner() == input.owner && sponsor.pendingOwner() == address(0), "owner differs");
        require(!sponsor.relays(input.owner) && !sponsor.relays(input.deployer), "a seat relays");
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

    /// The owner and the relays differ from every escrow's governor and arbiter. Two escrows of one
    /// operator share their governor and arbiter, so those are not compared with each other.
    function _distinctFromEscrows(address[] memory seats, uint256 firstEscrowSeat) private pure {
        for (uint256 i = firstEscrowSeat; i < seats.length; i++) {
            for (uint256 j; j < firstEscrowSeat; j++) {
                require(seats[i] != seats[j], "one address holds two seats");
            }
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
