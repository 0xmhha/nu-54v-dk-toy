// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {PaymentTypesV2 as Types} from "./PaymentTypesV2.sol";
import {DelayedChanges} from "./governance/DelayedChanges.sol";

interface IAuthorizedToken {
    function balanceOf(address account) external view returns (uint256);
    function transfer(address to, uint256 amount) external returns (bool);
    function receiveWithAuthorization(
        address from,
        address to,
        uint256 value,
        uint256 validAfter,
        uint256 validBefore,
        bytes32 nonce,
        uint8 v,
        bytes32 r,
        bytes32 s
    ) external;
}

/// @title Purchase protection for one order at a time.
/// @notice An order's amount enters this contract only when the order is paid. It leaves to the
/// merchant after the buyer confirms receipt, or when the merchant claims it after the
/// confirmation window. It goes back to the paying account when the order is cancelled or never
/// delivered. A buyer's deposits into their own wallet account never touch this contract.
///
/// One wallet signature pays: the token authorization's nonce commits to the merchant quote and
/// to the phone key that may later confirm or dispute, so neither can be swapped by a relay.
///
/// A new merchant is configured at once. A change of an existing merchant, of the arbiter and of the governor is
/// scheduled first and takes effect a day later (`CHANGE_DELAY`), within three days (`CHANGE_WINDOW`). Until then the
/// governor, or the merchant's current signer by signature, cancels a change of that merchant. Each order keeps the
/// store key it was paid under, so a change never moves an order that already exists.
contract OrderEscrow {
    using DelayedChanges for DelayedChanges.Book;

    enum State {
        None,
        Locked,
        Delivered,
        Disputed,
        Paid,
        Refunded
    }

    enum SkipReason {
        None,
        Unknown,
        NotDelivered,
        WindowOpen,
        Disputed,
        Settled,
        OtherBeneficiary
    }

    enum Payout {
        Receipt,
        Claim,
        Arbiter,
        DisputeWithdrawn
    }

    enum Refund {
        Store,
        Undelivered,
        Arbiter,
        DisputeExpired
    }

    struct Merchant {
        address signer;
        address beneficiary;
        uint64 keyVersion;
        uint64 beneficiaryVersion;
        uint32 confirmWindow;
        uint32 deliveryWindow;
        bool active;
    }

    /// @dev The windows and the beneficiary are fixed when the order is paid, so a later change
    /// of the merchant settings never moves the terms of an order that already exists.
    struct Order {
        address payer;
        address beneficiary;
        address confirmer;
        uint256 amount;
        uint64 deliverBy;
        uint64 claimableAt; // 0 until delivered
        uint64 resolveBy; // 0 until disputed
        uint32 confirmWindow;
        State state;
    }

    uint256 public constant CHAIN_ID = 8283;
    uint32 public constant MIN_WINDOW = 1 hours;
    uint32 public constant MAX_WINDOW = 60 days;
    /// @notice The operator has this long to settle a dispute; after it the buyer gets the money back.
    uint32 public constant DISPUTE_WINDOW = 14 days;
    uint256 public constant MAX_BATCH = 100;
    uint8 private constant ESCROW = 1;
    uint256 private constant HALF_ORDER = 0x7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a0;

    bytes32 public constant LOCK_TYPEHASH = keccak256("OrderLock(bytes32 quoteDigest,address confirmer)");
    // The store's actions name the order state they act on, so a signature made in one state (a cancel before the
    // delivery, a cancel before the dispute) is refused once the order has moved on.
    bytes32 public constant DELIVERY_TYPEHASH =
        keccak256("OrderDelivered(bytes32 merchantId,bytes32 orderId,uint8 state)");
    bytes32 public constant CANCEL_TYPEHASH = keccak256("OrderCancel(bytes32 merchantId,bytes32 orderId,uint8 state)");
    // The buyer's actions name the delivery they answer, so nothing signed before the delivered mark,
    // or for another one, can be used. Giving up a dispute is its own action.
    bytes32 public constant RECEIPT_TYPEHASH =
        keccak256("OrderReceipt(bytes32 merchantId,bytes32 orderId,uint64 claimableAt)");
    bytes32 public constant DISPUTE_TYPEHASH =
        keccak256("OrderDispute(bytes32 merchantId,bytes32 orderId,uint64 claimableAt)");
    bytes32 public constant WITHDRAW_DISPUTE_TYPEHASH =
        keccak256("OrderDisputeWithdraw(bytes32 merchantId,bytes32 orderId,uint64 claimableAt)");

    uint64 public constant CHANGE_DELAY = DelayedChanges.DELAY;
    uint64 public constant CHANGE_WINDOW = DelayedChanges.WINDOW;
    bytes32 public constant CONFIGURE_MERCHANT = keccak256("configureMerchant");
    bytes32 public constant SET_ARBITER = keccak256("setArbiter");
    bytes32 public constant SET_GOVERNOR = keccak256("setGovernor");
    /// @notice What a merchant's current signer signs to stop a change of its own merchant.
    bytes32 public constant CHANGE_CANCEL_TYPEHASH = keccak256("ChangeCancel(bytes32 changeId)");
    bytes32 public constant RECOVER_SURPLUS = keccak256("recoverSurplus");
    /// @notice What an account signs to send its credited money to another address.
    bytes32 public constant CLAIMABLE_WITHDRAWAL_TYPEHASH =
        keccak256("ClaimableWithdrawal(address account,address to,uint256 nonce,uint64 validUntil)");

    address public immutable asset;
    address public arbiter;
    uint256 public totalHeld;
    bool private entered;

    mapping(bytes32 => Merchant) public merchants;
    mapping(bytes32 => mapping(bytes32 => Order)) public orders;
    // Appended after the earlier variables so their slots stay where they were.
    address public governor;
    address public pendingGovernor;
    DelayedChanges.Book private changes;
    /// @notice The store key an order was paid under; only it marks the order delivered or cancels it.
    mapping(bytes32 => mapping(bytes32 => address)) public orderSigner;
    /// @notice Money of closed orders that the token refused to send to its account; the account withdraws it.
    mapping(address => uint256) public claimable;
    uint256 public totalClaimable;
    mapping(address => uint256) public claimableNonce;
    /// @dev Set only while `closeOrCredit` runs its call: a refused payout is then credited instead of reverting.
    bool private transient crediting;

    event MerchantConfigured(
        bytes32 indexed merchantId,
        address signer,
        address beneficiary,
        uint64 keyVersion,
        uint64 beneficiaryVersion,
        uint32 confirmWindow,
        uint32 deliveryWindow
    );
    event MerchantActive(bytes32 indexed merchantId, bool active);
    event ArbiterChanged(address indexed arbiter);
    event OrderLocked(
        bytes32 indexed merchantId,
        bytes32 indexed orderId,
        address indexed payer,
        address beneficiary,
        address confirmer,
        uint256 amount,
        uint64 deliverBy,
        uint32 confirmWindow,
        bytes32 quoteDigest
    );
    event OrderDelivered(bytes32 indexed merchantId, bytes32 indexed orderId, uint64 claimableAt);
    event OrderDisputed(bytes32 indexed merchantId, bytes32 indexed orderId, uint64 resolveBy);
    event OrderReleased(
        bytes32 indexed merchantId, bytes32 indexed orderId, address beneficiary, uint256 amount, Payout reason
    );
    event OrderCancelled(
        bytes32 indexed merchantId, bytes32 indexed orderId, address payer, uint256 amount, Refund reason
    );
    event ClaimSkipped(bytes32 indexed merchantId, bytes32 indexed orderId, SkipReason reason);
    /// @notice Follows the order's OrderReleased or OrderCancelled when the token refused the transfer: the amount
    /// waits in `claimable[account]`.
    event OrderCredited(bytes32 indexed merchantId, bytes32 indexed orderId, address account, uint256 amount);
    event ClaimableWithdrawn(address indexed account, address indexed to, uint256 amount);
    event SurplusRecovered(address indexed to, uint256 amount);
    /// @notice `subject` is the merchant the change is about, zero for the arbiter and the governor. `arguments` are
    /// the arguments of the applying function, ABI-encoded.
    event ChangeScheduled(
        bytes32 indexed changeId,
        bytes32 indexed kind,
        bytes32 indexed subject,
        bytes arguments,
        uint64 readyAt,
        uint64 lapsesAt
    );
    event ChangeCancelled(bytes32 indexed changeId, address by);
    event ChangeApplied(bytes32 indexed changeId);
    event GovernorNominated(address indexed next, bytes32 changeId);
    event GovernorChanged(address indexed previous, address indexed next);

    error WrongDomain();
    error Unauthorized();
    error InvalidParameters();
    error InvalidMerchant();
    error InvalidQuote();
    error InvalidSignature();
    error InvalidTime();
    error InvalidState();
    error OrderAlreadyPaid();
    error TokenTransferFailed();
    error TokenBalanceMismatch();
    error Reentered();

    constructor(address asset_, address governor_, address arbiter_) {
        if (block.chainid != CHAIN_ID) revert WrongDomain();
        if (asset_.code.length == 0 || governor_ == address(0) || arbiter_ == address(0)) revert InvalidParameters();
        asset = asset_;
        governor = governor_;
        arbiter = arbiter_;
        emit ArbiterChanged(arbiter_);
        emit GovernorChanged(address(0), governor_);
    }

    modifier onlyGovernor() {
        if (msg.sender != governor) revert Unauthorized();
        _;
    }

    modifier guarded() {
        if (entered) revert Reentered();
        entered = true;
        _;
        entered = false;
    }

    // ---- settings ----

    /// @notice Starts the day's wait of a new arbiter. The arbiter it replaces cannot stop it.
    function scheduleArbiter(address next) external onlyGovernor returns (bytes32 changeId) {
        if (next == address(0)) revert InvalidParameters();
        return _schedule(SET_ARBITER, 0, abi.encode(next));
    }

    /// @notice Applies an arbiter change scheduled at least `CHANGE_DELAY` earlier.
    function setArbiter(address next) external onlyGovernor {
        if (next == address(0)) revert InvalidParameters();
        _apply(SET_ARBITER, abi.encode(next));
        arbiter = next;
        emit ArbiterChanged(next);
    }

    /// @notice Starts the day's wait of a change of an existing merchant, with the arguments `configureMerchant`
    /// will be called with.
    function scheduleMerchantConfiguration(
        bytes32 merchantId,
        address signer,
        address beneficiary,
        uint32 confirmWindow,
        uint32 deliveryWindow
    ) external onlyGovernor returns (bytes32 changeId) {
        _checkConfiguration(merchantId, signer, beneficiary, confirmWindow, deliveryWindow);
        if (merchants[merchantId].signer == address(0)) revert InvalidMerchant();
        return _schedule(
            CONFIGURE_MERCHANT, merchantId, abi.encode(merchantId, signer, beneficiary, confirmWindow, deliveryWindow)
        );
    }

    /// @notice Registers a merchant at once, or applies a change of an existing one scheduled at least
    /// `CHANGE_DELAY` earlier with the same arguments. Existing orders keep their terms and their store key.
    function configureMerchant(
        bytes32 merchantId,
        address signer,
        address beneficiary,
        uint32 confirmWindow,
        uint32 deliveryWindow
    ) external onlyGovernor {
        _checkConfiguration(merchantId, signer, beneficiary, confirmWindow, deliveryWindow);
        Merchant storage merchant = merchants[merchantId];
        if (merchant.signer == address(0)) {
            merchant.active = true;
        } else {
            _apply(CONFIGURE_MERCHANT, abi.encode(merchantId, signer, beneficiary, confirmWindow, deliveryWindow));
        }
        if (merchant.signer != signer) merchant.keyVersion += 1;
        if (merchant.beneficiary != beneficiary) merchant.beneficiaryVersion += 1;
        merchant.signer = signer;
        merchant.beneficiary = beneficiary;
        merchant.confirmWindow = confirmWindow;
        merchant.deliveryWindow = deliveryWindow;
        emit MerchantConfigured(
            merchantId,
            signer,
            beneficiary,
            merchant.keyVersion,
            merchant.beneficiaryVersion,
            confirmWindow,
            deliveryWindow
        );
    }

    /// @notice Stops new orders only. Orders already paid can still be delivered, claimed or refunded.
    function setMerchantActive(bytes32 merchantId, bool active) external onlyGovernor {
        if (merchants[merchantId].signer == address(0)) revert InvalidMerchant();
        merchants[merchantId].active = active;
        emit MerchantActive(merchantId, active);
    }

    // ---- the governor seat and waiting changes ----

    /// @notice Names the next governor. It takes the seat itself by `acceptGovernor` from `CHANGE_DELAY` later,
    /// within `CHANGE_WINDOW`, so a mistyped address never locks the contract. A new nomination replaces one that
    /// waits.
    function nominateGovernor(address next) external onlyGovernor returns (bytes32 changeId) {
        if (next == address(0) || next == governor) revert InvalidParameters();
        address previous = pendingGovernor;
        if (previous != address(0)) changes.drop(_governorKey(previous));
        pendingGovernor = next;
        changeId = _schedule(SET_GOVERNOR, 0, abi.encode(next));
        emit GovernorNominated(next, changeId);
    }

    function acceptGovernor() external {
        address next = pendingGovernor;
        if (next == address(0) || msg.sender != next) revert Unauthorized();
        emit ChangeApplied(changes.consume(_governorKey(next)));
        emit GovernorChanged(governor, next);
        governor = next;
        pendingGovernor = address(0);
    }

    /// @notice The governor stops any waiting change, its own nomination included.
    function cancelChange(bytes32 changeId) external onlyGovernor {
        _cancel(changeId);
    }

    /// @notice The current signer of the merchant a change is about stops it by signing `changeCancelDigest`.
    /// Anyone may send it.
    function cancelChangeBySignature(bytes32 changeId, bytes calldata signature) external {
        (bool waits, bytes32 merchantId) = changes.subjectOf(changeId);
        if (!waits) revert DelayedChanges.ChangeNotScheduled();
        if (merchantId == 0) revert Unauthorized();
        if (_recover(changeCancelDigest(changeId), signature) != merchants[merchantId].signer) {
            revert InvalidSignature();
        }
        _cancel(changeId);
    }

    /// @notice The id and ready time of the waiting change of this kind and these ABI-encoded arguments; zeros if
    /// none waits.
    function pendingChange(bytes32 kind, bytes calldata arguments)
        external
        view
        returns (bytes32 changeId, uint64 readyAt)
    {
        return changes.status(DelayedChanges.keyOf(kind, arguments));
    }

    // ---- digests ----

    function domainSeparator() public view returns (bytes32) {
        return Types.domain(block.chainid, address(this));
    }

    function quoteDigest(Types.MerchantQuote calldata quote) public view returns (bytes32) {
        return Types.quoteDigest(domainSeparator(), quote);
    }

    /// @notice The token authorization nonce the wallet signs for this quote and phone key.
    function lockNonce(Types.MerchantQuote calldata quote, address confirmer) public view returns (bytes32) {
        return keccak256(abi.encode(LOCK_TYPEHASH, quoteDigest(quote), confirmer));
    }

    /// @notice What the store signs now for this order: the digest names the order's current state. An order that
    /// does not exist yet counts as Locked, the first state the store acts on.
    function actionDigest(bytes32 typehash, bytes32 merchantId, bytes32 orderId) public view returns (bytes32) {
        State current = orders[merchantId][orderId].state;
        return storeActionDigest(typehash, merchantId, orderId, current == State.None ? State.Locked : current);
    }

    function storeActionDigest(bytes32 typehash, bytes32 merchantId, bytes32 orderId, State state)
        public
        view
        returns (bytes32)
    {
        return Types.digest(domainSeparator(), keccak256(abi.encode(typehash, merchantId, orderId, uint8(state))));
    }

    function claimableWithdrawalDigest(address account, address to, uint64 validUntil) public view returns (bytes32) {
        return Types.digest(
            domainSeparator(),
            keccak256(abi.encode(CLAIMABLE_WITHDRAWAL_TYPEHASH, account, to, claimableNonce[account], validUntil))
        );
    }

    function changeCancelDigest(bytes32 changeId) public view returns (bytes32) {
        return Types.digest(domainSeparator(), keccak256(abi.encode(CHANGE_CANCEL_TYPEHASH, changeId)));
    }

    function buyerDigest(bytes32 typehash, bytes32 merchantId, bytes32 orderId) public view returns (bytes32) {
        uint64 claimableAt = orders[merchantId][orderId].claimableAt;
        return Types.digest(domainSeparator(), keccak256(abi.encode(typehash, merchantId, orderId, claimableAt)));
    }

    // ---- order life ----

    /// @notice Pays an order into escrow. Anyone may submit it and pay the gas.
    function lock(
        Types.MerchantQuote calldata quote,
        address confirmer,
        bytes calldata merchantSignature,
        bytes calldata payerSignature
    ) external guarded {
        bytes32 hash = _checkQuote(quote, confirmer, merchantSignature);
        Merchant storage merchant = merchants[quote.merchantId];
        uint64 deliverBy = _now() + merchant.deliveryWindow;
        orders[quote.merchantId][quote.orderId] = Order({
            payer: quote.payer,
            beneficiary: quote.beneficiary,
            confirmer: confirmer,
            amount: quote.amount,
            deliverBy: deliverBy,
            claimableAt: 0,
            resolveBy: 0,
            confirmWindow: merchant.confirmWindow,
            state: State.Locked
        });
        orderSigner[quote.merchantId][quote.orderId] = merchant.signer;
        totalHeld += quote.amount;
        _pull(quote, keccak256(abi.encode(LOCK_TYPEHASH, hash, confirmer)), payerSignature);
        emit OrderLocked(
            quote.merchantId,
            quote.orderId,
            quote.payer,
            quote.beneficiary,
            confirmer,
            quote.amount,
            deliverBy,
            merchant.confirmWindow,
            hash
        );
    }

    /// @notice The store hands over the goods. The confirmation window starts here, not at payment.
    function markDelivered(bytes32 merchantId, bytes32 orderId, bytes calldata signature) external guarded {
        Order storage order = orders[merchantId][orderId];
        if (order.state != State.Locked) revert InvalidState();
        if (_now() >= order.deliverBy) revert InvalidTime();
        _checkMerchantAction(DELIVERY_TYPEHASH, merchantId, orderId, signature);
        order.state = State.Delivered;
        order.claimableAt = _now() + order.confirmWindow;
        emit OrderDelivered(merchantId, orderId, order.claimableAt);
    }

    /// @notice The buyer confirms receipt. Final: the merchant is paid and nothing can be cancelled.
    function release(bytes32 merchantId, bytes32 orderId, bytes calldata signature) external guarded {
        Order storage order = orders[merchantId][orderId];
        if (order.state != State.Delivered) revert InvalidState();
        _checkBuyerAction(order, RECEIPT_TYPEHASH, merchantId, orderId, signature);
        _pay(order, merchantId, orderId, Payout.Receipt);
    }

    /// @notice The buyer gives up a dispute and pays. A receipt signed earlier does not do this.
    function withdrawDispute(bytes32 merchantId, bytes32 orderId, bytes calldata signature) external guarded {
        Order storage order = orders[merchantId][orderId];
        if (order.state != State.Disputed) revert InvalidState();
        _checkBuyerAction(order, WITHDRAW_DISPUTE_TYPEHASH, merchantId, orderId, signature);
        _pay(order, merchantId, orderId, Payout.DisputeWithdrawn);
    }

    /// @notice The buyer says the goods did not arrive. Only before the merchant may claim.
    function dispute(bytes32 merchantId, bytes32 orderId, bytes calldata signature) external guarded {
        Order storage order = orders[merchantId][orderId];
        if (order.state != State.Delivered) revert InvalidState();
        if (_now() >= order.claimableAt) revert InvalidTime();
        _checkBuyerAction(order, DISPUTE_TYPEHASH, merchantId, orderId, signature);
        order.state = State.Disputed;
        order.resolveBy = _now() + DISPUTE_WINDOW;
        emit OrderDisputed(merchantId, orderId, order.resolveBy);
    }

    /// @notice The operator settles a disputed order before its deadline.
    function resolve(bytes32 merchantId, bytes32 orderId, bool payMerchant) external guarded {
        if (msg.sender != arbiter) revert Unauthorized();
        Order storage order = orders[merchantId][orderId];
        if (order.state != State.Disputed) revert InvalidState();
        if (_now() >= order.resolveBy) revert InvalidTime();
        if (payMerchant) _pay(order, merchantId, orderId, Payout.Arbiter);
        else _refund(order, merchantId, orderId, Refund.Arbiter);
    }

    /// @notice Returns the money of a dispute nobody settled in time. Anyone may send it.
    function refundExpiredDispute(bytes32 merchantId, bytes32 orderId) external guarded {
        Order storage order = orders[merchantId][orderId];
        if (order.state != State.Disputed) revert InvalidState();
        if (_now() < order.resolveBy) revert InvalidTime();
        _refund(order, merchantId, orderId, Refund.DisputeExpired);
    }

    /// @notice The store gives the money back before the buyer confirmed.
    function cancel(bytes32 merchantId, bytes32 orderId, bytes calldata signature) external guarded {
        Order storage order = orders[merchantId][orderId];
        if (order.state != State.Locked && order.state != State.Delivered && order.state != State.Disputed) {
            revert InvalidState();
        }
        _checkMerchantAction(CANCEL_TYPEHASH, merchantId, orderId, signature);
        _refund(order, merchantId, orderId, Refund.Store);
    }

    /// @notice Returns the money of an order the store never marked as delivered.
    function refundUndelivered(bytes32 merchantId, bytes32 orderId) external guarded {
        Order storage order = orders[merchantId][orderId];
        if (order.state != State.Locked) revert InvalidState();
        if (_now() < order.deliverBy) revert InvalidTime();
        _refund(order, merchantId, orderId, Refund.Undelivered);
    }

    /// @notice The store collects one order the buyer did not confirm in time. A contract never
    /// runs by itself, so somebody must send this; the money can only go to the fixed beneficiary.
    function claim(bytes32 merchantId, bytes32 orderId) external guarded {
        Order storage order = orders[merchantId][orderId];
        if (claimStatus(merchantId, orderId) != SkipReason.None) revert InvalidState();
        _pay(order, merchantId, orderId, Payout.Claim);
    }

    /// @notice Collects many orders in one transaction with one token transfer. An order that cannot
    /// be claimed is skipped with its reason and does not stop the others. A batch with nothing to claim
    /// succeeds with zero, so its reasons stay on record.
    function claimBatch(bytes32 merchantId, address beneficiary, bytes32[] calldata orderIds)
        external
        guarded
        returns (uint256 total)
    {
        if (orderIds.length == 0 || orderIds.length > MAX_BATCH) revert InvalidParameters();
        // Only a crediting run needs to say afterwards which orders a refused payment was for.
        bytes32[] memory released = new bytes32[](crediting ? orderIds.length : 0);
        uint256 count;
        for (uint256 i = 0; i < orderIds.length; ++i) {
            bytes32 orderId = orderIds[i];
            SkipReason reason = claimStatus(merchantId, orderId);
            Order storage order = orders[merchantId][orderId];
            if (reason == SkipReason.None && order.beneficiary != beneficiary) reason = SkipReason.OtherBeneficiary;
            if (reason != SkipReason.None) {
                emit ClaimSkipped(merchantId, orderId, reason);
                continue;
            }
            order.state = State.Paid; // a repeated id in the same batch is skipped as settled
            total += order.amount;
            emit OrderReleased(merchantId, orderId, beneficiary, order.amount, Payout.Claim);
            if (crediting) released[count++] = orderId;
        }
        if (total == 0) return 0;
        totalHeld -= total;
        if (!_payOut(beneficiary, total)) {
            for (uint256 i = 0; i < count; ++i) {
                emit OrderCredited(merchantId, released[i], beneficiary, orders[merchantId][released[i]].amount);
            }
        }
    }

    /// @notice Why an order cannot be claimed now; None means it can.
    function claimStatus(bytes32 merchantId, bytes32 orderId) public view returns (SkipReason) {
        Order storage order = orders[merchantId][orderId];
        if (order.state == State.None) return SkipReason.Unknown;
        if (order.state == State.Locked) return SkipReason.NotDelivered;
        if (order.state == State.Disputed) return SkipReason.Disputed;
        if (order.state != State.Delivered) return SkipReason.Settled;
        return _now() < order.claimableAt ? SkipReason.WindowOpen : SkipReason.None;
    }

    // ---- refused payouts and surplus ----

    /// @notice Runs one closing call (`release`, `withdrawDispute`, `resolve`, `refundExpiredDispute`, `cancel`,
    /// `refundUndelivered`, `claim` or `claimBatch`) with the same checks, signatures and caller. The transfer is tried
    /// first; if the token refuses it, the order still closes and the amount is credited to the party it was for.
    function closeOrCredit(bytes calldata call) external returns (bytes memory result) {
        if (entered || crediting) revert Reentered();
        if (call.length < 4) revert InvalidParameters();
        bytes4 selector = bytes4(call[:4]);
        if (
            selector != this.release.selector && selector != this.withdrawDispute.selector
                && selector != this.resolve.selector && selector != this.refundExpiredDispute.selector
                && selector != this.cancel.selector && selector != this.refundUndelivered.selector
                && selector != this.claim.selector && selector != this.claimBatch.selector
        ) revert InvalidParameters();
        crediting = true;
        bool ok;
        (ok, result) = address(this).delegatecall(call);
        crediting = false;
        if (!ok) {
            assembly ("memory-safe") {
                revert(add(result, 32), mload(result))
            }
        }
    }

    /// @notice The contract's own exact transfer, called by itself so a refusal can be caught and undone.
    function pushOut(address to, uint256 amount) external {
        if (msg.sender != address(this)) revert Unauthorized();
        _push(to, amount);
    }

    /// @notice Sends an account's credited money. To the account itself anyone may send it; to another address the
    /// account sends it, or signs `claimableWithdrawalDigest` (once: the nonce moves). A refused transfer reverts.
    function withdrawClaimable(address account, address to, uint64 validUntil, bytes calldata signature)
        external
        guarded
    {
        uint256 amount = claimable[account];
        if (amount == 0 || to == address(0) || to == address(this) || to == asset) revert InvalidParameters();
        if (to != account && msg.sender != account) {
            if (block.timestamp >= validUntil) revert InvalidTime();
            if (_recover(claimableWithdrawalDigest(account, to, validUntil), signature) != account) {
                revert InvalidSignature();
            }
            ++claimableNonce[account];
        }
        claimable[account] = 0;
        totalClaimable -= amount;
        emit ClaimableWithdrawn(account, to, amount);
        _push(to, amount);
    }

    /// @notice Tokens that belong to no open order and no credited account.
    function surplus() public view returns (uint256) {
        uint256 balance = IAuthorizedToken(asset).balanceOf(address(this));
        uint256 owed = totalHeld + totalClaimable;
        return balance > owed ? balance - owed : 0;
    }

    /// @notice Starts the day's wait of sending `amount` of surplus to `to`. Both are fixed now.
    function scheduleSurplusRecovery(address to, uint256 amount) external onlyGovernor returns (bytes32 changeId) {
        if (to == address(0) || to == address(this) || to == asset || amount == 0) revert InvalidParameters();
        return _schedule(RECOVER_SURPLUS, 0, abi.encode(to, amount));
    }

    /// @notice Applies a surplus recovery scheduled at least `CHANGE_DELAY` earlier. Owed money is never touched.
    function recoverSurplus(address to, uint256 amount) external onlyGovernor guarded {
        if (to == address(0) || to == address(this) || to == asset || amount == 0) revert InvalidParameters();
        _apply(RECOVER_SURPLUS, abi.encode(to, amount));
        if (amount > surplus()) revert InvalidParameters();
        emit SurplusRecovered(to, amount);
        _push(to, amount);
    }

    // ---- internals ----

    function _checkQuote(Types.MerchantQuote calldata quote, address confirmer, bytes calldata merchantSignature)
        private
        view
        returns (bytes32 hash)
    {
        if (block.chainid != CHAIN_ID || quote.asset != asset) revert WrongDomain();
        if (
            quote.quoteId == 0 || quote.tenantCommitment == 0 || quote.branchCommitment == 0 || quote.orderId == 0
                || quote.merchantId == 0 || quote.claimCommitment == 0 || quote.intentCommitment == 0
                || quote.amount == 0 || quote.nonce == 0 || quote.issuedAt == 0 || quote.mode != ESCROW
        ) revert InvalidQuote();
        if (block.timestamp < quote.issuedAt || block.timestamp >= quote.expiresAt) revert InvalidTime();
        if (orders[quote.merchantId][quote.orderId].state != State.None) revert OrderAlreadyPaid();
        Merchant memory merchant = merchants[quote.merchantId];
        if (
            !merchant.active || merchant.keyVersion != quote.merchantKeyVersion
                || merchant.beneficiaryVersion != quote.beneficiaryVersion || merchant.beneficiary != quote.beneficiary
        ) revert InvalidMerchant();
        // The store must not be able to confirm receipt for the buyer.
        if (
            confirmer == address(0) || confirmer == merchant.signer || confirmer == quote.beneficiary
                || quote.payer == merchant.signer || quote.payer == quote.beneficiary || quote.payer == address(this)
        ) revert InvalidParameters();
        hash = quoteDigest(quote);
        if (_recover(hash, merchantSignature) != merchant.signer) revert InvalidSignature();
    }

    function _checkMerchantAction(bytes32 typehash, bytes32 merchantId, bytes32 orderId, bytes calldata signature)
        private
        view
    {
        // The key of the order, not the merchant's current one: a later rotation leaves open orders as they were.
        address signer = orderSigner[merchantId][orderId];
        if (_recover(actionDigest(typehash, merchantId, orderId), signature) != signer) revert InvalidSignature();
    }

    function _checkConfiguration(
        bytes32 merchantId,
        address signer,
        address beneficiary,
        uint32 confirmWindow,
        uint32 deliveryWindow
    ) private view {
        if (
            merchantId == 0 || signer == address(0) || beneficiary == address(0) || beneficiary == address(this)
                || beneficiary == asset || confirmWindow < MIN_WINDOW || confirmWindow > MAX_WINDOW
                || deliveryWindow < MIN_WINDOW || deliveryWindow > MAX_WINDOW
        ) revert InvalidParameters();
    }

    function _schedule(bytes32 kind, bytes32 subject, bytes memory arguments) private returns (bytes32 changeId) {
        uint64 readyAt;
        uint64 lapsesAt;
        (changeId, readyAt, lapsesAt) =
            changes.schedule(DelayedChanges.keyOf(kind, arguments), subject, DelayedChanges.DELAY);
        emit ChangeScheduled(changeId, kind, subject, arguments, readyAt, lapsesAt);
    }

    function _apply(bytes32 kind, bytes memory arguments) private {
        emit ChangeApplied(changes.consume(DelayedChanges.keyOf(kind, arguments)));
    }

    function _cancel(bytes32 changeId) private {
        (bytes32 key,) = changes.cancel(changeId);
        address nominee = pendingGovernor;
        if (nominee != address(0) && key == _governorKey(nominee)) pendingGovernor = address(0);
        emit ChangeCancelled(changeId, msg.sender);
    }

    function _governorKey(address next) private pure returns (bytes32) {
        return DelayedChanges.keyOf(SET_GOVERNOR, abi.encode(next));
    }

    function _checkBuyerAction(
        Order storage order,
        bytes32 typehash,
        bytes32 merchantId,
        bytes32 orderId,
        bytes calldata signature
    ) private view {
        if (_recover(buyerDigest(typehash, merchantId, orderId), signature) != order.confirmer) {
            revert InvalidSignature();
        }
    }

    function _pay(Order storage order, bytes32 merchantId, bytes32 orderId, Payout reason) private {
        order.state = State.Paid;
        totalHeld -= order.amount;
        emit OrderReleased(merchantId, orderId, order.beneficiary, order.amount, reason);
        if (!_payOut(order.beneficiary, order.amount)) {
            emit OrderCredited(merchantId, orderId, order.beneficiary, order.amount);
        }
    }

    function _refund(Order storage order, bytes32 merchantId, bytes32 orderId, Refund reason) private {
        order.state = State.Refunded;
        totalHeld -= order.amount;
        emit OrderCancelled(merchantId, orderId, order.payer, order.amount, reason);
        if (!_payOut(order.payer, order.amount)) emit OrderCredited(merchantId, orderId, order.payer, order.amount);
    }

    /// @dev Outside `closeOrCredit` this is `_push`: a refused transfer reverts the whole call, as it always has.
    /// Inside it, a transfer the token refuses with a reason is undone and credited. An empty revert (out of gas)
    /// still reverts, so nobody can force a credit by starving the transfer.
    function _payOut(address to, uint256 amount) private returns (bool sent) {
        if (!crediting) {
            _push(to, amount);
            return true;
        }
        try this.pushOut(to, amount) {
            return true;
        } catch (bytes memory reason) {
            if (reason.length == 0) revert TokenTransferFailed();
            claimable[to] += amount;
            totalClaimable += amount;
            return false;
        }
    }

    function _pull(Types.MerchantQuote calldata quote, bytes32 nonce, bytes calldata signature) private {
        if (signature.length != 65) revert InvalidSignature();
        uint256 beforeBalance = IAuthorizedToken(asset).balanceOf(address(this));
        IAuthorizedToken(asset)
            .receiveWithAuthorization(
                quote.payer,
                address(this),
                quote.amount,
                0,
                quote.expiresAt,
                nonce,
                uint8(signature[64]),
                bytes32(signature[0:32]),
                bytes32(signature[32:64])
            );
        if (IAuthorizedToken(asset).balanceOf(address(this)) != beforeBalance + quote.amount) {
            revert TokenBalanceMismatch();
        }
    }

    function _push(address to, uint256 amount) private {
        uint256 beforeBalance = IAuthorizedToken(asset).balanceOf(to);
        if (!IAuthorizedToken(asset).transfer(to, amount)) revert TokenTransferFailed();
        // A held or short transfer reverts the whole call, so an order is never marked paid without money.
        if (IAuthorizedToken(asset).balanceOf(to) != beforeBalance + amount) revert TokenBalanceMismatch();
    }

    function _recover(bytes32 hash, bytes calldata sig) private pure returns (address signer) {
        if (sig.length != 65) revert InvalidSignature();
        (bytes32 r, bytes32 s, uint8 v) = (bytes32(sig[0:32]), bytes32(sig[32:64]), uint8(sig[64]));
        if ((v != 27 && v != 28) || uint256(s) > HALF_ORDER) revert InvalidSignature();
        signer = ecrecover(hash, v, r, s);
        if (signer == address(0)) revert InvalidSignature();
    }

    function _now() private view returns (uint64) {
        if (block.timestamp > type(uint64).max - MAX_WINDOW) revert InvalidTime();
        return uint64(block.timestamp);
    }
}
