# Lectivane 1.8.2-go.1

This patch restores the artwork for the featured classics and makes error messages clearer when a server or proxy returns an empty or unreadable response.

## What changed

- **Featured classics.** The public package now includes the same 15 panoramas and 18 illustrated covers as the local catalogue. Dune opens on its desert. Custom backgrounds and external selections keep their settings.
- **Audiobooks.** The popular audiobook preview shows up to five larger CD cases on a wide screen and adapts to the available space. Use **Show all** for the rest of the chart.
- **Cover fallback.** If the server can identify an authorized edition but cannot retrieve its optional cover, it can return HTTP 204. The interface can try the matching ISBN or display the title and author. A missing built-in cover sheet also leaves a readable title.
- **HTTP errors.** An empty or invalid API response now reports the HTTP status without displaying raw HTML or JSON parser errors. This update cannot lift a proxy ban. If your browser receives HTTP 403 for the whole page, check the access logs and the relevant proxy decision.

## Upgrading from 1.7.x or 1.8.x

Back up your volumes and external database. Keep their mounts and settings, then recreate the container with the new image. This update adds no migration or volume. Reload the page after the upgrade. The [PostgreSQL guide](https://github.com/Lectivane/lectivane/blob/v1.8.2-go.1/docs/postgresql.md) covers local connections and TLS.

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
docker load -i lectivane-1.8.2-go.1-linux-amd64.tar.gz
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
docker pull ghcr.io/lectivane/lectivane:1.8.2-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_config:/config -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.8.2-go.1
docker ps --filter name=lectivane
```

### First sign-in

Open [localhost:8792](http://localhost:8792/) on the host. For guided setup, use your `SETUP_TOKEN` or read the generated code with `docker compose -f compose.ghcr.yaml exec lectivane cat /config/setup-code` or `docker exec lectivane cat /config/setup-code`. Use the same code to create the first account. Create the first local administrator **before** setting `LECTIVANE_OWNER` to that login in `.env`. Apply the setting with the same Compose command or recreate your standalone container with `docker stop lectivane && docker rm lectivane` and the same `docker run` command. Sign in again to upload books. Before upgrading, stop the service and back up the volumes, configuration and any custom mounts.

[Docker without Compose and setup instructions](https://github.com/Lectivane/lectivane/blob/v1.8.2-go.1/README.md) · [Guide en français](https://github.com/Lectivane/lectivane/blob/v1.8.2-go.1/README.fr.md)

The image is built from the public sources and includes the AGPL-3.0-only licence and attribution notices. The source ZIP is attached. No personal data, library files, or third-party download clients are bundled.
