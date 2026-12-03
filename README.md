# LanGram

LanGram is an independent messaging platform. This repository is the initial development scaffold:
- `server/` — Go HTTP API and PostgreSQL schema
- `android/` — Android app shell using Kotlin and Jetpack Compose
- `docs/` — product scope and API notes

## Current status
This is a starter scaffold, not a production-ready messenger. It includes a health endpoint, invite-only account registration API, login API, and a minimal Android shell. Chat delivery, media, gifts, marketplace, push notifications, calls, and admin UI are planned next.

## Requirements
- Go 1.23+
- Docker + Docker Compose
- Android Studio (current stable) with Android SDK

## Run the server
1. Copy `.env.example` to `.env` and set `TELEGRAM_BOT_TOKEN` from BotFather.
2. Copy `server/.env.example` to `server/.env` and set a long random `TOKEN_SECRET`.
3. From the repository root run:
   ```bash
   docker compose up --build
   ```
3. Health check: `http://localhost:8080/health`

The initial migration is applied automatically by PostgreSQL when the database is first created.

## API
- `GET /health`
- `POST /v1/auth/begin`
- `POST /v1/auth/confirm`
- `POST /v1/auth/login`

See `docs/API.md` for request examples.

## Important security notes
- Use HTTPS in any deployment outside localhost.
- Keep `TOKEN_SECRET` private and rotate it if exposed.
- Do not use real personal data while testing this scaffold.
- The initial token implementation is intentionally small and should be replaced with a reviewed authentication/session design before public launch.

The bot issues `LG-RU-XXXX-XXXX` app IDs. These are fictional LanGram identifiers, not phone numbers and cannot receive calls or SMS. Never describe them as real Russian phone numbers.


## Android auth integration update

The Compose client now has login, registration-start, Telegram-code confirmation, and a signed-in shell. Emulator API base is `http://10.0.2.2:8080` in `android/app/src/main/java/com/langram/app/MainActivity.kt`; change it for a physical device or deploy behind HTTPS. Cleartext traffic is enabled for local development only and must be disabled for production.


## Chat API milestone
Added PostgreSQL chat/member/message tables (migration `003_chats.sql`) and authenticated REST endpoints for listing chats, creating direct/group chats, fetching recent messages, and sending text messages. Docker Compose now mounts migration 003 and defines the bot as a service. This is not yet real-time: WebSocket, client chat UI, rate limits, pagination, and session revocation remain.

## WebSocket чат (реaltime)

После авторизации подключайтесь к `GET /v1/ws?chat_id=<UUID>` с заголовком
`Authorization: Bearer <token>` и Upgrade WebSocket. Сервер проверяет подпись
токена и членство пользователя в чате до Upgrade.

События от сервера:
- `{"type":"message","message":{...}}` — новое сообщение; REST `POST /v1/chats/{chatID}/messages`
  сохраняет сообщение в PostgreSQL и публикует событие всем активным сокетам комнаты.
- `{"type":"presence","user_id":"...","online":true|false}` — подключение/отключение сокета.
- `{"type":"typing","user_id":"...","typing":true|false}` — индикатор набора.

Клиент может отправлять JSON `{"type":"typing","typing":true}`. Сообщения отправляйте
через REST, чтобы они гарантированно сохранялись в БД. Это MVP: presence отражает
активные WebSocket-соединения в текущем процессе, а не долговременный статус.
Для нескольких экземпляров API понадобится Redis/pub-sub или PostgreSQL NOTIFY.

## Push-уведомления и непрочитанные

Добавлена миграция `004_devices_and_reads.sql`: таблица FCM-токенов устройств и отметки
прочтения. API регистрирует токен через `PUT /v1/devices/fcm`, удаляет через
`DELETE /v1/devices/fcm`; `POST /v1/chats/{chatID}/read` отмечает чат прочитанным.
Список чатов возвращает `unread_count`.

Для включения реальных push:
1. Создайте Firebase project и Android app с package `com.langram.app`.
2. В Android Gradle project properties задайте `FCM_API_KEY`, `FCM_APP_ID`,
   `FCM_PROJECT_ID`, `FCM_SENDER_ID` (можно передать как `-P...`).
3. Положите Firebase Admin service-account JSON в `server/firebase-service-account.json`
   (не коммитьте файл). Для API добавьте в `docker-compose.yml` mount
   `./server/firebase-service-account.json:/run/secrets/firebase-service-account.json:ro`
   и environment `GOOGLE_APPLICATION_CREDENTIALS=/run/secrets/firebase-service-account.json`.
4. Пересоберите приложение и API. Android клиент сам получает и регистрирует FCM token.

Если Firebase credentials не настроены, REST/realtime и unread counts продолжают работать,
а отправка push отключена. Docker init scripts выполняются только при создании пустого
Postgres volume; для существующей базы примените миграцию 004 вручную.

Пример сборки с Firebase-параметрами (из каталога `android`, если установлен Gradle wrapper):
`gradle assembleDebug -PFCM_API_KEY=... -PFCM_APP_ID=... -PFCM_PROJECT_ID=... -PFCM_SENDER_ID=...`.
Для физического Android-устройства измените API URL `10.0.2.2` на адрес доступного HTTPS API.

## Группы и каналы

- Группы создаются через `POST /v1/chats` с несколькими `member_virtual_ids` и/или названием.
  Создатель группы может добавлять участников через `POST /v1/chats/{chatID}/members`
  (`virtual_id`) и удалять через `DELETE /v1/chats/{chatID}/members/{virtualID}`.
- Каналы: `GET/POST /v1/channels` — каталог и создание; подписка/отписка через
  `POST/DELETE /v1/channels/{channelID}/subscribe`; лента `GET /v1/channels/{channelID}/posts`;
  публикация владельцем/администратором `POST /v1/channels/{channelID}/posts`.
- Подписчики получают FCM push на новые публикации, если Firebase настроен.

Миграция `005_channels.sql` создаёт каналы, подписки и публикации. Для существующего
Postgres volume примените её вручную; docker-entrypoint-initdb scripts работают только
при первичной инициализации тома.

Миграция `006_message_actions.sql` добавляет soft-delete/edit timestamps и реакции.
Сообщения редактировать/удалять может только автор; реакция toggles per-user emoji.

## NFT MVP (new)

The Collections tab is now an authenticated NFT draft inventory. API endpoints:

- `GET /v1/nfts` — current user's NFT/draft inventory.
- `POST /v1/nfts` — create a draft with `name`, optional `description`, `image_url` (HTTPS/IPFS), optional `metadata_uri`, and `chain` (polygon/ethereum/base/arbitrum/optimism/solana/testnet).

**Important:** this milestone is off-chain metadata and draft management, not live minting. Do not treat draft records as minted tokens or verified ownership. Real minting needs a wallet-signing flow, contract(s), chain RPC/provider, transaction confirmation and event-based ownership verification. The `007_nfts.sql` migration is mounted for fresh PostgreSQL volumes; for an existing volume apply it manually: `docker compose exec -T db psql -U langram -d langram < server/migrations/007_nfts.sql`.

## Получить APK через GitHub Actions

В архив добавлен workflow `.github/workflows/android-apk.yml`.

1. Создайте репозиторий на GitHub и загрузите туда содержимое папки `LanGram`.
2. Откройте вкладку **Actions** и выберите **Build Android APK**.
3. Нажмите **Run workflow** (или дождитесь автоматического запуска после push).
4. После успешной сборки откройте запуск workflow и скачайте артефакт **LanGram-debug-apk**.
5. Распакуйте артефакт — внутри будет `app-debug.apk`. Перенесите его на Android и установите. Для установки может потребоваться разрешить установку приложений из этого источника.

Это debug APK для тестирования, не подписанный релизный APK для публикации в Google Play.

## LanGram brand assets
- `branding/LanGram-logo-full.png` — full branded logo artwork.
- `branding/LanGram-app-icon.png` — square app icon artwork.
- Android launcher icon is wired through `android:icon` in the manifest and stored at `android/app/src/main/res/drawable-nodpi/ic_launcher.png`.

## Android release APK (signed)

The launcher icon is branded with the LanGram artwork at `android/app/src/main/res/drawable-nodpi/ic_launcher.png`.

For a signed release, create a private keystore locally (keep it backed up and never commit it):

```bash
keytool -genkeypair -v -keystore langram-release.jks -alias langram -keyalg RSA -keysize 2048 -validity 10000
base64 -w 0 langram-release.jks
```

In GitHub repository **Settings → Secrets and variables → Actions**, add secrets:
`ANDROID_KEYSTORE_BASE64` (base64 output), `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, and `ANDROID_KEY_PASSWORD`.
Run **Actions → Build Android APK → Run workflow**. Download `LanGram-signed-release-apk` from the completed workflow run. If secrets are not configured, only the debug APK artifact is produced. The signing key is not included in this repository/archive.

For local signing, export `ANDROID_KEYSTORE_PATH`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, and `ANDROID_KEY_PASSWORD`, then run `./gradlew :app:assembleRelease` from the `android` directory.
