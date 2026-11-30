// SPDX-License-Identifier: MIT
pragma solidity ^0.8.30;

/// @title Settings that wait a day before they take effect.
/// @notice A change is named by its key: the keccak256 of its kind and its arguments, ABI-encoded. One key waits at
/// most once at a time. Each scheduling gets a new serial, and the change id is the key with that serial, so a cancel
/// signed for one scheduling never stops a later one. A change can be applied from its ready time for `WINDOW`;
/// after that it has lapsed and must be scheduled again.
library DelayedChanges {
    uint64 internal constant DELAY = 24 hours;
    uint64 internal constant WINDOW = 3 days;

    struct Pending {
        uint64 readyAt; // 0: nothing waits under this key
        uint64 serial;
    }

    /// @dev `subject` is the merchant a change is about; zero when the change is about no merchant.
    struct Entry {
        bytes32 key;
        bytes32 subject;
    }

    struct Book {
        uint64 serial;
        mapping(bytes32 => Pending) pending;
        mapping(bytes32 => Entry) entries;
    }

    error ChangeWaiting();
    error ChangeNotScheduled();
    error ChangeNotReady();
    error ChangeLapsed();

    function keyOf(bytes32 kind, bytes memory arguments) internal pure returns (bytes32) {
        return keccak256(abi.encode(kind, arguments));
    }

    function idOf(bytes32 key, uint64 serial) internal pure returns (bytes32) {
        return keccak256(abi.encode(key, serial));
    }

    /// @dev `delay` is `DELAY` except where a contract allows a change at once (a setup that has not ended).
    function schedule(Book storage book, bytes32 key, bytes32 subject, uint64 delay)
        internal
        returns (bytes32 id, uint64 readyAt, uint64 lapsesAt)
    {
        Pending storage pending = book.pending[key];
        if (pending.readyAt != 0 && block.timestamp <= uint256(pending.readyAt) + WINDOW) revert ChangeWaiting();
        uint64 serial = ++book.serial;
        readyAt = uint64(block.timestamp) + delay;
        lapsesAt = readyAt + WINDOW;
        book.pending[key] = Pending(readyAt, serial);
        id = idOf(key, serial);
        book.entries[id] = Entry(key, subject);
    }

    /// @notice Uses up the waiting change of `key`. Reverts unless it is ready and has not lapsed.
    function consume(Book storage book, bytes32 key) internal returns (bytes32 id) {
        Pending memory pending = book.pending[key];
        if (pending.readyAt == 0) revert ChangeNotScheduled();
        if (block.timestamp < pending.readyAt) revert ChangeNotReady();
        if (block.timestamp > uint256(pending.readyAt) + WINDOW) revert ChangeLapsed();
        delete book.pending[key];
        id = idOf(key, pending.serial);
    }

    /// @notice Stops the change with this id while it waits or is ready. Returns its key and subject.
    function cancel(Book storage book, bytes32 id) internal returns (bytes32 key, bytes32 subject) {
        (bool waits, Entry memory entry) = _waiting(book, id);
        if (!waits) revert ChangeNotScheduled();
        delete book.pending[entry.key];
        return (entry.key, entry.subject);
    }

    /// @notice Drops whatever waits under `key`, without asking whether it is ready.
    function drop(Book storage book, bytes32 key) internal returns (bool dropped, bytes32 id) {
        Pending memory pending = book.pending[key];
        if (pending.readyAt == 0) return (false, 0);
        delete book.pending[key];
        return (true, idOf(key, pending.serial));
    }

    /// @notice Whether the change id still waits (or is ready, or lapsed but not replaced), and what it is about.
    function subjectOf(Book storage book, bytes32 id) internal view returns (bool waits, bytes32 subject) {
        Entry memory entry;
        (waits, entry) = _waiting(book, id);
        subject = entry.subject;
    }

    /// @notice The id and ready time of the change waiting under `key`; zeros if none waits.
    function status(Book storage book, bytes32 key) internal view returns (bytes32 id, uint64 readyAt) {
        Pending memory pending = book.pending[key];
        if (pending.readyAt == 0) return (0, 0);
        return (idOf(key, pending.serial), pending.readyAt);
    }

    function _waiting(Book storage book, bytes32 id) private view returns (bool, Entry memory entry) {
        entry = book.entries[id];
        if (entry.key == 0) return (false, entry);
        Pending memory pending = book.pending[entry.key];
        return (pending.readyAt != 0 && idOf(entry.key, pending.serial) == id, entry);
    }
}
