# Lectivane 1.8.0-go.1

Set up a new server on your home network, find books by format and control how Lectivane records its activity.

## What changed

- **Guided setup on a trusted LAN.** For SQLite or external PostgreSQL 16+, you can now open the wizard over HTTP at the NAS private address and published port with `COOKIE_SECURE=false`. The default Compose binding remains localhost. Read the one-time setup code on your server. HTTP sends passwords and the code in clear text. Use HTTPS on shared networks and for remote access. The PostgreSQL certificate check still applies.
- **Library and featured books.** Books, manga and comics line up in the grid. A transparent spine preserves printed comic artwork. Audiobook covers fill a square CD case with a visible disc. Featured books and audio have separate size limits.
- **Consistent formats.** Library, search, import suggestions and featured titles use the same classification. EPUB subjects help identify manga. Unknown titles default to books and manual choices take priority.
- **Reading on Android.** Compatible versions of the Android reader can resume the selected copy from the web portal. Browser reading remains available.
- **Startup and diagnostics.** A new English startup banner supports colour. Set `LECTIVANE_LOG_LEVEL=off` to turn off routine logs. Set `LECTIVANE_LOG_FILE=true` with a private writable `/logs` mount for rotating JSON logs. File logging is off by default.

## Upgrading from 1.7.x

Back up your existing configuration, volumes and external database if applicable. Keep the same mounts and database settings, then update the image and recreate the container. This release adds no schema migration. No new volume is needed unless you enable file logging.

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
docker load -i lectivane-1.8.0-go.1-linux-amd64.tar.gz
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
docker pull ghcr.io/lectivane/lectivane:1.8.0-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_config:/config -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.8.0-go.1
docker ps --filter name=lectivane
```

### First sign-in

Open [localhost:8792](http://localhost:8792/) on the host. For guided setup, use your `SETUP_TOKEN` or read the generated code with `docker compose -f compose.ghcr.yaml exec lectivane cat /config/setup-code` or `docker exec lectivane cat /config/setup-code`. Use the same code to create the first account. Create the first local administrator **before** setting `LECTIVANE_OWNER` to that login in `.env`. Apply the setting with the same Compose command or recreate your standalone container with `docker stop lectivane && docker rm lectivane` and the same `docker run` command. Sign in again to upload books. Before upgrading, stop the service and back up the volumes, configuration and any custom mounts.

[Docker without Compose and setup instructions](https://github.com/Lectivane/lectivane/blob/v1.8.0-go.1/README.md) · [Guide en français](https://github.com/Lectivane/lectivane/blob/v1.8.0-go.1/README.fr.md)

The image is built from the public sources and includes the AGPL-3.0-only licence and attribution notices. The source ZIP is attached. No personal data, library files, or third-party download clients are bundled.
