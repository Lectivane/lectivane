# Lectivane 1.5.0-go.1

This release moves more application logic from JavaScript into the Go server and adds a read-only connector between Lectivane servers. The browser still handles interactive controls and reading. SQLite and the existing volumes are preserved.

## What changed

- Connect another Lectivane server as a library, with the same priority as other connected sources. Both servers need 1.5.0-go.1 or later. Under **Connections → Libraries**, create a separate sharing key for each recipient. All eligible local titles, including future additions, are in scope. Downloads need explicit permission. Accounts and connected catalogues stay private. Revoking a key prevents future requests, while existing copies stay with the recipient.
- The server prepares account permissions, library settings, uploads, request handling and administrative views. Details load when opened. Catalogue reviews show twenty results per page. The five illustrated guides explain catalogue updates and file transfers.
- In a local comparison of the previous release and the Go migration before the new connector, 40,992 requests completed without errors. At 60 concurrent accounts, the median response time was similar. Simultaneous refreshes were slower at the 95th percentile (92 to 116 ms). Results depend on the workload and hardware.

**Upgrading from 1.4.1.** Stop the previous instance and back up the full data directory, downloads and configuration. Use the same volume mounts. Migration 053 adds the sharing key table automatically. Sharing stays off until you create a key. To roll back, restore the previous image and its matching backup together.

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
docker load -i lectivane-1.5.0-go.1-linux-amd64.tar.gz
docker compose -f compose.ghcr.yaml up -d --pull never --wait
```

### Without Compose

Use a new directory in a POSIX shell. Pull the versioned image first, or load the archive as shown above and skip the pull. Choose one deployment method and keep the same two volumes on upgrades.

```sh
touch .env
docker pull ghcr.io/lectivane/lectivane:1.5.0-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.5.0-go.1
docker ps --filter name=lectivane
```

### First sign-in

Open [localhost:8792](http://localhost:8792/) on the host. Create the first local administrator **before** setting `LECTIVANE_OWNER` to that login in `.env`. Apply the setting with the same Compose command or recreate your standalone container with `docker stop lectivane && docker rm lectivane` and the same `docker run` command. Sign in again to upload books. Before upgrading, stop the service and back up the volumes, configuration and any custom mounts.

[Docker without Compose and setup instructions](https://github.com/Lectivane/lectivane/blob/v1.5.0-go.1/README.md) · [Guide en français](https://github.com/Lectivane/lectivane/blob/v1.5.0-go.1/README.fr.md)

The image is built from the public sources and includes the AGPL-3.0-only licence and attribution notices. The source ZIP is attached. No personal data, library files, or third-party download clients are bundled.
