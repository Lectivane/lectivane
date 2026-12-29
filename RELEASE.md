# Lectivane 1.5.1-go.1

Find readers by their home server, control which events reach your inbox and sign in with Plex without choosing from a list of servers.

## What changed

- **Readers and accounts.** Owners and administrators can filter their lists by the exact server and search by name. The account panel shows the same origin. Two servers running the same app remain separate.
- **Plex sign-in.** After the owner approves a server proposed by an administrator, its manager can select and import readers. Readers choose **Continue with Plex** and authenticate on Plex. Lectivane checks the account and its access to the matching server. When the reader list is unavailable, the manager can issue a private invitation valid for 24 hours and confirm the request. Media stays on Plex.
- **Notifications.** Readers choose which request updates to receive by email and can pause availability alerts. Administrators can subscribe to events they handle, including approvals, and configure independent webhooks. The owner manages SMTP. Marking all notifications as read leaves decisions pending.
- **Library tools.** Import remains one click away. The management menu groups secondary actions. Sharing controls distinguish local reader access from sharing with another Lectivane server. The connector links to the illustrated guide in the interface language.
- **Interface.** A new passkey icon identifies the passkey option. Confidence scores stay together in the catalogue review. The public build uses generic icons for services whose logos have no confirmed redistribution terms.

## Upgrading from 1.5.0-go.1

Stop the previous instance and back up the data and download volumes, Compose file and environment settings. Keep the same mounts and Compose project name. SQLite migrations 054–056 run automatically on startup. They add notification channels, read tracking for approvals and private Plex invitations. The existing instance webhook and its queued events are retained. For a rollback, restore the previous image and its matching data backup together.

## Core features

- Add books in batches, review duplicates and metadata, and choose what readers can see or download.
- Download available files directly. For missing titles, authorised managers can search Prowlarr and hand off a torrent to qBittorrent or Transmission. Usenet via SABnzbd is optional.
- Read EPUB, TXT, PDF and CBZ in the browser. Download audiobooks for playback in your own player. Kobo sync for selected EPUBs is experimental.

## Docker on Linux AMD64

Choose **one** installation method. Download `compose.ghcr.yaml` from the release assets for Compose. The versioned image does not require a local build.

```sh
docker compose -f compose.ghcr.yaml pull
docker compose -f compose.ghcr.yaml up -d --wait
docker compose -f compose.ghcr.yaml ps
```

For offline use, download all five assets listed in `SHA256SUMS` and the checksum file into an empty directory.

```sh
sha256sum --check SHA256SUMS
docker load -i lectivane-1.5.1-go.1-linux-amd64.tar.gz
docker compose -f compose.ghcr.yaml up -d --pull never --wait
```

### Without Compose

Use a new directory in a POSIX shell. Pull the versioned image first, or load the archive as shown above and skip the pull. Choose one deployment method and keep the same two volumes on upgrades.

```sh
touch .env
docker pull ghcr.io/lectivane/lectivane:1.5.1-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.5.1-go.1
docker ps --filter name=lectivane
```

### First sign-in

Open [localhost:8792](http://localhost:8792/) on the host. Create the first local administrator **before** setting `LECTIVANE_OWNER` to that login in `.env`. Apply the setting with the same Compose command or recreate your standalone container with `docker stop lectivane && docker rm lectivane` and the same `docker run` command. Sign in again to upload books. Before upgrading, stop the service and back up the volumes, configuration and any custom mounts.

[Docker without Compose and setup instructions](https://github.com/Lectivane/lectivane/blob/v1.5.1-go.1/README.md) · [Guide en français](https://github.com/Lectivane/lectivane/blob/v1.5.1-go.1/README.fr.md)

The image is built from the public sources and includes the AGPL-3.0-only licence and attribution notices. The source ZIP is attached. No personal data, library files, or third-party download clients are bundled.
