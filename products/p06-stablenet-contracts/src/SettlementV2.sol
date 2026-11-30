// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {IERC20Minimal} from "./interfaces/IERC20Minimal.sol";
import {PaymentTypesV2 as Types} from "./PaymentTypesV2.sol";
import {DelayedChanges} from "./governance/DelayedChanges.sol";

interface IERC20AllowanceV2 {
    function allowance(address owner, address spender) external view returns (uint256);
}

/// @notice Test-only settlement with separate escrow and refund liabilities.
/// @dev A change of an existing merchant's signer, beneficiary or refund signer, and of the governor itself, is
/// scheduled first and takes effect a day later (`CHANGE_DELAY`), within three days (`CHANGE_WINDOW`). Until then the
/// governor, or the merchant's current signer by signature, cancels it. Registering, deactivating and revoking stay
/// immediate: they create something new or stop business, and move no existing money.
contract SettlementV2 {
    using DelayedChanges for DelayedChanges.Book;

    uint256 public constant CHAIN_ID = 8283;
    uint256 public constant MAX_PENDING_ROTATION = 256;
    uint8 public constant ESCROW = 1;
    uint8 public constant DIRECT = 2;
    uint8 public constant OWNER = 1;
    uint8 public constant RENTER = 2;
    uint256 private constant HALF_ORDER = 0x7fffffffffffffffffffffffffffffff5d576e7357a4501ddfe92f46681b20a0;
    uint64 public constant CHANGE_DELAY = DelayedChanges.DELAY;
    uint64 public constant CHANGE_WINDOW = DelayedChanges.WINDOW;
    bytes32 public constant ROTATE_MERCHANT = keccak256("rotateMerchant");
    bytes32 public constant ROTATE_REFUND_SIGNER = keccak256("rotateRefundSigner");
    bytes32 public constant SET_GOVERNOR = keccak256("setGovernor");
    /// @notice What a merchant's current signer signs to stop a change of its own merchant.
    bytes32 public constant CHANGE_CANCEL_TYPEHASH = keccak256("ChangeCancel(bytes32 changeId)");
    bytes32 public constant RECOVER_SURPLUS = keccak256("recoverSurplus");
    /// @notice How long a refund reserve withdrawal waits. The operations server signs a refund for 90 seconds, so
    /// every refund signed before the request has ended long before it; refunds sent while it waits are paid first.
    uint64 public constant RESERVE_WITHDRAWAL_DELAY = 7 days;

    struct Merchant {
        uint64 keyVersion;
        uint64 beneficiaryVersion;
        uint64 refundKeyVersion;
        address refundSigner;
        bool active;
    }

    struct VersionedAddress {
        address account;
        uint64 validFrom;
        uint64 validUntil;
        bool revoked;
    }

    struct Payer {
        uint64 generation;
        uint8 role;
        bool active;
    }

    /// @dev The payout address that asked, at the beneficiary version it had then.
    struct ReserveWithdrawal {
        address recipient;
        uint64 beneficiaryVersion;
        uint64 readyAt; // 0: none waits
        uint256 amount;
    }

    struct Payment {
        address payer;
        uint256 amount;
        uint256 refunded;
        uint64 payerGeneration;
        uint8 mode;
    }

    address public immutable asset;
    bool public immutable directEnabled;
    bool private entered;
    uint256 public totalEscrow;
    uint256 public totalRefundReserve;

    mapping(bytes32 => Merchant) public merchants;
    mapping(bytes32 => mapping(uint64 => VersionedAddress)) public merchantKeys;
    mapping(bytes32 => mapping(uint64 => VersionedAddress)) public beneficiaries;
    mapping(bytes32 => mapping(bytes32 => bool)) public grandfathered;
    mapping(address => Payer) public payers;
    mapping(address => mapping(uint64 => address)) public escrowWithdrawalAddress;
    mapping(address => mapping(uint64 => uint256)) public escrowBalance;
    mapping(bytes32 => uint256) public refundReserve;
    mapping(bytes32 => mapping(bytes32 => Payment)) public payments;
    mapping(bytes32 => mapping(uint256 => bool)) public merchantNonceUsed;
    mapping(address => mapping(uint256 => bool)) public payerNonceUsed;
    mapping(bytes32 => mapping(bytes32 => mapping(bytes32 => bool))) public refundIdUsed;
    // Appended after the earlier variables so their slots stay where they were.
    address public governor;
    address public pendingGovernor;
    DelayedChanges.Book private changes;
    /// @notice The refund reserve withdrawal waiting for each merchant.
    mapping(bytes32 => ReserveWithdrawal) public reserveWithdrawals;

    error WrongDomain();
    error Unauthorized();
    error InvalidParameters();
    error InvalidMerchant();
    error InvalidPayer();
    error InvalidQuote();
    error InvalidSignature();
    error InvalidTime();
    error OrderAlreadyPaid();
    error NonceUsed();
    error InsufficientFunds();
    error RefundAlreadyUsed();
    error RefundAbovePayment();
    error TokenTransferFailed();
    error TokenBalanceMismatch();
    error Reentered();

    event MerchantConfigured(bytes32 indexed merchantId, uint64 keyVersion, uint64 beneficiaryVersion);
    event MerchantKeyRevoked(bytes32 indexed merchantId, uint64 indexed keyVersion);
    event RefundSignerChanged(bytes32 indexed merchantId, address signer, uint64 refundKeyVersion);
    /// @notice `subject` is the merchant the change is about, zero for the governor. `arguments` are the arguments
    /// of the applying function (without the open digests of a merchant rotation), ABI-encoded.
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
    event ReserveWithdrawalRequested(
        bytes32 indexed merchantId, address indexed recipient, uint256 amount, uint64 readyAt, uint64 lapsesAt
    );
    event ReserveWithdrawalCancelled(bytes32 indexed merchantId, address by);
    event RefundReserveWithdrawn(bytes32 indexed merchantId, address indexed recipient, uint256 amount);
    event SurplusRecovered(address indexed to, uint256 amount);
    event Paid(
        bytes32 indexed merchantId,
        bytes32 indexed orderId,
        address indexed payer,
        address beneficiary,
        address asset,
        uint256 amount,
        uint256 nonce,
        bytes32 quoteDigest,
        uint8 mode,
        uint64 payerGeneration
    );
    event Refunded(
        bytes32 indexed merchantId,
        bytes32 indexed orderId,
        bytes32 indexed refundId,
        address payer,
        address asset,
        uint256 amount,
        uint8 mode
    );

    constructor(address asset_, address governor_, bool directEnabled_) {
        if (block.chainid != CHAIN_ID) revert WrongDomain();
        if (asset_.code.length == 0 || governor_ == address(0) || governor_ == asset_) revert InvalidParameters();
        asset = asset_;
        governor = governor_;
        directEnabled = directEnabled_;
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

    function domainSeparator() public view returns (bytes32) {
        return Types.domain(block.chainid, address(this));
    }

    function quoteDigest(Types.MerchantQuote calldata quote) public view returns (bytes32) {
        return Types.quoteDigest(domainSeparator(), quote);
    }

    function approvalDigest(bytes32 authorizedQuoteDigest) public view returns (bytes32) {
        return Types.approvalDigest(domainSeparator(), authorizedQuoteDigest);
    }

    function refundDigest(Types.RefundAuthorization calldata authorization) public view returns (bytes32) {
        return Types.refundDigest(domainSeparator(), authorization);
    }

    function registerMerchant(bytes32 merchantId, address signer, address beneficiary, address refundSigner)
        external
        onlyGovernor
    {
        if (
            merchantId == 0 || merchants[merchantId].keyVersion != 0 || !_validRecipient(beneficiary)
                || signer == address(0) || refundSigner == address(0) || signer == refundSigner
        ) {
            revert InvalidParameters();
        }
        merchants[merchantId] = Merchant(1, 1, 1, refundSigner, true);
        uint64 now_ = _timestamp();
        merchantKeys[merchantId][1] = VersionedAddress(signer, now_, 0, false);
        beneficiaries[merchantId][1] = VersionedAddress(beneficiary, now_, 0, false);
        emit MerchantConfigured(merchantId, 1, 1);
    }

    /// @notice Starts the day's wait of a merchant rotation. The open digests are named only when it is applied.
    function scheduleMerchantRotation(bytes32 merchantId, address nextSigner, address nextBeneficiary)
        external
        onlyGovernor
        returns (bytes32 changeId)
    {
        _checkRotation(merchantId, nextSigner, nextBeneficiary);
        return _schedule(ROTATE_MERCHANT, merchantId, abi.encode(merchantId, nextSigner, nextBeneficiary));
    }

    /// @notice P05 freezes issuance, snapshots committed open digests and supplies that exact set at cutover.
    /// @dev Governor authentication protects the snapshot. No extra transaction is needed for ordinary issuance.
    /// The same rotation must have been scheduled at least `CHANGE_DELAY` earlier. The snapshot is not part of what
    /// was scheduled: it can only admit quotes the old signer signed for the old beneficiary.
    function rotateMerchant(
        bytes32 merchantId,
        address nextSigner,
        address nextBeneficiary,
        bytes32[] calldata openDigests
    ) external onlyGovernor {
        (bool changeKey, bool changeBeneficiary) = _checkRotation(merchantId, nextSigner, nextBeneficiary);
        if (openDigests.length > MAX_PENDING_ROTATION) revert InvalidParameters();
        _apply(ROTATE_MERCHANT, abi.encode(merchantId, nextSigner, nextBeneficiary));
        Merchant storage merchant = merchants[merchantId];
        VersionedAddress storage previousKey = merchantKeys[merchantId][merchant.keyVersion];
        VersionedAddress storage previousBeneficiary = beneficiaries[merchantId][merchant.beneficiaryVersion];

        uint64 now_ = _timestamp();
        for (uint256 i; i < openDigests.length; ++i) {
            if (openDigests[i] == 0) revert InvalidParameters();
            grandfathered[merchantId][openDigests[i]] = true;
        }
        if (changeKey) {
            previousKey.validUntil = now_;
            ++merchant.keyVersion;
            merchantKeys[merchantId][merchant.keyVersion] = VersionedAddress(nextSigner, now_, 0, false);
        }
        if (changeBeneficiary) {
            previousBeneficiary.validUntil = now_;
            ++merchant.beneficiaryVersion;
            beneficiaries[merchantId][merchant.beneficiaryVersion] = VersionedAddress(nextBeneficiary, now_, 0, false);
        }
        emit MerchantConfigured(merchantId, merchant.keyVersion, merchant.beneficiaryVersion);
    }

    function revokeMerchantKey(bytes32 merchantId, uint64 version) external onlyGovernor {
        VersionedAddress storage key = merchantKeys[merchantId][version];
        if (key.account == address(0) || key.revoked) revert InvalidMerchant();
        key.revoked = true;
        emit MerchantKeyRevoked(merchantId, version);
    }

    function setMerchantActive(bytes32 merchantId, bool active) external onlyGovernor {
        if (merchants[merchantId].keyVersion == 0) revert InvalidMerchant();
        merchants[merchantId].active = active;
    }

    function scheduleRefundSignerRotation(bytes32 merchantId, address signer)
        external
        onlyGovernor
        returns (bytes32 changeId)
    {
        _checkRefundSigner(merchantId, signer);
        return _schedule(ROTATE_REFUND_SIGNER, merchantId, abi.encode(merchantId, signer));
    }

    /// @notice Applies a refund signer rotation scheduled at least `CHANGE_DELAY` earlier. Every earlier refund
    /// authorization of the merchant stops working.
    function rotateRefundSigner(bytes32 merchantId, address signer) external onlyGovernor {
        _checkRefundSigner(merchantId, signer);
        _apply(ROTATE_REFUND_SIGNER, abi.encode(merchantId, signer));
        Merchant storage merchant = merchants[merchantId];
        merchant.refundSigner = signer;
        ++merchant.refundKeyVersion;
        emit RefundSignerChanged(merchantId, signer, merchant.refundKeyVersion);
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
    /// Anyone may send it. A revoked key still counts: revoking a key never takes the merchant's say away.
    function cancelChangeBySignature(bytes32 changeId, bytes calldata signature) external {
        (bool waits, bytes32 merchantId) = changes.subjectOf(changeId);
        if (!waits) revert DelayedChanges.ChangeNotScheduled();
        if (merchantId == 0) revert Unauthorized();
        address signer = merchantKeys[merchantId][merchants[merchantId].keyVersion].account;
        if (_recover(changeCancelDigest(changeId), signature) != signer) revert InvalidSignature();
        _cancel(changeId);
    }

    function changeCancelDigest(bytes32 changeId) public view returns (bytes32) {
        return Types.digest(domainSeparator(), keccak256(abi.encode(CHANGE_CANCEL_TYPEHASH, changeId)));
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

    /// @notice A new authority generation starts off with its own balance and withdrawal destination.
    function registerPayer(address payer, uint64 generation, uint8 role, address withdrawalAddress)
        external
        onlyGovernor
    {
        if (
            !_validRecipient(payer) || generation <= payers[payer].generation || (role != OWNER && role != RENTER)
                || !_validRecipient(withdrawalAddress)
        ) revert InvalidParameters();
        payers[payer] = Payer(generation, role, true);
        escrowWithdrawalAddress[payer][generation] = withdrawalAddress;
    }

    function deactivatePayer(address payer) external onlyGovernor {
        if (!payers[payer].active) revert InvalidPayer();
        payers[payer].active = false;
    }

    function depositEscrow(address payer, uint64 generation, uint256 amount) external onlyGovernor guarded {
        Payer memory current = payers[payer];
        if (!current.active || current.generation != generation) revert InvalidPayer();
        _transferExact(msg.sender, address(this), amount);
        escrowBalance[payer][generation] += amount;
        totalEscrow += amount;
    }

    function withdrawEscrow(address payer, uint64 generation, uint256 amount) external guarded {
        if (msg.sender != escrowWithdrawalAddress[payer][generation]) revert Unauthorized();
        if (escrowBalance[payer][generation] < amount) revert InsufficientFunds();
        escrowBalance[payer][generation] -= amount;
        totalEscrow -= amount;
        _transferExact(address(this), msg.sender, amount);
    }

    function fundRefundReserve(bytes32 merchantId, uint256 amount) external guarded {
        if (merchants[merchantId].keyVersion == 0) revert InvalidMerchant();
        _transferExact(msg.sender, address(this), amount);
        refundReserve[merchantId] += amount;
        totalRefundReserve += amount;
    }

    // ---- leaving the refund reserve and recovering surplus ----

    /// @notice The merchant's current payout address asks for `amount` of the unused refund reserve, to itself. It
    /// can be sent by anyone from `RESERVE_WITHDRAWAL_DELAY` later, within `CHANGE_WINDOW`. A new request replaces a
    /// waiting one. It works for a deactivated merchant too, so a merchant moved to a new id keeps its old reserve.
    function requestReserveWithdrawal(bytes32 merchantId, uint256 amount) external {
        Merchant storage merchant = merchants[merchantId];
        if (merchant.keyVersion == 0) revert InvalidMerchant();
        if (msg.sender != beneficiaries[merchantId][merchant.beneficiaryVersion].account) revert Unauthorized();
        if (amount == 0) revert InvalidParameters();
        if (amount > refundReserve[merchantId]) revert InsufficientFunds();
        uint64 readyAt = _timestamp() + RESERVE_WITHDRAWAL_DELAY;
        reserveWithdrawals[merchantId] = ReserveWithdrawal(msg.sender, merchant.beneficiaryVersion, readyAt, amount);
        emit ReserveWithdrawalRequested(merchantId, msg.sender, amount, readyAt, readyAt + CHANGE_WINDOW);
    }

    /// @notice The payout address that asked, or the governor, stops a waiting withdrawal.
    function cancelReserveWithdrawal(bytes32 merchantId) external {
        ReserveWithdrawal memory request = reserveWithdrawals[merchantId];
        if (request.readyAt == 0) revert InvalidParameters();
        if (msg.sender != request.recipient && msg.sender != governor) revert Unauthorized();
        delete reserveWithdrawals[merchantId];
        emit ReserveWithdrawalCancelled(merchantId, msg.sender);
    }

    /// @notice Sends a withdrawal that has waited. Refunds paid in the meantime come first: it needs the whole
    /// amount still in the reserve, and the payout address must not have changed.
    function withdrawRefundReserve(bytes32 merchantId) external guarded {
        ReserveWithdrawal memory request = reserveWithdrawals[merchantId];
        if (request.readyAt == 0) revert InvalidParameters();
        if (block.timestamp < request.readyAt || block.timestamp > uint256(request.readyAt) + CHANGE_WINDOW) {
            revert InvalidTime();
        }
        if (merchants[merchantId].beneficiaryVersion != request.beneficiaryVersion) revert InvalidMerchant();
        if (refundReserve[merchantId] < request.amount) revert InsufficientFunds();
        delete reserveWithdrawals[merchantId];
        refundReserve[merchantId] -= request.amount;
        totalRefundReserve -= request.amount;
        _transferExact(address(this), request.recipient, request.amount);
        emit RefundReserveWithdrawn(merchantId, request.recipient, request.amount);
    }

    /// @notice Tokens that belong to no escrow balance and no refund reserve.
    function surplus() public view returns (uint256) {
        uint256 balance = IERC20Minimal(asset).balanceOf(address(this));
        uint256 owed = totalEscrow + totalRefundReserve;
        return balance > owed ? balance - owed : 0;
    }

    /// @notice Starts the day's wait of sending `amount` of surplus to `to`. Both are fixed now.
    function scheduleSurplusRecovery(address to, uint256 amount) external onlyGovernor returns (bytes32 changeId) {
        if (!_validRecipient(to) || amount == 0) revert InvalidParameters();
        return _schedule(RECOVER_SURPLUS, 0, abi.encode(to, amount));
    }

    /// @notice Applies a surplus recovery scheduled at least `CHANGE_DELAY` earlier. Owed balances are never touched.
    function recoverSurplus(address to, uint256 amount) external onlyGovernor guarded {
        if (!_validRecipient(to) || amount == 0) revert InvalidParameters();
        _apply(RECOVER_SURPLUS, abi.encode(to, amount));
        if (amount > surplus()) revert InsufficientFunds();
        _transferExact(address(this), to, amount);
        emit SurplusRecovered(to, amount);
    }

    function settle(Types.MerchantQuote calldata quote, bytes calldata merchantSignature, bytes calldata payerSignature)
        external
        guarded
    {
        _checkChain();
        _checkQuote(quote);
        bytes32 hash = quoteDigest(quote);
        _checkMerchant(quote, hash, merchantSignature);
        if (_recover(approvalDigest(hash), payerSignature) != quote.payer) revert InvalidSignature();
        if (payments[quote.merchantId][quote.orderId].amount != 0) revert OrderAlreadyPaid();
        if (merchantNonceUsed[quote.merchantId][quote.nonce] || payerNonceUsed[quote.payer][quote.nonce]) {
            revert NonceUsed();
        }
        merchantNonceUsed[quote.merchantId][quote.nonce] = true;
        payerNonceUsed[quote.payer][quote.nonce] = true;
        payments[quote.merchantId][quote.orderId] =
            Payment(quote.payer, quote.amount, 0, quote.payerGeneration, quote.mode);

        if (quote.mode == ESCROW) {
            if (escrowBalance[quote.payer][quote.payerGeneration] < quote.amount) revert InsufficientFunds();
            escrowBalance[quote.payer][quote.payerGeneration] -= quote.amount;
            totalEscrow -= quote.amount;
            _transferExact(address(this), quote.beneficiary, quote.amount);
        } else {
            _transferExact(quote.payer, quote.beneficiary, quote.amount);
        }
        emit Paid(
            quote.merchantId,
            quote.orderId,
            quote.payer,
            quote.beneficiary,
            asset,
            quote.amount,
            quote.nonce,
            hash,
            quote.mode,
            quote.payerGeneration
        );
    }

    function refund(Types.RefundAuthorization calldata authorization, bytes calldata signature) external guarded {
        _checkChain();
        if (authorization.amount == 0 || authorization.refundId == 0) revert InvalidParameters();
        if (block.timestamp >= authorization.expiresAt) revert InvalidTime();
        Merchant memory merchant = merchants[authorization.merchantId];
        if (
            merchant.refundKeyVersion == 0 || merchant.refundKeyVersion != authorization.keyVersion
                || _recover(refundDigest(authorization), signature) != merchant.refundSigner
        ) revert InvalidSignature();

        Payment storage payment = payments[authorization.merchantId][authorization.orderId];
        if (authorization.amount > payment.amount - payment.refunded) revert RefundAbovePayment();
        if (refundIdUsed[authorization.merchantId][authorization.orderId][authorization.refundId]) {
            revert RefundAlreadyUsed();
        }
        if (refundReserve[authorization.merchantId] < authorization.amount) revert InsufficientFunds();
        refundIdUsed[authorization.merchantId][authorization.orderId][authorization.refundId] = true;
        payment.refunded += authorization.amount;
        refundReserve[authorization.merchantId] -= authorization.amount;
        totalRefundReserve -= authorization.amount;
        if (payment.mode == ESCROW) {
            escrowBalance[payment.payer][payment.payerGeneration] += authorization.amount;
            totalEscrow += authorization.amount;
        } else {
            _transferExact(address(this), payment.payer, authorization.amount);
        }
        emit Refunded(
            authorization.merchantId,
            authorization.orderId,
            authorization.refundId,
            payment.payer,
            asset,
            authorization.amount,
            payment.mode
        );
    }

    function _checkRotation(bytes32 merchantId, address nextSigner, address nextBeneficiary)
        private
        view
        returns (bool changeKey, bool changeBeneficiary)
    {
        Merchant storage merchant = merchants[merchantId];
        if (
            !merchant.active || nextSigner == address(0) || nextSigner == merchant.refundSigner
                || !_validRecipient(nextBeneficiary)
        ) revert InvalidParameters();
        changeKey = merchantKeys[merchantId][merchant.keyVersion].account != nextSigner;
        changeBeneficiary = beneficiaries[merchantId][merchant.beneficiaryVersion].account != nextBeneficiary;
        if (!changeKey && !changeBeneficiary) revert InvalidParameters();
    }

    function _checkRefundSigner(bytes32 merchantId, address signer) private view {
        Merchant storage merchant = merchants[merchantId];
        if (
            merchant.keyVersion == 0 || signer == address(0) || signer == merchant.refundSigner
                || signer == merchantKeys[merchantId][merchant.keyVersion].account
        ) revert InvalidMerchant();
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

    function _checkChain() private view {
        if (block.chainid != CHAIN_ID) revert WrongDomain();
    }

    function _checkQuote(Types.MerchantQuote calldata quote) private view {
        if (quote.asset != asset) revert WrongDomain();
        if (
            quote.quoteId == 0 || quote.tenantCommitment == 0 || quote.branchCommitment == 0 || quote.orderId == 0
                || quote.merchantId == 0 || quote.claimCommitment == 0 || quote.intentCommitment == 0
                || quote.amount == 0 || quote.nonce == 0 || quote.issuedAt == 0
        ) revert InvalidQuote();
        if (block.timestamp < quote.issuedAt || block.timestamp >= quote.expiresAt) revert InvalidTime();
        Payer memory payer = payers[quote.payer];
        if (!payer.active || payer.generation != quote.payerGeneration || payer.role != quote.payerRole) {
            revert InvalidPayer();
        }
        if (quote.mode == DIRECT) {
            if (!directEnabled || payer.role != OWNER || msg.sender != quote.payer) revert InvalidPayer();
            if (IERC20AllowanceV2(asset).allowance(quote.payer, address(this)) != quote.amount) {
                revert InvalidParameters();
            }
        } else if (quote.mode != ESCROW) {
            revert InvalidQuote();
        }
    }

    function _checkMerchant(Types.MerchantQuote calldata quote, bytes32 hash, bytes calldata signature) private view {
        Merchant memory merchant = merchants[quote.merchantId];
        VersionedAddress storage key = merchantKeys[quote.merchantId][quote.merchantKeyVersion];
        VersionedAddress storage beneficiary = beneficiaries[quote.merchantId][quote.beneficiaryVersion];
        bool historical =
            merchant.keyVersion != quote.merchantKeyVersion || merchant.beneficiaryVersion != quote.beneficiaryVersion;
        // Same-second older quotes cannot be ordered by their timestamps. Only the exact
        // attested pre-cutover digests enter the historical path, including that boundary.
        if (historical && !grandfathered[quote.merchantId][hash]) revert InvalidMerchant();
        if (
            !merchant.active || key.revoked || !_validAtIssue(key, quote.issuedAt)
                || !_validAtIssue(beneficiary, quote.issuedAt) || beneficiary.account != quote.beneficiary
        ) revert InvalidMerchant();
        if (key.account == quote.payer || _recover(hash, signature) != key.account) revert InvalidSignature();
    }

    function _validAtIssue(VersionedAddress storage record, uint64 issuedAt) private view returns (bool) {
        return record.account != address(0) && record.validFrom <= issuedAt
            && (record.validUntil == 0 || issuedAt <= record.validUntil);
    }

    function _recover(bytes32 hash, bytes calldata sig) private pure returns (address signer) {
        if (sig.length != 65) revert InvalidSignature();
        (bytes32 r, bytes32 s, uint8 v) = (bytes32(sig[0:32]), bytes32(sig[32:64]), uint8(sig[64]));
        if ((v != 27 && v != 28) || uint256(s) > HALF_ORDER) revert InvalidSignature();
        signer = ecrecover(hash, v, r, s);
        if (signer == address(0)) revert InvalidSignature();
    }

    function _transferExact(address from, address to, uint256 amount) private {
        if (from == to || amount == 0) revert InvalidParameters();
        IERC20Minimal token = IERC20Minimal(asset);
        uint256 fromBefore = token.balanceOf(from);
        uint256 toBefore = token.balanceOf(to);
        bool success = from == address(this) ? token.transfer(to, amount) : token.transferFrom(from, to, amount);
        if (!success) revert TokenTransferFailed();
        uint256 fromAfter = token.balanceOf(from);
        uint256 toAfter = token.balanceOf(to);
        if (
            fromAfter > fromBefore || toAfter < toBefore || fromBefore - fromAfter != amount
                || toAfter - toBefore != amount
        ) revert TokenBalanceMismatch();
    }

    function _validRecipient(address account) private view returns (bool) {
        return account != address(0) && account != asset && account != address(this);
    }

    function _timestamp() private view returns (uint64) {
        if (block.timestamp == 0 || block.timestamp > type(uint64).max) revert InvalidTime();
        return uint64(block.timestamp);
    }
}
