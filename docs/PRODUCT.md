# LanGram — Product brief

## Product direction
LanGram is an independent messenger with collectible digital gifts as a major differentiator. It is not a Telegram client and does not depend on Telegram's servers.

## First release (MVP)
1. Invite-only registration, usernames, profiles and privacy settings.
2. One-to-one text messaging with delivery/read state.
3. Group chats and broadcast channels.
4. Image/file sharing with size limits and abuse reporting.
5. Digital gifts: catalog, rarity attributes, unique serial number, inventory and transfer history.
6. Marketplace foundation: listings and internal ledger; no cash-out or crypto trading in the first release.
7. Admin tools: invite creation/revocation, user moderation, gift collection publishing and audit log.

## Gift model
A gift instance should have an immutable instance ID and serial number, a collection ID, model/background/symbol attributes, current owner, creation time, and transfer history. Rarity must be derived from published collection rules, not silently changed after release.

## Trust and safety
- Rate-limit registration, login, messaging and gift transfers.
- Store password hashes using a modern password hashing algorithm.
- Use TLS, encrypted backups and least-privilege database credentials.
- Keep an append-only audit trail for administrative actions and gift transfers.
- Clearly disclose that first-release gifts are platform collectibles, not automatically blockchain NFTs or investments.
- Provide reporting, blocking and moderation workflows before opening registration.

## Roadmap
Phase 1: identity and server foundation.
Phase 2: real-time messaging.
Phase 3: groups, channels and media.
Phase 4: collectible gifts and inventory.
Phase 5: marketplace and admin panel.
Phase 6: calls, push notifications and desktop client.
