# Lectivane 1.6.0-go.1

Lectivane 1.6 adds external PostgreSQL for new installations, gives readers more control over featured books and improves the way search results are matched to an edition.

## What changed

- **Database choice.** SQLite remains the default. New installations can connect to a dedicated PostgreSQL 16+ database via `LECTIVANE_DATABASE_URL_FILE` or `LECTIVANE_DATABASE_URL`. See the [PostgreSQL guide](https://github.com/Lectivane/lectivane/blob/v1.6.0-go.1/docs/postgresql.md). The owner can check the database engine in the server overview.
- **Featured books.** Select the classics you want to show, keep the selection order or shuffle it. External titles use their own cover colours, and a disc identifies audiobooks. Classic illustrations and custom artwork keep their priority.
- **Finding the right edition.** Four profiles rank books, audiobooks, manga and comics. The search recognises series and volumes, separates audio bitrates from volume numbers and groups duplicate torrent results. A declared EPUB 3 takes precedence over an otherwise equivalent CBZ or CBR for comics and manga. Uncertain matches still need a manual check.
- **Opening the library.** A simpler loading screen respects the reader’s theme and reduced motion settings.

## Upgrading from 1.5.3-go.1

Back up the data, downloads and configuration first. Keep both database variables unset on existing SQLite installations. The first start applies migration 058 for the optional shuffle setting. Retain the same mounts and Compose project name. Refresh open tabs after upgrading. To roll back, restore the previous image and its matching backup.

There is no automatic conversion from SQLite to PostgreSQL. Use a separate data directory for a fresh installation. Back up the external database together with the data and download volumes. The local SQLite cover cache is disposable.

## Core features

- Add books in batches, review duplicates and metadata, and choose what readers can see or download.
- Download available files directly. For missing titles, authorised managers can search Prowlarr and hand off a torrent to qBittorrent or Transmission. Usenet via SABnzbd is optional.
- Read EPUB, TXT, PDF and CBZ in the browser. Download audiobooks for playback in your own player. Kobo sync for selected EPUBs is experimental.

## Docker on Linux AMD64

Choose **one** installation method. Download `compose.ghcr.yaml` from the release assets for Compose. It pins `ghcr.io/lectivane/lectivane:1.6.0-go.1`. The moving tag `ghcr.io/lectivane/lectivane:latest` follows the latest stable release.

```sh
docker compose -f compose.ghcr.yaml pull
docker compose -f compose.ghcr.yaml up -d --wait
docker compose -f compose.ghcr.yaml ps
```

For offline use, download all five assets listed in `SHA256SUMS` and the checksum file into an empty directory.

```sh
sha256sum --check SHA256SUMS
docker load -i lectivane-1.6.0-go.1-linux-amd64.tar.gz
docker compose -f compose.ghcr.yaml up -d --pull never --wait
```

### Without Compose

Use a new directory in a POSIX shell. Pull the versioned image first, or load the archive as shown above and skip the pull. Choose one deployment method and keep the same two volumes on upgrades.

```sh
touch .env
docker pull ghcr.io/lectivane/lectivane:1.6.0-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.6.0-go.1
docker ps --filter name=lectivane
```

### First sign-in

Open [localhost:8792](http://localhost:8792/) on the host. Create the first local administrator **before** setting `LECTIVANE_OWNER` to that login in `.env`. Apply the setting with the same Compose command or recreate your standalone container with `docker stop lectivane && docker rm lectivane` and the same `docker run` command. Sign in again to upload books. Before upgrading, stop the service and back up the volumes, configuration and any custom mounts.

[Docker without Compose and setup instructions](https://github.com/Lectivane/lectivane/blob/v1.6.0-go.1/README.md) · [Guide en français](https://github.com/Lectivane/lectivane/blob/v1.6.0-go.1/README.fr.md)

The image is built from the public sources and includes the AGPL-3.0-only licence and attribution notices. The source ZIP is attached. No personal data, library files, or third-party download clients are bundled.
