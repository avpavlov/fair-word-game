// SPDX-License-Identifier: Apache-2.0
pragma solidity 0.8.38;

import {Medals} from "./Medals.sol";

/// @title Fair Word Game
/// @notice Rounds of a commit-reveal word game. The first three correct guesses win medals.
///
/// Round timeline:
///   before deadline:   gamemaster starts the round, players commit guesses
///   reveal window:     gamemaster reveals the solution, then players reveal guesses
///   after the window:  anyone finalizes: medals are minted, or the round is voided
///                      if the solution was never revealed
contract WordGame {
    Medals public immutable medals;

    /// Length of every round's reveal window, in seconds. Fixed at deployment.
    uint64 public immutable revealWindow;

    struct Round {
        address gamemaster; // zero if the round doesn't exist
        bytes32 solutionCommit; // keccak256(abi.encode(word, salt, roundId))
        bytes32 solutionHash; // keccak256(word), set when the solution is revealed
        uint64 deadline;
        uint64 revealDeadline; // deadline + revealWindow
        bool solutionRevealed;
        bool finalized;
        address[] podium; // correct players, earliest commit first, at most 3
    }

    struct Commit {
        bytes32 guessCommit; // keccak256(abi.encode(word, salt, roundId, player))
        uint64 seq; // commit order across all rounds
        bool revealed;
    }

    uint64 public commitCount;
    mapping(uint64 roundId => Round) public rounds;
    mapping(uint64 roundId => mapping(address player => Commit)) public commits;
    /// Who won each rank (1 = gold, 2 = silver, 3 = bronze). Unlike medal ownership,
    /// this never changes.
    mapping(uint64 roundId => mapping(uint8 rank => address)) public winners;

    event RoundStarted(uint64 indexed roundId, address indexed gamemaster, uint64 deadline, uint64 revealDeadline);
    event GuessCommitted(uint64 indexed roundId, address indexed player, uint64 seq);
    event SolutionRevealed(uint64 indexed roundId, string word);
    event GuessRevealed(uint64 indexed roundId, address indexed player, string word, bool correct);
    event MedalAwarded(uint64 indexed roundId, uint8 indexed rank, address indexed player, uint256 tokenId);
    event RoundFinalized(uint64 indexed roundId);
    event RoundVoided(uint64 indexed roundId);

    error RevealWindowIsZero();
    error RoundIdIsZero();
    error RoundAlreadyExists(uint64 roundId);
    error RoundNotFound(uint64 roundId);
    error RoundAlreadyFinalized(uint64 roundId);
    error WrongGamemaster(uint64 roundId, address caller);
    error DeadlineNotInFuture(uint64 deadline);
    error DeadlinePassed(uint64 roundId, uint64 deadline);
    error DeadlineNotReached(uint64 roundId, uint64 deadline);
    error RevealWindowClosed(uint64 roundId, uint64 revealDeadline);
    error RevealWindowNotOver(uint64 roundId, uint64 revealDeadline);
    error SolutionAlreadyRevealed(uint64 roundId);
    error SolutionNotRevealed(uint64 roundId);
    error SolutionDoesNotMatchCommit(uint64 roundId);
    error GuessAlreadyCommitted(uint64 roundId, address player);
    error GuessNotCommitted(uint64 roundId, address player);
    error GuessAlreadyRevealed(uint64 roundId, address player);
    error GuessDoesNotMatchCommit(uint64 roundId, address player);

    constructor(string memory medalsMetadataBaseURI, uint64 revealWindow_) {
        if (revealWindow_ == 0) revert RevealWindowIsZero();
        revealWindow = revealWindow_;
        medals = new Medals(medalsMetadataBaseURI);
    }

    /// The caller becomes the gamemaster. The caller picks roundId because the
    /// solution commit includes it, so a commit can't be reused in another round.
    function startRound(uint64 roundId, bytes32 solutionCommit, uint64 deadline) external {
        if (roundId == 0) revert RoundIdIsZero();
        Round storage round = rounds[roundId];
        if (round.gamemaster != address(0)) revert RoundAlreadyExists(roundId);
        if (deadline <= block.timestamp) revert DeadlineNotInFuture(deadline);

        round.gamemaster = msg.sender;
        round.solutionCommit = solutionCommit;
        round.deadline = deadline;
        round.revealDeadline = deadline + revealWindow;
        emit RoundStarted(roundId, msg.sender, deadline, round.revealDeadline);
    }

    function commitGuess(uint64 roundId, bytes32 guessCommit) external {
        Round storage round = _existing(roundId);
        if (block.timestamp >= round.deadline) revert DeadlinePassed(roundId, round.deadline);
        Commit storage commit = commits[roundId][msg.sender];
        if (commit.guessCommit != 0) revert GuessAlreadyCommitted(roundId, msg.sender);

        commit.guessCommit = guessCommit;
        commit.seq = ++commitCount;
        emit GuessCommitted(roundId, msg.sender, commit.seq);
    }

    /// The gamemaster reveals first, so they can't see the guesses and then refuse.
    function revealSolution(uint64 roundId, string calldata word, bytes32 salt) external {
        Round storage round = _existing(roundId);
        if (msg.sender != round.gamemaster) revert WrongGamemaster(roundId, msg.sender);
        if (block.timestamp < round.deadline) revert DeadlineNotReached(roundId, round.deadline);
        if (block.timestamp >= round.revealDeadline) revert RevealWindowClosed(roundId, round.revealDeadline);
        if (round.solutionRevealed) revert SolutionAlreadyRevealed(roundId);
        if (keccak256(abi.encode(word, salt, roundId)) != round.solutionCommit) revert SolutionDoesNotMatchCommit(roundId);

        round.solutionRevealed = true;
        round.solutionHash = keccak256(bytes(word));
        emit SolutionRevealed(roundId, word);
    }

    /// The hash includes msg.sender, so nobody can reveal someone else's guess.
    function revealGuess(uint64 roundId, string calldata word, bytes32 salt) external {
        Round storage round = _existing(roundId);
        if (!round.solutionRevealed) revert SolutionNotRevealed(roundId);
        if (block.timestamp >= round.revealDeadline) revert RevealWindowClosed(roundId, round.revealDeadline);
        Commit storage commit = commits[roundId][msg.sender];
        if (commit.guessCommit == 0) revert GuessNotCommitted(roundId, msg.sender);
        if (commit.revealed) revert GuessAlreadyRevealed(roundId, msg.sender);
        if (keccak256(abi.encode(word, salt, roundId, msg.sender)) != commit.guessCommit) {
            revert GuessDoesNotMatchCommit(roundId, msg.sender);
        }

        commit.revealed = true;
        bool correct = keccak256(bytes(word)) == round.solutionHash;
        if (correct) _addToPodium(roundId, round.podium, msg.sender, commit.seq);
        emit GuessRevealed(roundId, msg.sender, word, correct);
    }

    /// Anyone can call it once the reveal window is over.
    function finalize(uint64 roundId) external {
        Round storage round = _existing(roundId);
        if (block.timestamp < round.revealDeadline) revert RevealWindowNotOver(roundId, round.revealDeadline);
        if (round.finalized) revert RoundAlreadyFinalized(roundId);
        round.finalized = true;

        if (!round.solutionRevealed) {
            emit RoundVoided(roundId);
            return;
        }
        for (uint8 i = 0; i < round.podium.length; i++) {
            uint8 rank = i + 1;
            address player = round.podium[i];
            uint256 tokenId = uint256(roundId) * 10 + rank;
            winners[roundId][rank] = player;
            medals.mint(player, tokenId);
            emit MedalAwarded(roundId, rank, player, tokenId);
        }
        delete round.podium;
        emit RoundFinalized(roundId);
    }

    function _existing(uint64 roundId) private view returns (Round storage round) {
        round = rounds[roundId];
        if (round.gamemaster == address(0)) revert RoundNotFound(roundId);
    }

    /// Guesses can be revealed in any order, but ranks follow the commit order,
    /// so insert the player where their commit seq belongs. Keeps at most 3.
    function _addToPodium(uint64 roundId, address[] storage podium, address player, uint64 seq) private {
        uint256 pos = podium.length;
        while (pos > 0 && commits[roundId][podium[pos - 1]].seq > seq) pos--;
        if (pos == 3) return;

        if (podium.length < 3) podium.push();
        for (uint256 i = podium.length - 1; i > pos; i--) {
            podium[i] = podium[i - 1];
        }
        podium[pos] = player;
    }
}
