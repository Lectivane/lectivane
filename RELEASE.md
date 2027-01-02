# Lectivane 1.9.0-go.1

The web reader and the Android app now use the same text layout, gestures and progress controls. This server build includes the browser reader. Android packages are built separately.

## What changed

- Turn pages by tapping the edge, swiping or dragging a corner. Move back to cancel. The animation respects reduced motion and can be disabled in reading settings.
- Preview a chapter and a short excerpt on the progress bar, release to jump and use the return arrow to go back. Pinch to change the font size or swipe vertically along the left edge to adjust page brightness.
- Double-tap or pinch a PDF or CBZ in single-page mode. Keep the zoom level when changing pages, including in right-to-left albums.
- Resume the same copy across screen sizes. Simply opening or previewing a passage creates no revision. The server still checks permissions and rejects conflicting changes.
- Owners can use **Find the file** on the book page or **Choose later** to save their choice for later without starting a download. Existing requests and reader approvals keep their current status.
- Connector images now use consistent local addresses. The public image includes Jellyfin, Comic Vine and SABnzbd icons and offline fallback symbols. A verified optional local icon pack can supply the other 26 images.
- All five installation guides include Linux ownership and permission commands for the private `config/` directory.

## Upgrading from 1.7.x or 1.8.x

Back up your volumes and external database. Recreate the container using your existing settings and volumes. There is no schema change and existing roles are preserved.

If your server has no owner and you want to appoint one, set `LECTIVANE_OWNER` to the exact login of an active local administrator and recreate the container. Other administrators become delegated administrators and must sign in again. An existing owner cannot be replaced this way. See the [setup guide](https://github.com/Lectivane/lectivane/blob/v1.9.0-go.1/README.md#your-first-book-as-the-owner).

## Required before upgrading from 1.6.0-go.1

Stop writes and back up your data, downloads and deployment settings. **Add `/config` before switching images**, including when following `latest`. Merge the updated Compose file with your settings, keeping the project name and existing volumes. With `docker run`, add `-v lectivane_config:/config`. For a host bind mount use a separate empty directory owned by UID 1000 with permissions 0700. Keep the paired `/config` and `/data` volumes together for future restores. Restore the previous version and its matching backup to roll back.

There is no automatic conversion from SQLite to PostgreSQL. Use a separate data directory for a fresh installation. Back up the external database together with the data and download volumes. The local SQLite cover cache is disposable.

## Core features

- Add books in batches, review duplicates and metadata, and choose what readers can see or download.
- Download available files directly. For missing titles, authorised managers can search Prowlarr and hand off a torrent to qBittorrent or Transmission. Usenet via SABnzbd is optional.
- Read EPUB, TXT, PDF and CBZ in the browser. Download audiobooks for playback in your own player. Kobo sync for selected EPUBs is experimental.

## Docker on Linux AMD64

Download all six release files into a new directory. Use the archive first. It includes the tested image with the version tag used by `compose.ghcr.yaml`.

```sh
sha256sum --check SHA256SUMS
docker load -i lectivane-1.9.0-go.1-linux-amd64.tar.gz
docker compose -f compose.ghcr.yaml up -d --pull never --wait
docker compose -f compose.ghcr.yaml ps
```

If the exact version is already available on GHCR, you can instead use the following commands with the matching Compose file. The `latest` tag can still point to the previous release.

```sh
docker compose -f compose.ghcr.yaml pull
docker compose -f compose.ghcr.yaml up -d --wait
docker compose -f compose.ghcr.yaml ps
```

### Without Compose

To use the archive without Compose, verify the checksums and load the Docker image as above, then skip the `docker pull` line below. Only pull from GHCR if the exact version is available. Keep the same volumes on upgrades.

```sh
touch .env
docker pull ghcr.io/lectivane/lectivane:1.9.0-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_config:/config -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.9.0-go.1
docker ps --filter name=lectivane
```

### First sign-in

Open [localhost:8792](http://localhost:8792/) on the host. For guided setup, enter your `SETUP_TOKEN` if you set one. Otherwise, read the generated code with `docker compose -f compose.ghcr.yaml exec lectivane cat /config/setup-code` or, for a container named `lectivane`, `docker exec lectivane cat /config/setup-code`.

Use the same code to create the first account. **The first account automatically becomes the owner** on both SQLite and PostgreSQL. Leave `LECTIVANE_OWNER` empty for a new installation through the browser.

[Docker without Compose and setup instructions](https://github.com/Lectivane/lectivane/blob/v1.9.0-go.1/README.md) · [Guide en français](https://github.com/Lectivane/lectivane/blob/v1.9.0-go.1/README.fr.md)

The image is built from the public sources and includes the AGPL-3.0-only licence and attribution notices. The source ZIP is attached. No personal data, library files, or third-party download clients are bundled.
