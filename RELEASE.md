# Lectivane 1.5.2-go.1

This release reduces the work Lectivane does when many readers use the same library. You can move between requests, books and series without reloading lists that have stayed the same.

## What changed

- **Personal updates.** When you change your shelf, favourites or reading progress, Lectivane refreshes your other devices. Changes to the shared catalogue still reach everyone connected.
- **Library and series.** Readers opening the same catalogue can share the work of matching volumes. Private books and favourites stay separate. The home page reuses unchanged sections.
- **Administration.** Requests, imports, notifications and reader lists load in smaller groups. You can search the whole reader directory and keep an account open while the dashboard refreshes.
- **Reading.** The Kobo shelf displays 12 books at a time. Sync still includes all selected EPUBs. The browser reader and your book files are unchanged.
- **Server.** Go now handles more of the checks for deliveries and permissions. SQLite reuses up to six read connections between bursts. Personal settings are read together and permissions are checked again on every refresh.
- **Connectors.** The Comic Vine metadata connector now has its own icon. See the [third-party notices](https://github.com/Lectivane/lectivane/blob/v1.5.2-go.1/THIRD_PARTY_NOTICES.md).

## Upgrading from 1.5.1-go.1

Back up your data and downloads, Compose file and environment settings before upgrading. Keep the same mounts and Compose project name. This update adds no database migrations. Update the server and its embedded interface together, then reload any open browser tabs. To roll back, restore the previous image and its matching backup.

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
docker load -i lectivane-1.5.2-go.1-linux-amd64.tar.gz
docker compose -f compose.ghcr.yaml up -d --pull never --wait
```

### Without Compose

Use a new directory in a POSIX shell. Pull the versioned image first, or load the archive as shown above and skip the pull. Choose one deployment method and keep the same two volumes on upgrades.

```sh
touch .env
docker pull ghcr.io/lectivane/lectivane:1.5.2-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.5.2-go.1
docker ps --filter name=lectivane
```

### First sign-in

Open [localhost:8792](http://localhost:8792/) on the host. Create the first local administrator **before** setting `LECTIVANE_OWNER` to that login in `.env`. Apply the setting with the same Compose command or recreate your standalone container with `docker stop lectivane && docker rm lectivane` and the same `docker run` command. Sign in again to upload books. Before upgrading, stop the service and back up the volumes, configuration and any custom mounts.

[Docker without Compose and setup instructions](https://github.com/Lectivane/lectivane/blob/v1.5.2-go.1/README.md) · [Guide en français](https://github.com/Lectivane/lectivane/blob/v1.5.2-go.1/README.fr.md)

The image is built from the public sources and includes the AGPL-3.0-only licence and attribution notices. The source ZIP is attached. No personal data, library files, or third-party download clients are bundled.
