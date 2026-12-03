# LanGram API — registration prototype

The bot issues an app-only identifier such as `LG-RU-1234-5678`. It is deliberately **not a telephone number**, cannot receive SMS/calls, and must not be presented as one.

## Bot flow
1. User opens the LanGram bot and presses "Получить LanGram ID".
2. Bot calls `POST /internal/registration/id` with its Telegram chat ID.
3. User enters the ID in the LanGram app.
4. App calls `POST /v1/auth/begin` with `virtual_id`, `display_name`, and `password`.
5. API sends a one-time six-digit code to the same Telegram chat.
6. App calls `POST /v1/auth/confirm` with `virtual_id` and `code`.

## Endpoints
- `GET /health`
- `POST /internal/registration/id` — internal bot endpoint protected by `X-Internal-Key` / `BOT_INTERNAL_KEY`.
- `POST /v1/auth/begin`
- `POST /v1/auth/confirm`
- `POST /v1/auth/login`

This is a development prototype. Before public use, add rate limiting, code-attempt limits, unique ID collision retries, session revocation, secure token storage, HTTPS, privacy disclosures, and production-grade authentication.


## Android client wiring
The Android app calls `/v1/auth/begin`, `/v1/auth/confirm`, and `/v1/auth/login`. It currently keeps the returned token only in Compose state (not persisted), and the post-login screens are placeholders. Configure `API_BASE` for your test environment. Do not ship the development cleartext configuration; use HTTPS and secure token storage.

## Chat API (prototype, REST polling)

All chat routes require `Authorization: Bearer <token>` returned by `/v1/auth/confirm` or `/v1/auth/login`.

- `GET /v1/chats` — list chats the authenticated user belongs to.
- `POST /v1/chats` — create a direct chat or group. JSON: `{"title":"Project","member_virtual_ids":["LG-RU-1234-5678"]}`. For a direct conversation, send one member ID and leave title empty. For a named group, set title and provide member IDs.
- `GET /v1/chats/{chatID}/messages` — fetch up to the latest 100 messages.
- `POST /v1/chats/{chatID}/messages` — JSON `{"body":"Hello"}`; body limit 4000 characters.

Membership is checked for listing/sending. This milestone is REST-based; WebSocket delivery, pagination, read receipts, media, message editing/deletion, and rate limiting remain future work. The custom signed bearer token is a prototype and should be replaced with a reviewed session/JWT implementation with revocation before public deployment.


## NFTs (MVP)

All endpoints require `Authorization: Bearer <token>`.

- `GET /v1/nfts` — current user's NFTs/drafts, newest first.
- `POST /v1/nfts` — create an off-chain NFT draft. JSON: `{ "name": "...", "description": "...", "image_url": "https://...", "metadata_uri": "ipfs://...", "chain": "polygon" }`.
- Allowed chain labels: `polygon`, `ethereum`, `base`, `arbitrum`, `optimism`, `solana`, `testnet`.
- Draft status is `draft`; this API does not mint on-chain or verify imported ownership. Production minting requires wallet signing, chain RPC, contract deployment and transaction/event verification.
