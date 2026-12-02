// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

import {ChargeGovernance} from "./ChargeGovernance.sol";
import {RedeemTypes} from "./RedeemTypes.sol";

interface IChargeDepositSpender {
    function spend(bytes32 id, uint256 amount, address to) external;
}

/// @title Releases completed USDC from `ChargeDeposit` on Sepolia (11155111) when won was locked on StableNet.
/// @notice Configured as `ChargeDeposit.spender` via codehash-pinned 2-of-3 governance
/// (`setSpender(address(wonRedeem), address(wonRedeem).codehash, salt)`).
/// Every redemption requires three independent keys at once:
/// - `relay` submits the transaction (`msg.sender == relay`),
/// - `quoter` signed the `RedeemOrderQuote` under the StableNet `WonReturnVault` domain,
/// - `witness` signed the `WitnessAttestation` proving finality of `RedeemInitiated` on StableNet.
/// Enforces rolling 24-hour per-account and global USDC caps, per-tx caps, pause controls, rate
/// bounds, rounding-down pool safety, replay protection per `redeemId`, and supports splitting
/// across multiple finalized `ChargeDeposit` records via `redeemFromMultipleDeposits`.
contract WonRedeem is ChargeGovernance {
    /// @dev All in 1e-6 USDC. `accountDailyUsdc` is enforced for both `board` and `beneficiary`.
    struct Limits {
        uint256 perTxMaxUsdc;
        uint256 accountDailyUsdc;
        uint256 totalDailyUsdc;
    }

    struct Config {
        address chargeDeposit;
        uint256 chainId; // this chain (11155111 on Sepolia)
        uint256 sourceChainId; // StableNet chain id (8283)
        address sourceVault; // WonReturnVault on StableNet
        address treasury;
        uint256 minRate; // 0.01 won per 1 whole USDC
        uint256 maxRate;
        Limits limits;
    }

    struct RedeemRecord {
        bytes32 originDepositId;
        address board;
        address beneficiary;
        uint256 wonAmount;
        uint256 usdcAmount;
        uint256 rate;
        uint64 redeemedAt;
        uint64 sourceBlockNumber;
        bytes32 sourceBlockHash;
    }

    struct Bucket {
        uint64 hour;
        uint128 amount;
    }

    /// @notice Rolling 25 hourly buckets so no 24-hour window ever exceeds a daily cap.
    uint256 public constant BUCKETS = 25;
    /// @notice Window after `quoteExpiry` during which a StableNet lock may be redeemed here.
    uint64 public constant REDEEM_WINDOW = 2 hours;
    /// @notice Upper bound on split deposits per redemption transaction.
    uint256 public constant MAX_SPLIT_DEPOSITS = 16;

    bytes32 private constant UNPAUSE = keccak256("unpauseRedeems");
    bytes32 private constant PAUSE_BY_SIGNERS = keccak256("pauseRedeemsBySigners");
    bytes32 private constant RAISE_LIMITS = keccak256("raiseLimits");
    bytes32 private constant TOTAL = keccak256("total");
    bytes32 private constant BOARD = keccak256("board");
    bytes32 private constant BENEFICIARY = keccak256("beneficiary");

    address public immutable chargeDeposit;
    uint256 public immutable chainId;
    uint256 public immutable sourceChainId;
    address public immutable sourceVault;
    Limits public limits;
    bool public redeemsPaused;
    uint256 public pauseRound;

    mapping(bytes32 => bool) public redeemed;
    mapping(bytes32 => RedeemRecord) private records;
    mapping(bytes32 => Bucket[25]) private windows;
    /// @notice Signer replacements whose new key signed for the seat, by `keccak256(abi.encode(action, round))`.
    mapping(bytes32 => bool) public seatAccepted;

    event Redeemed(
        bytes32 indexed redeemId,
        bytes32 indexed originDepositId,
        address indexed beneficiary,
        uint256 wonAmount,
        uint256 usdcAmount,
        bytes32 sourceBlockHash
    );
    event RedeemSplitSpent(
        bytes32 indexed redeemId, bytes32 indexed depositId, address indexed beneficiary, uint256 usdcAmount
    );
    event LimitsChanged(Limits limits);
    event RedeemsPausedSet(bool paused);

    error WrongChain();
    error RedeemsPaused();
    error AlreadyRedeemed();
    error InvalidQuote();
    error InvalidAttestation();
    error InvalidAmount();
    error InvalidRate();
    error LimitExceeded();
    error InvalidSplit();

    constructor(Keys memory keys, Config memory config)
        ChargeGovernance(keys, config.treasury, config.minRate, config.maxRate)
    {
        if (block.chainid != config.chainId) revert WrongChain();
        if (
            config.chargeDeposit.code.length == 0 || config.sourceChainId == 0 || config.sourceChainId == config.chainId
                || config.sourceVault == address(0) || config.treasury == config.chargeDeposit
                || !_validLimits(config.limits)
        ) revert InvalidParameters();
        chargeDeposit = config.chargeDeposit;
        chainId = config.chainId;
        sourceChainId = config.sourceChainId;
        sourceVault = config.sourceVault;
        limits = config.limits;
        emit LimitsChanged(config.limits);
    }

    // ---- digests & views ----

    /// @notice EIP-712 domain separator for witness attestations on this contract.
    function redeemDomainSeparator() public view returns (bytes32) {
        return RedeemTypes.domain(block.chainid, address(this));
    }

    /// @notice EIP-712 domain separator of the paired StableNet `WonReturnVault`.
    function sourceDomainSeparator() public view returns (bytes32) {
        return RedeemTypes.domain(sourceChainId, sourceVault);
    }

    /// @notice Canonical `redeemId` of a quote (matches `WonReturnVault.quoteDigest`).
    function redeemIdOf(RedeemTypes.RedeemOrderQuote calldata quote) public view returns (bytes32) {
        return RedeemTypes.quoteDigest(sourceDomainSeparator(), quote);
    }

    /// @notice Digest signed by `witness` to attest a finalized `RedeemInitiated` log on StableNet.
    function attestationDigest(RedeemTypes.WitnessAttestation calldata att) public view returns (bytes32) {
        return RedeemTypes.attestationDigest(redeemDomainSeparator(), att);
    }

    function redeemOf(bytes32 redeemId) external view returns (RedeemRecord memory) {
        return records[redeemId];
    }

    function perTxMaxUsdc() external view returns (uint256) {
        return limits.perTxMaxUsdc;
    }

    function dailyLimitUsdc() external view returns (uint256) {
        return limits.totalDailyUsdc;
    }

    function usedByBoard(address board) external view returns (uint256) {
        return _used(keccak256(abi.encode(BOARD, board)));
    }

    function usedByBeneficiary(address beneficiary) external view returns (uint256) {
        return _used(keccak256(abi.encode(BENEFICIARY, beneficiary)));
    }

    function usedTotal() external view returns (uint256) {
        return _used(TOTAL);
    }

    // ---- redemption ----

    /// @notice Redeems USDC from a single finalized `ChargeDeposit` (`quote.originDepositId`).
    function redeem(
        RedeemTypes.RedeemOrderQuote calldata quote,
        bytes calldata quoterSig,
        RedeemTypes.WitnessAttestation calldata att,
        bytes calldata witnessSig
    ) external guarded returns (bytes32 redeemId) {
        if (quote.originDepositId == bytes32(0)) revert InvalidQuote();
        redeemId = _verifyAndRecord(quote, quoterSig, att, witnessSig);
        emit Redeemed(
            redeemId, quote.originDepositId, quote.beneficiary, quote.wonAmount, quote.usdcAmount, att.sourceBlockHash
        );
        IChargeDepositSpender(chargeDeposit).spend(quote.originDepositId, quote.usdcAmount, quote.beneficiary);
    }

    /// @notice Redeems USDC by splitting across multiple finalized `ChargeDeposit` records whose
    /// `amounts` sum to exactly `quote.usdcAmount`. If `quote.originDepositId` is non-zero, it must
    /// be listed as `depositIds[0]`.
    function redeemFromMultipleDeposits(
        bytes32[] calldata depositIds,
        uint256[] calldata amounts,
        RedeemTypes.RedeemOrderQuote calldata quote,
        bytes calldata quoterSig,
        RedeemTypes.WitnessAttestation calldata att,
        bytes calldata witnessSig
    ) external guarded returns (bytes32 redeemId) {
        uint256 count = depositIds.length;
        if (count == 0 || count != amounts.length || count > MAX_SPLIT_DEPOSITS) revert InvalidSplit();
        if (quote.originDepositId != bytes32(0) && depositIds[0] != quote.originDepositId) revert InvalidSplit();

        uint256 sum;
        for (uint256 i; i < count; ++i) {
            if (depositIds[i] == bytes32(0) || amounts[i] == 0) revert InvalidSplit();
            for (uint256 j; j < i; ++j) {
                if (depositIds[i] == depositIds[j]) revert InvalidSplit();
            }
            sum += amounts[i];
        }
        if (sum != quote.usdcAmount) revert InvalidSplit();

        redeemId = _verifyAndRecord(quote, quoterSig, att, witnessSig);
        emit Redeemed(
            redeemId, quote.originDepositId, quote.beneficiary, quote.wonAmount, quote.usdcAmount, att.sourceBlockHash
        );
        for (uint256 i; i < count; ++i) {
            emit RedeemSplitSpent(redeemId, depositIds[i], quote.beneficiary, amounts[i]);
            IChargeDepositSpender(chargeDeposit).spend(depositIds[i], amounts[i], quote.beneficiary);
        }
    }

    function _verifyAndRecord(
        RedeemTypes.RedeemOrderQuote calldata quote,
        bytes calldata quoterSig,
        RedeemTypes.WitnessAttestation calldata att,
        bytes calldata witnessSig
    ) private returns (bytes32 redeemId) {
        if (block.chainid != chainId) revert WrongChain();
        if (relay == address(0) || msg.sender != relay) revert Unauthorized();
        if (redeemsPaused) revert RedeemsPaused();

        redeemId = redeemIdOf(quote);
        if (redeemed[redeemId]) revert AlreadyRedeemed();

        if (
            quote.board == address(0) || quote.beneficiary == address(0) || quote.beneficiary == address(this)
                || quote.beneficiary == chargeDeposit
        ) revert InvalidQuote();
        if (quote.wonAmount == 0 || quote.usdcAmount == 0) revert InvalidAmount();
        if (quote.rate < minRate || quote.rate > maxRate) revert InvalidRate();
        uint256 maxUsdc = RedeemTypes.usdcFor(quote.wonAmount, quote.rate);
        if (maxUsdc == 0 || quote.usdcAmount > maxUsdc) revert InvalidQuote();
        if (block.timestamp > uint256(quote.quoteExpiry) + REDEEM_WINDOW) revert InvalidTime();

        if (
            att.redeemId != redeemId || att.sourceChainId != sourceChainId || att.vaultContract != sourceVault
                || att.sourceBlockHash == bytes32(0) || att.sourceBlockNumber == 0
        ) revert InvalidAttestation();
        if (block.timestamp > att.validUntil || att.validUntil > block.timestamp + LONGEST_SIGNATURE) {
            revert InvalidTime();
        }

        if (quoter == address(0) || RedeemTypes.recover(redeemId, quoterSig) != quoter) revert Unauthorized();
        if (witness == address(0) || RedeemTypes.recover(attestationDigest(att), witnessSig) != witness) {
            revert Unauthorized();
        }

        _count(quote.board, quote.beneficiary, quote.usdcAmount);

        redeemed[redeemId] = true;
        records[redeemId] = RedeemRecord({
            originDepositId: quote.originDepositId,
            board: quote.board,
            beneficiary: quote.beneficiary,
            wonAmount: quote.wonAmount,
            usdcAmount: quote.usdcAmount,
            rate: quote.rate,
            redeemedAt: uint64(block.timestamp),
            sourceBlockNumber: att.sourceBlockNumber,
            sourceBlockHash: att.sourceBlockHash
        });
    }

    // ---- pause & limits ----

    function pauseRedeems() external onlyPauser {
        redeemsPaused = true;
        pauseRound += 1;
        emit RedeemsPausedSet(true);
    }

    function pauseRedeemsBySigners(uint256 until, bytes[2] calldata signatures) external {
        if (redeemsPaused) revert InvalidState();
        _checkTwo(PAUSE_BY_SIGNERS, bytes32(0), pauseRound, until, signatures);
        redeemsPaused = true;
        pauseRound += 1;
        emit RedeemsPausedSet(true);
    }

    function unpauseRedeems(uint256 until, bytes[2] calldata signatures) external {
        _checkTwo(UNPAUSE, bytes32(0), pauseRound, until, signatures);
        redeemsPaused = false;
        pauseRound += 1;
        emit RedeemsPausedSet(false);
    }

    function lowerLimits(Limits calldata next) external onlyPauser {
        Limits memory current = limits;
        if (
            next.perTxMaxUsdc > current.perTxMaxUsdc || next.accountDailyUsdc > current.accountDailyUsdc
                || next.totalDailyUsdc > current.totalDailyUsdc
        ) revert InvalidParameters();
        limits = next;
        emit LimitsChanged(next);
    }

    function raiseLimits(Limits calldata next, bytes32 salt) external {
        _apply(RAISE_LIMITS, abi.encode(next), salt);
        if (!_validLimits(next)) revert InvalidParameters();
        limits = next;
        emit LimitsChanged(next);
    }

    // ---- ChargeGovernance hooks & rolling limits ----

    function _shape(bytes32 kind) internal pure override returns (uint256, uint256) {
        if (kind == RAISE_LIMITS) return (96, 0);
        return super._shape(kind);
    }

    function _seatAccepted(bytes32 key) internal view override returns (bool) {
        return seatAccepted[key];
    }

    function _acceptSeat(bytes32 key) internal override {
        seatAccepted[key] = true;
    }

    function _count(address board, address beneficiary, uint256 usdcAmount) private {
        Limits memory limit = limits;
        if (usdcAmount > limit.perTxMaxUsdc) revert LimitExceeded();
        _take(keccak256(abi.encode(BOARD, board)), usdcAmount, limit.accountDailyUsdc);
        _take(keccak256(abi.encode(BENEFICIARY, beneficiary)), usdcAmount, limit.accountDailyUsdc);
        _take(TOTAL, usdcAmount, limit.totalDailyUsdc);
    }

    function _take(bytes32 key, uint256 usdcAmount, uint256 limit) private {
        if (_used(key) + usdcAmount > limit) revert LimitExceeded();
        uint64 hour = uint64(block.timestamp / 1 hours);
        Bucket storage bucket = windows[key][hour % BUCKETS];
        if (bucket.hour != hour) {
            bucket.hour = hour;
            bucket.amount = 0;
        }
        // The sum stays within the limit checked above, and no limit exceeds uint128.max.
        // forge-lint: disable-next-line(unsafe-typecast)
        bucket.amount += uint128(usdcAmount);
    }

    function _used(bytes32 key) private view returns (uint256 sum) {
        uint64 hour = uint64(block.timestamp / 1 hours);
        Bucket[25] storage buckets = windows[key];
        for (uint256 i; i < BUCKETS; ++i) {
            Bucket memory bucket = buckets[i];
            if (bucket.hour <= hour && bucket.hour + 24 >= hour) sum += bucket.amount;
        }
    }

    function _validLimits(Limits memory next) private pure returns (bool) {
        uint256 most = type(uint128).max;
        return next.perTxMaxUsdc > 0 && next.perTxMaxUsdc <= most && next.accountDailyUsdc <= most
            && next.totalDailyUsdc <= most;
    }
}
