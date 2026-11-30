// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {Test} from "forge-std/Test.sol";
import {ChargeHandler} from "./ChargeInvariant.t.sol";
import {ChargeDeposit} from "../src/charge/ChargeDeposit.sol";
import {ChargeGovernance} from "../src/charge/ChargeGovernance.sol";
import {WonPool} from "../src/charge/WonPool.sol";

/// Everything `ChargeHandler` drives, plus the paths of the fourth audit's fixes (design chapter 17): wallets the
/// token refuses and lets go again, refunds kept for such wallets and sent out later, two signers stopping
/// payouts, and two signers trying to seat a contract as a signer.
contract ChargeFixHandler is ChargeHandler {
    /// Every refund that was kept instead of sent, and every kept refund sent out since.
    uint256 public creditedEver;
    uint256 public creditWithdrawn;
    /// Two signers could not stop payouts, or their stop did not stop them.
    bool public pauseBroken;
    /// A contract was given a signer's seat.
    bool public deadSeat;

    /// The token refuses to credit one of the three wallets, as a block list does.
    function blockPayer(uint256 seed) external {
        toSource();
        vm.mockCallRevert(
            address(usdc), abi.encodeWithSignature("transfer(address,uint256)", payerAt(seed % 3)), "blocked account"
        );
    }

    /// The token takes every wallet again.
    function unblockPayers() external {
        vm.clearMockedCalls();
    }

    function refundToCreditOne(uint256 seed) external {
        if (ids.length == 0) return;
        bytes32 id = ids[seed % ids.length];
        toSource();
        address wallet = deposit.depositOf(id).payer;
        uint256 keptBefore = deposit.creditOf(wallet);
        try deposit.refundToCredit(id) {
            creditedEver += deposit.creditOf(wallet) - keptBefore;
        } catch {}
    }

    function withdrawCreditOne(uint256 seed) external {
        toSource();
        address wallet = payerAt(seed % 3);
        uint256 kept = deposit.creditOf(wallet);
        try deposit.withdrawCredit(wallet) {
            creditWithdrawn += kept;
        } catch {}
    }

    /// The two signers in their seats now stop payouts. That must work whenever payouts run.
    function pauseBySigners() external {
        toWon();
        bool wasPaused = pool.paysPaused();
        uint256 until = block.timestamp + 1 hours;
        bytes[2] memory signatures = two(pool, "pausePaysBySigners", bytes32(0), pool.pauseRound(), until);
        try pool.pausePaysBySigners(until, signatures) {
            if (wasPaused || !pool.paysPaused()) pauseBroken = true;
        } catch {
            if (!wasPaused) pauseBroken = true;
        }
    }

    /// Two signers propose a contract (the token, the pool or the deposit contract) for a signer's seat and
    /// try to apply it a day later.
    function seatAContract(uint256 seed) external {
        uint8 index = uint8(seed % 3);
        uint256 which = (seed / 3) % 2;
        ChargeGovernance target = onContract(which);
        address[3] memory contracts_ = [address(usdc), address(pool), address(deposit)];
        address to = contracts_[(seed / 6) % 3];
        bytes32 salt = bytes32(++salts);
        proposeOn(target, "setSigner", abi.encode(index, to), salt);
        vm.warp(block.timestamp + 24 hours);
        try target.setSigner(index, to, salt) {
            deadSeat = true;
        } catch {}
    }
}

/// @notice The sums of `ChargeSettlementInvariantTest` with refunds that are kept for a refused wallet, and the
/// guarantees the fixes add: kept money leaves only to its wallet, two signers can always stop payouts, and no
/// contract ever holds a signer's seat. The name ends in SettlementInvariantTest so the gas snapshot leaves it
/// out.
contract ChargeFixesSettlementInvariantTest is Test {
    ChargeFixHandler internal handler;
    ChargeDeposit internal deposit;
    WonPool internal pool;

    function setUp() public {
        handler = new ChargeFixHandler();
        handler.installSpender();
        (deposit, pool) = handler.contracts();
        bytes4[] memory selectors = new bytes4[](25);
        selectors[0] = handler.depositOne.selector;
        selectors[1] = handler.payOne.selector;
        selectors[2] = handler.payUnbacked.selector;
        selectors[3] = handler.completeOne.selector;
        selectors[4] = handler.contestOne.selector;
        selectors[5] = handler.answerOne.selector;
        selectors[6] = handler.refundOne.selector;
        selectors[7] = handler.spendOne.selector;
        selectors[8] = handler.sendStray.selector;
        selectors[9] = handler.wait.selector;
        selectors[10] = handler.narrow.selector;
        selectors[11] = handler.restore.selector;
        selectors[12] = handler.withdrawSome.selector;
        selectors[13] = handler.replaceSeat.selector;
        selectors[14] = handler.returnOther.selector;
        selectors[15] = handler.exitPropose.selector;
        selectors[16] = handler.exitCancel.selector;
        selectors[17] = handler.exitTake.selector;
        selectors[18] = handler.refill.selector;
        selectors[19] = handler.blockPayer.selector;
        selectors[20] = handler.unblockPayers.selector;
        selectors[21] = handler.refundToCreditOne.selector;
        selectors[22] = handler.withdrawCreditOne.selector;
        selectors[23] = handler.pauseBySigners.selector;
        selectors[24] = handler.seatAContract.selector;
        targetContract(address(handler));
        targetSelector(FuzzSelector({addr: address(handler), selectors: selectors}));
    }

    /// Every deposited USDC is refunded (sent or kept), spent, sent to the treasury by an exit, or still held for
    /// a completed or open deposit. Kept refunds are in the contract, counted apart from deposits and stray coins,
    /// and leave only to their own wallets.
    function invariant_everyDepositIsRefundedKeptSpentExitedOrHeld() public view {
        uint256 deposited;
        uint256 refunded;
        uint256 completed;
        uint256 open;
        for (uint256 i; i < handler.count(); ++i) {
            ChargeDeposit.Deposit memory record = deposit.depositOf(handler.ids(i));
            deposited += record.usdcAmount;
            if (record.state == ChargeDeposit.State.Refunded) {
                assertEq(record.left, 0);
                refunded += record.usdcAmount;
            } else if (record.state == ChargeDeposit.State.Deposited) {
                assertEq(record.left, record.usdcAmount);
                open += record.left;
            } else {
                if (record.state == ChargeDeposit.State.Contested) assertEq(record.left, record.usdcAmount);
                completed += record.left;
            }
        }
        assertFalse(handler.tookRefundable());
        assertEq(deposited, refunded + completed + handler.spent() + handler.exitedUsdc() + open);
        assertEq(deposit.totalHeld(), completed + open);
        assertEq(deposit.totalCredited(), handler.creditedEver() - handler.creditWithdrawn());
        uint256 kept;
        uint256 inWallets;
        for (uint256 i; i < 3; ++i) {
            kept += deposit.creditOf(handler.payerAt(i));
            inWallets += handler.usdcOf(handler.payerAt(i));
        }
        assertEq(kept, deposit.totalCredited());
        assertEq(handler.usdcOf(address(deposit)), deposit.totalHeld() + deposit.totalCredited() + handler.stray());
        assertEq(handler.treasuryUsdc(), handler.exitedUsdc(), "kept money never reaches the treasury");
        assertEq(handler.usdcOf(address(0x5E17)), handler.spent());
        assertEq(
            inWallets,
            handler.minted() - deposited + refunded - handler.creditedEver() + handler.creditWithdrawn(),
            "a wallet gets back exactly what was paid, sent at once or later"
        );
    }

    /// Two signers can stop payouts whenever they run, and nothing pays while they are stopped.
    function invariant_twoSignersAlwaysStopPayouts() public view {
        assertFalse(handler.pauseBroken());
        assertFalse(handler.stopBroken());
        assertFalse(handler.limitBroken());
    }

    /// No contract ever sits in a signer's seat, on either contract.
    function invariant_noContractIsASigner() public view {
        assertFalse(handler.deadSeat());
        for (uint256 i; i < 3; ++i) {
            assertEq(deposit.signers(i).code.length, 0);
            assertEq(pool.signers(i).code.length, 0);
        }
    }
}
