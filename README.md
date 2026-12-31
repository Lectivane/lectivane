<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Your books, together on your own server.</strong><br>
  Build a library from your files or bring several collections together. Each librarian chooses what to share.
</p>

<p align="center">
  <strong>English</strong> · <a href="README.fr.md">Français</a> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>

<p align="center">
  <a href="https://github.com/Lectivane/lectivane/releases/latest"><img src="https://img.shields.io/github/v/release/Lectivane/lectivane?label=Release&amp;labelColor=28303a&amp;color=bd4319" height="24" alt="Latest stable release"></a>
  <a href="https://github.com/Lectivane/lectivane/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/Lectivane/lectivane/release.yml?branch=main&amp;label=Build&amp;labelColor=28303a" height="24" alt="Release build status"></a>
  <a href="https://github.com/Lectivane/lectivane/pkgs/container/lectivane"><img src="https://img.shields.io/badge/GHCR-public-255f96?labelColor=28303a" height="24" alt="Public Docker image on GHCR"></a>
  <a href="https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml"><img src="docs/github/docker.svg" height="24" alt="Download the latest Docker Compose file"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="https://lectivane.org/en/documentation.html"><img src="https://img.shields.io/badge/Docs-Wiki-3867a0?labelColor=28303a" height="24" alt="Illustrated guide in English"></a>
</p>

<p align="center">
  <a href="#download-a-book">Downloads</a> ·
  <a href="#install-with-docker">Install</a> ·
  <a href="#compatible-applications">Compatibility</a> ·
  <a href="#read-at-your-pace">Reading</a> ·
  <a href="#server-maintenance">Maintenance</a> ·
  <a href="https://lectivane.org/en/documentation.html">Illustrated guide</a>
</p>

![Lectivane’s Discover page with Pride and Prejudice, books and audiobooks](docs/github/decouvrir-en.jpg)

**[New in 1.6.0-go.1](RELEASE.md)** · Choose the order of featured classics or shuffle them. Audiobooks now stand out with a disc behind the cover. New installations can use external PostgreSQL 16+ or keep SQLite as the default.

## One search across your shelves

Suppose you keep novels in Calibre, a friend runs Kavita and you have a folder of comics. Add the comics directly to Lectivane and connect the other two libraries. Search once for a title, compare the available copies and choose the edition you want. Each library keeps its own files and permissions.

| For readers | For library managers |
| --- | --- |
| Discover books, audiobooks, manga and comics by title, author or ISBN. | Import files in batches, check duplicates and review metadata before sharing. |
| Read in the browser, save a bookmark and pick up on another device. | Decide who can see a title, request a copy or download it directly. |
| Request a missing edition and follow its progress. | Review requests and choose which books to copy into a connected library. |

## How Lectivane connects your libraries

Lectivane works on its own. Connect a library to search its catalogue without copying every file. For example, when you import an EPUB from Calibre-Web into Kavita, Lectivane checks permissions, the format and possible duplicates. The original stays in Calibre-Web.

[![Ten optional sources feed the Lectivane catalogue. Seven destinations can receive copies. Dashed arrows show catalogue updates and solid orange arrows show file transfers. New installations can use the built-in SQLite default or an external PostgreSQL 16+ server. Both use /data and /downloads.](docs/github/architecture-en.svg)](docs/github/architecture-en.svg)

## Download a book

For a book you already have access to, open its details, choose a copy and select **Download**. If the edition is missing, send a request. The person handling it can search for the file directly from the book’s metadata.

| Source | How the book reaches you |
| --- | --- |
| Connected library | Retrieve the shared file directly when the library and your account allow it. |
| Direct web download | Lectivane retrieves authorised links, including available EPUBs from Project Gutenberg. |
| BitTorrent | Search your indexers with **Prowlarr** or **Jackett**. Review the edition and send the torrent to **qBittorrent** or **Transmission**. |
| Usenet | Search with Prowlarr or Newznab and send the NZB to **SABnzbd**. |

In community mode, the owner handles external requests by default. An administrator with advanced access can use their own approved services. Readers can track their requests without seeing private indexers or credentials.

**Finding the right edition.** Lectivane ranks books, audiobooks, manga and comics separately. A search for an audiobook favours audio files. For comics and manga, a declared EPUB 3 takes priority over an otherwise equivalent CBZ or CBR. Duplicate torrents are grouped. An uncertain volume or format requires a manual check.

**Using a separate download client?** To let Lectivane read finished files, set `INCOMING_VOLUME` to the completed directory on the Docker host. Compose mounts it read-only at `/incoming`. Use only content you are authorised to download and share.

Readers can download shared files where the library allows it. Owners and administrators can preview access by category, save an import profile and edit readers in groups. New torrent requests need approval by default. An owner may allow a manager to opt in individual readers for a single reliable match using the manager’s own services.

## Install with Docker

Choose **one method** in a new directory. The Linux AMD64 image contains the Go server, web interface and SQLite. You can start with your own files. External clients are optional.

SQLite is the default. For a new installation, you can use [an external PostgreSQL database](docs/postgresql.md) instead. Existing SQLite data is never converted automatically. Back up the external database together with the volumes.

<details>
<summary>External PostgreSQL 16+ with Docker or Compose</summary>

Prepare an empty database and a dedicated role on your PostgreSQL server. Store the full connection URL in `/srv/lectivane/secrets/db-url` and make it readable by UID 1000.

**Compose** · After the `curl` command below, create `compose.override.yaml` next to `compose.yaml` before the first start.

```yaml
services:
  lectivane:
    environment:
      LECTIVANE_DATABASE_URL_FILE: /run/secrets/lectivane-db
    volumes:
      - /srv/lectivane/secrets/db-url:/run/secrets/lectivane-db:ro
```

**Docker without Compose** · Add these two options before the image name in the `docker run` command.

```text
--env LECTIVANE_DATABASE_URL_FILE=/run/secrets/lectivane-db
--mount type=bind,src=/srv/lectivane/secrets/db-url,dst=/run/secrets/lectivane-db,readonly
```

If your platform already injects secrets, `LECTIVANE_DATABASE_URL` accepts the full connection URL directly. Set just one variable. If both are empty, Lectivane uses SQLite.

</details>

For the newest stable image, use `docker pull ghcr.io/lectivane/lectivane:latest`. The commands below pin the version so you can repeat the installation.

### Compose with the prebuilt image

The link below always downloads the Compose file for the [latest stable release](https://github.com/Lectivane/lectivane/releases/latest). The file pins the matching image version. Use Docker Compose with `--wait` support.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Docker without Compose

In a POSIX shell, keep `.env` and both named volumes. For a separate download client, add `--mount type=bind,src=/srv/books/completed,dst=/incoming,readonly` before the image name, using your own host path.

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

### Build from source

Use Git and Docker Compose to build the [image](Dockerfile) locally.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

### First sign-in

1. Open [Lectivane](http://localhost:8792/) on the host computer. Create the first local administrator. The interface defaults to French, and you can change the language in your profile.
2. **After creating the account**, add `LECTIVANE_OWNER=Camille` to `.env`, replacing `Camille` with the exact administrator login. This enables book uploads for the owner.
3. With Compose, run `docker compose up -d --wait`. For `docker run`, stop and remove only the container with `docker stop lectivane && docker rm lectivane`, then repeat `docker run` with the same volumes. Sign in again.
4. Add a DRM-free EPUB you can share, check the metadata and confirm the entry. Open the book to try the reader.

Check [server health](http://localhost:8792/health) if the page does not load. The default port is accessible only from the host.

<details>
<summary><strong>Configure a NAS or a shared server</strong></summary>

Use `.env` for server settings. For a fresh Compose installation, see [.env.example](.env.example). This example keeps access local and selects English.

```dotenv
BIND_ADDRESS=127.0.0.1
LECTIVANE_NATIVE_PORT=8792
LECTIVANE_DEFAULT_LANGUAGE=en
TZ=Etc/UTC
LECTIVANE_COVER_CACHE_MAX_MB=256
```

- **Network access.** Create the administrator locally first. If you need network access during setup, set a unique, private `SETUP_TOKEN` before starting. Set `BIND_ADDRESS` to the host’s LAN address for LAN access.
- **HTTPS.** Behind an HTTPS reverse proxy, set `LECTIVANE_PUBLIC_URL` to the external HTTPS address without a path and `COOKIE_SECURE=true`.
- **Community mode.** The owner stays linked to that account. The owner manages external downloads by default and can grant other accounts upload rights by file type.

Apply `.env` changes by recreating the container as above. Keep the file private. The network and volume settings shown here apply to Compose. With `docker run` change the port and mount flags directly.

</details>

## Compatible applications

A standalone installation already supports local files. When connecting another library, use a dedicated account. The table shows available features once configured.

| Application | Catalogue connection | Reader login and import | Copy from Lectivane |
| --- | --- | --- | --- |
| **Lectivane** | Sharing key | No | No |
| **Calibre** | Content server via OPDS | No | No |
| **Calibre-Web** | OPDS | Yes | Web upload / Calibre-Web Automated folder |
| **Kavita** | Authentication key | Yes | Shared folder |
| **Komga** | API key | Yes | Shared folder |
| **Grimmory** | OPDS | Yes | API / Bookdrop |
| **BookOrbit** | OPDS | Yes | API key / Library Dock |
| **Jellyfin** | Books library | Yes | Shared folder |
| **Audiobookshelf** | API key | Yes | Shared audio folder |
| **OPDS 1.2** | Acquisition feed | No | No |

**Connect two Lectivane servers.** On the source server, open **Connections → Libraries** and create a sharing key for the receiving server. On that server, add a Lectivane library using the source address and key. The key shares all eligible local titles, including future additions. File downloads require explicit permission on both sides. Connected catalogues and accounts stay private. Revoking the key stops future access. Copies already received remain on the other server.

A visible title does not guarantee file access. Sharing rules and reader permissions apply. For outgoing copies, the destination must be enabled and authorised. Both applications must be able to access any shared folder.

- **Sign-in** supports local accounts, OIDC and Plex. Two-factor options include TOTP and passkeys. Each administrator selects their Plex readers before sign-in. Readers authenticate on Plex and return to Lectivane without choosing a server. Plex shares no media with Lectivane.
- **Reader management** shows the origin of each account. Filter by server and search by name to distinguish readers across libraries.
- **Notifications** let readers choose email updates for their requests. Administrators can use their own webhooks. The owner manages the shared SMTP service. Marking notifications as read leaves pending approvals open.
- **Metadata** can come from sources such as Apple Books, Google Books, Open Library and the BnF.

## Read at your pace

Open a DRM-free EPUB, a TXT file, an unprotected PDF or a CBZ archive. Try scrolling, single pages or a two-page spread. With your personal shelf enabled, your place and notes follow your account.

![The web reader with paper theme, font, margins and page layout settings](docs/github/lecture-en.jpg)

**Audiobooks** can be catalogued and downloaded when permitted. Listen in your usual player. For multi-track Audiobookshelf titles, open the original server.

**Kobo** sync is experimental. It supports selected EPUBs and optional two-way reading progress. Your e-reader must be able to reach the server over HTTPS.

## Server maintenance

| Docker volume | Path | Contents |
| --- | --- | --- |
| `data` | `/data` | SQLite database by default, local state and cover cache |
| `downloads` | `/downloads` | Local books and downloads |
| `incoming` | `/incoming` | Completed external downloads, read only |

On a new NAS installation, `DATA_VOLUME` and `DOWNLOADS_VOLUME` can point to absolute host paths writable by `1000:1000`. Changing a path does not move existing files.

| Task | Command |
| --- | --- |
| View recent logs | `docker compose logs --tail=80 lectivane` |
| Run a health check | `docker compose exec -T lectivane lectivane -health` |
| Stop the service | `docker compose stop` |
| Start it again | `docker compose start --wait` |

**Updating a prebuilt installation**

Back up your data, `.env` and `compose.yaml` before upgrading. With Compose, `docker compose pull` follows the version in your local file. Run the `curl` command above with `-o compose.new.yaml`, compare both files and merge the changes into `compose.yaml`. Keep your mounts and custom settings. Then run `docker compose config --quiet`, `docker compose pull` and `docker compose up -d --wait`.

With `docker run`, use the new image tag and keep the same volumes. To roll back, restore the matching data backup as well.

### Update from a Git checkout

Stop Lectivane with `docker compose stop`. Back up `data`, `downloads`, your `.env` if present and any custom folders. Keep the volumes when replacing the container. After verifying the backup, run these commands from the repository root.

```sh
git pull --ff-only
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

## Help shape Lectivane

[Contribution guide](CONTRIBUTING.md) · [Report a bug](https://github.com/Lectivane/lectivane/issues) · [Report a security issue privately](SECURITY.md)

The software is licensed under [GNU AGPL v3 only](LICENSE). Original documentation text is licensed under [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). See [third-party credits](THIRD_PARTY_NOTICES.md) and [brand and artwork terms](TRADEMARKS.md). Your books remain outside the software license.

<p align="center">
  <strong>English</strong> · <a href="README.fr.md">Français</a> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>
