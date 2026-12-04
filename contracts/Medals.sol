// SPDX-License-Identifier: Apache-2.0
pragma solidity 0.8.38;

import {ERC721} from "@openzeppelin/contracts/token/ERC721/ERC721.sol";
import {ERC721Burnable} from "@openzeppelin/contracts/token/ERC721/extensions/ERC721Burnable.sol";

/// @title Fair Word Game medals
/// @notice Gold, silver and bronze medal NFTs (ERC-721). Holders can transfer and
/// burn them. Only the WordGame contract that deployed this contract can mint.
///
/// Token ids encode the round and the rank: tokenId = roundId * 10 + rank, where
/// rank 1 = gold, 2 = silver, 3 = bronze.
///
/// Limitation: one medal per rank, so there are no ties. Two correct guesses in
/// the same block still get different ranks, in the order the validator put
/// them in the block, which is somewhat arbitrary.
contract Medals is ERC721, ERC721Burnable {
    /// The WordGame contract: the only account allowed to mint.
    address public immutable game;

    /// Base of every tokenURI, fixed at deployment
    string private _metadataBaseURI;

    error WrongGame(address caller);

    constructor(string memory metadataBaseURI) ERC721("Fair Word Game Medal", "FWGM") {
        game = msg.sender;
        _metadataBaseURI = metadataBaseURI;
    }

    /// Mint a medal. Called by WordGame when a round is finalized.
    function mint(address to, uint256 tokenId) external {
        if (msg.sender != game) revert WrongGame(msg.sender);
        // reverts if tokenId already exists
        _mint(to, tokenId);
    }

    /// tokenURI(id) = metadataBaseURI + id.
    function _baseURI() internal view override returns (string memory) {
        return _metadataBaseURI;
    }
}
