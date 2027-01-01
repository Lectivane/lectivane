# Lectivane 1.8.1-go.1

Connect a new Lectivane installation to PostgreSQL on the same NAS without setting up a certificate. SQLite remains the default.

## What changed

- **PostgreSQL 16+ on a trusted network.** Choose PostgreSQL and enter the private address of your NAS and its published database port, or use the container name and internal port on a shared Docker network. No `.env` file is required. Create an empty database and a dedicated account first.
- **Optional TLS for local databases.** Local database traffic is unencrypted by default in the wizard. On shared networks, select **Require TLS for local connections too** and use a host covered by a trusted server certificate. The wizard requires verified TLS for remote hosts and checks each unencrypted connection against its resolved private or loopback address. Failed certificate checks never switch to plaintext.
- **Clearer setup messages.** Separate guidance for SQLite volumes, local connections and TLS errors in all five languages. The [PostgreSQL guide](https://github.com/Lectivane/lectivane/blob/v1.8.1-go.1/docs/postgresql.md) covers Docker networking and Traefik. Keep HTTPS enabled on your public proxy independently of the database setting.

## Upgrading from 1.7.x or 1.8.0

Back up your volumes and external database, keep the same mounts and settings, then recreate the container with the new image. This update adds no migration or volume. Existing installations and connections provided through Docker retain their settings. The wizard is only available before initialization.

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
docker load -i lectivane-1.8.1-go.1-linux-amd64.tar.gz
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
docker pull ghcr.io/lectivane/lectivane:1.8.1-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_config:/config -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.8.1-go.1
docker ps --filter name=lectivane
```

### First sign-in

Open [localhost:8792](http://localhost:8792/) on the host. For guided setup, use your `SETUP_TOKEN` or read the generated code with `docker compose -f compose.ghcr.yaml exec lectivane cat /config/setup-code` or `docker exec lectivane cat /config/setup-code`. Use the same code to create the first account. Create the first local administrator **before** setting `LECTIVANE_OWNER` to that login in `.env`. Apply the setting with the same Compose command or recreate your standalone container with `docker stop lectivane && docker rm lectivane` and the same `docker run` command. Sign in again to upload books. Before upgrading, stop the service and back up the volumes, configuration and any custom mounts.

[Docker without Compose and setup instructions](https://github.com/Lectivane/lectivane/blob/v1.8.1-go.1/README.md) · [Guide en français](https://github.com/Lectivane/lectivane/blob/v1.8.1-go.1/README.fr.md)

The image is built from the public sources and includes the AGPL-3.0-only licence and attribution notices. The source ZIP is attached. No personal data, library files, or third-party download clients are bundled.
