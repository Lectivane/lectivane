# Lectivane 1.5.3-go.1

Readers can download shared files where the library allows it. Owners and administrators can preview access by category, save an import profile and edit readers in groups. New torrent requests need approval by default. An owner may allow a manager to opt in individual readers for a single reliable match using the manager’s own services.

## What changed

- **Shared libraries.** Preview direct access, seven-day access after approval and catalogue-only access. Apply a profile to selected readers and keep individual restrictions by default.
- **Private downloads.** The owner enables automatic selection for an approved group. Its manager grants access to specific readers. Prowlarr searches and torrent credentials remain private. Ambiguous editions and unavailable services require manual review. Withdrawing permission returns unclaimed jobs to the manager.
- **Existing accounts.** No new automatic permission is granted by the upgrade. Existing requests keep their current status.

## Upgrading from 1.5.2-go.1

Back up the data, downloads and configuration before starting the new server. SQLite migration 057 adds import profiles and opt-in permissions. Keep the same mounts and Compose project name. Refresh open tabs after upgrading. To roll back, restore the previous image and its matching data backup.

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
docker load -i lectivane-1.5.3-go.1-linux-amd64.tar.gz
docker compose -f compose.ghcr.yaml up -d --pull never --wait
```

### Without Compose

Use a new directory in a POSIX shell. Pull the versioned image first, or load the archive as shown above and skip the pull. Choose one deployment method and keep the same two volumes on upgrades.

```sh
touch .env
docker pull ghcr.io/lectivane/lectivane:1.5.3-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.5.3-go.1
docker ps --filter name=lectivane
```

### First sign-in

Open [localhost:8792](http://localhost:8792/) on the host. Create the first local administrator **before** setting `LECTIVANE_OWNER` to that login in `.env`. Apply the setting with the same Compose command or recreate your standalone container with `docker stop lectivane && docker rm lectivane` and the same `docker run` command. Sign in again to upload books. Before upgrading, stop the service and back up the volumes, configuration and any custom mounts.

[Docker without Compose and setup instructions](https://github.com/Lectivane/lectivane/blob/v1.5.3-go.1/README.md) · [Guide en français](https://github.com/Lectivane/lectivane/blob/v1.5.3-go.1/README.fr.md)

The image is built from the public sources and includes the AGPL-3.0-only licence and attribution notices. The source ZIP is attached. No personal data, library files, or third-party download clients are bundled.
