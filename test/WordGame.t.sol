// SPDX-License-Identifier: Apache-2.0
pragma solidity 0.8.38;

import {Test} from "forge-std/Test.sol";
import {IERC721Errors} from "@openzeppelin/contracts/interfaces/draft-IERC6093.sol";
import {WordGame} from "../contracts/WordGame.sol";
import {Medals} from "../contracts/Medals.sol";

contract WordGameTest is Test {
    uint64 constant WINDOW = 60;
    uint64 constant ROUND = 7;
    bytes32 constant SALT = "solution salt";

    WordGame game;
    Medals medals;
    uint64 deadline;

    address gamemaster = makeAddr("gamemaster");
    address alice = makeAddr("alice");
    address bob = makeAddr("bob");
    address carol = makeAddr("carol");
    address dave = makeAddr("dave");

    function setUp() public {
        game = new WordGame("http://localhost:8080/metadata/", WINDOW);
        medals = game.medals();
        deadline = uint64(block.timestamp) + 100;
    }

    // ----- helpers -----

    function startRound() internal {
        vm.prank(gamemaster);
        game.startRound(ROUND, keccak256(abi.encode("CRANE", SALT, ROUND)), deadline);
    }

    function guessSalt(address player) internal pure returns (bytes32) {
        return keccak256(abi.encode("guess salt", player));
    }

    function commitGuess(address player, string memory word) internal {
        vm.prank(player);
        game.commitGuess(ROUND, keccak256(abi.encode(word, guessSalt(player), ROUND, player)));
    }

    function revealSolution() internal {
        vm.prank(gamemaster);
        game.revealSolution(ROUND, "CRANE", SALT);
    }

    function revealGuess(address player, string memory word) internal {
        vm.prank(player);
        game.revealGuess(ROUND, word, guessSalt(player));
    }

    // ----- deploy and start -----

    function test_DeployRejectsZeroRevealWindow() public {
        vm.expectRevert(WordGame.RevealWindowIsZero.selector);
        new WordGame("http://localhost:8080/metadata/", 0);
    }

    function test_MedalsBelongToGame() public view {
        assertEq(medals.game(), address(game));
        assertEq(game.revealWindow(), WINDOW);
    }

    function test_StartRoundChecks() public {
        vm.expectRevert(WordGame.RoundIdIsZero.selector);
        game.startRound(0, bytes32(0), deadline);

        vm.expectRevert(abi.encodeWithSelector(WordGame.DeadlineNotInFuture.selector, uint64(block.timestamp)));
        game.startRound(ROUND, bytes32(0), uint64(block.timestamp));

        startRound();
        vm.expectRevert(abi.encodeWithSelector(WordGame.RoundAlreadyExists.selector, ROUND));
        game.startRound(ROUND, bytes32(0), deadline);
    }

    // ----- commit -----

    function test_CommitChecks() public {
        vm.expectRevert(abi.encodeWithSelector(WordGame.RoundNotFound.selector, ROUND));
        commitGuess(alice, "CRANE");

        startRound();
        commitGuess(alice, "CRANE");
        vm.expectRevert(abi.encodeWithSelector(WordGame.GuessAlreadyCommitted.selector, ROUND, alice));
        commitGuess(alice, "SLATE");

        vm.warp(deadline);
        vm.expectRevert(abi.encodeWithSelector(WordGame.DeadlinePassed.selector, ROUND, deadline));
        commitGuess(bob, "CRANE");
    }

    // ----- reveal solution -----

    function test_RevealSolutionChecks() public {
        startRound();
        vm.expectRevert(abi.encodeWithSelector(WordGame.DeadlineNotReached.selector, ROUND, deadline));
        revealSolution();

        vm.warp(deadline);
        vm.prank(alice);
        vm.expectRevert(abi.encodeWithSelector(WordGame.WrongGamemaster.selector, ROUND, alice));
        game.revealSolution(ROUND, "CRANE", SALT);

        vm.prank(gamemaster);
        vm.expectRevert(abi.encodeWithSelector(WordGame.SolutionDoesNotMatchCommit.selector, ROUND));
        game.revealSolution(ROUND, "SLATE", SALT);

        revealSolution();
        vm.expectRevert(abi.encodeWithSelector(WordGame.SolutionAlreadyRevealed.selector, ROUND));
        revealSolution();
    }

    function test_SolutionCannotBeRevealedAfterWindow() public {
        startRound();
        vm.warp(deadline + WINDOW);
        vm.expectRevert(abi.encodeWithSelector(WordGame.RevealWindowClosed.selector, ROUND, deadline + WINDOW));
        revealSolution();
    }

    // ----- reveal guesses -----

    function test_RevealGuessChecks() public {
        startRound();
        commitGuess(alice, "CRANE");
        vm.warp(deadline);

        vm.expectRevert(abi.encodeWithSelector(WordGame.SolutionNotRevealed.selector, ROUND));
        revealGuess(alice, "CRANE");

        revealSolution();
        vm.expectRevert(abi.encodeWithSelector(WordGame.GuessNotCommitted.selector, ROUND, bob));
        revealGuess(bob, "CRANE");

        vm.expectRevert(abi.encodeWithSelector(WordGame.GuessDoesNotMatchCommit.selector, ROUND, alice));
        revealGuess(alice, "SLATE");

        revealGuess(alice, "CRANE");
        vm.expectRevert(abi.encodeWithSelector(WordGame.GuessAlreadyRevealed.selector, ROUND, alice));
        revealGuess(alice, "CRANE");
    }

    function test_GuessCannotBeRevealedAfterWindow() public {
        startRound();
        commitGuess(alice, "CRANE");
        vm.warp(deadline);
        revealSolution();

        vm.warp(deadline + WINDOW);
        vm.expectRevert(abi.encodeWithSelector(WordGame.RevealWindowClosed.selector, ROUND, deadline + WINDOW));
        revealGuess(alice, "CRANE");
    }

    // ----- finalize -----

    function test_FinalizeChecks() public {
        startRound();
        vm.expectRevert(abi.encodeWithSelector(WordGame.RevealWindowNotOver.selector, ROUND, deadline + WINDOW));
        game.finalize(ROUND);

        vm.warp(deadline + WINDOW);
        game.finalize(ROUND);
        vm.expectRevert(abi.encodeWithSelector(WordGame.RoundAlreadyFinalized.selector, ROUND));
        game.finalize(ROUND);
    }

    /// Ranks follow the commit order, even when guesses are revealed in reverse.
    function test_PodiumFollowsCommitOrder() public {
        startRound();
        commitGuess(alice, "CRANE");
        commitGuess(bob, "CRANE");
        commitGuess(carol, "CRANE");
        commitGuess(dave, "CRANE"); // fourth: no medal
        vm.warp(deadline);
        revealSolution();

        revealGuess(dave, "CRANE");
        revealGuess(carol, "CRANE");
        revealGuess(bob, "CRANE");
        revealGuess(alice, "CRANE");

        vm.warp(deadline + WINDOW);
        vm.prank(makeAddr("anyone"));
        game.finalize(ROUND);

        assertEq(game.winners(ROUND, 1), alice);
        assertEq(game.winners(ROUND, 2), bob);
        assertEq(game.winners(ROUND, 3), carol);
        assertEq(medals.ownerOf(71), alice);
        assertEq(medals.ownerOf(72), bob);
        assertEq(medals.ownerOf(73), carol);
        assertEq(medals.balanceOf(dave), 0);
        assertEq(medals.tokenURI(71), "http://localhost:8080/metadata/71");
    }

    function test_WrongGuessWinsNothing() public {
        startRound();
        commitGuess(alice, "SLATE");
        vm.warp(deadline);
        revealSolution();
        revealGuess(alice, "SLATE");

        vm.warp(deadline + WINDOW);
        game.finalize(ROUND);
        assertEq(game.winners(ROUND, 1), address(0));
    }

    function test_RoundWithoutSolutionIsVoided() public {
        startRound();
        commitGuess(alice, "CRANE");

        vm.warp(deadline + WINDOW);
        vm.expectEmit();
        emit WordGame.RoundVoided(ROUND);
        game.finalize(ROUND);
        assertEq(game.winners(ROUND, 1), address(0));
    }

    // ----- medals -----

    function test_OnlyGameCanMint() public {
        vm.prank(alice);
        vm.expectRevert(abi.encodeWithSelector(Medals.WrongGame.selector, alice));
        medals.mint(alice, 11);
    }

    function test_TransferKeepsWinnerAndOnlyHolderBurns() public {
        test_PodiumFollowsCommitOrder();

        vm.prank(alice);
        medals.transferFrom(alice, dave, 71);
        assertEq(medals.ownerOf(71), dave);
        assertEq(game.winners(ROUND, 1), alice);

        vm.prank(alice);
        vm.expectRevert(abi.encodeWithSelector(IERC721Errors.ERC721InsufficientApproval.selector, alice, 72));
        medals.burn(72);

        vm.prank(bob);
        medals.burn(72);
        assertEq(medals.balanceOf(bob), 0);
    }
}
