<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Find and download EPUB books on your own server.</strong><br>
  Bring your libraries together and grow your collection with torrents, Usenet or direct links.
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
  <a href="#from-search-to-download">Downloads</a> ·
  <a href="#install-with-docker">Install</a> ·
  <a href="#docker-variables">Docker variables</a> ·
  <a href="#compatible-applications">Compatibility</a> ·
  <a href="#read-at-your-pace">Reading</a> ·
  <a href="#server-maintenance">Maintenance</a> ·
  <a href="https://lectivane.org/en/documentation.html">Illustrated guide</a>
</p>

<a name="download-a-book"></a>

## From search to download

Looking for **The Count of Monte Cristo in EPUB**? Open the book page and choose an available copy. If the edition you want is missing, request it and track the download.

Lectivane also supports **comics and manga** (CBZ, CBR, PDF, EPUB 3) and **audiobooks** (M4B, MP3).

| Source | Where to search | How to get the file |
| --- | --- | --- |
| **Torrent** | Prowlarr or Jackett | Send the torrent to **qBittorrent** or **Transmission**. |
| **Usenet** | Prowlarr or Newznab | Send the NZB file to **SABnzbd**. |
| **Direct link** | Project Gutenberg or LibriVox | Get an EPUB or a ZIP of the audiobook’s MP3 files. |
| **Library** | Local or connected catalogue | Choose a copy and select **Download**. |

Each library controls which files it shares. **Readers’ torrent requests require approval by default.**

For their own books, the server owner can select **Find the file** on the book page. **Choose later** saves the title under **Requests → File selection needed** without starting a download.

<details>
<summary>Edition matching, permissions and the download folder</summary>

**How does Lectivane choose an edition?** Lectivane ranks results by category and groups duplicate torrents. For manga and comics, a file labelled EPUB 3 ranks ahead of an equivalent CBZ or CBR. If the volume or format is unclear, check the file before selecting it.

The owner can also enable **Soulseek** through slskd and **Webshare.cz**. **IRC/XDCC** packs require manual selection.

In community mode, the owner handles external requests by default. An administrator with advanced access can use their own approved services. Readers can track their requests without seeing private indexers or credentials.

**Who can start a torrent?** With the owner’s approval, managers can let individual readers start automatic downloads through the manager’s own services. This requires a single reliable match. Owners and administrators can preview access by category, save an import profile and edit readers in groups.

**Using a separate download client?** To let Lectivane read finished files, set `INCOMING_VOLUME` to the completed directory on the Docker host. Compose mounts it read-only at `/incoming`. Use only content you are authorised to download and share.

</details>

![Lectivane’s Discover page with Pride and Prejudice, books and audiobooks](docs/github/decouvrir-en.jpg)

**[New in 1.9.0-go.1](RELEASE.md)** · Turn pages with a swipe, preview a passage without losing your place and keep your zoom level across PDF and CBZ pages. [View the illustrated installation guide](https://lectivane.org/en/documentation.html#installer)

> **Docker** · If you already use Docker, add `-v lectivane_config:/config` or merge the new Compose file before upgrading. Keep `/data` and `/downloads` unchanged.

## One search across your shelves

Suppose you keep novels in Calibre, a friend runs Kavita and you have a folder of comics. Add the comics directly to Lectivane and connect the other two libraries. Search once for a title, compare the available copies and choose the edition you want. Each library keeps its own files and permissions.

| For readers | For library managers |
| --- | --- |
| Discover books, audiobooks, manga and comics by title, author or ISBN. | Import files in batches, check duplicates and review metadata before sharing. |
| Read in the browser, save a bookmark and pick up on another device. | Decide who can see a title, request a copy or download it directly. |
| Request a missing edition and follow its progress. | Review requests and choose which books to copy into a connected library. |

## How Lectivane connects your libraries

Lectivane works on its own. Connect a library to search its catalogue without copying every file. For example, when you import an EPUB from Calibre-Web into Kavita, Lectivane checks permissions, the format and possible duplicates. The original stays in Calibre-Web.

[![Ten optional sources feed the Lectivane catalogue. Seven destinations can receive copies. Dashed arrows show catalogue updates and solid orange arrows show file transfers. New installations can use the built-in SQLite default or an external PostgreSQL 16+ server. Both use /config, /data and /downloads. You can copy an EPUB from Calibre-Web to Kavita and keep the original. For torrents, Prowlarr or Jackett finds the file, qBittorrent or Transmission downloads it and Lectivane checks it before copying it to any libraries you select.](docs/github/architecture-en.svg)](docs/github/architecture-en.svg)

## Install with Docker

### Install the latest stable version on Linux AMD64

Run these commands in a new, empty directory. **No GitHub sign-in, `.env` file or external database is required.** Compose downloads the public image and creates the private `/config` volume alongside `/data` and `/downloads`.

<details>
<summary>Folders and ports on a NAS or Unraid</summary>

The official Compose file sets up named volumes for you. If you mount NAS folders, use three separate, persistent, writable paths. The container runs as `1000:1000`. Only `/config` requires UID 1000 as its owner and mode `0700`. Keep `/data` private and preserve other applications’ access to `/downloads`.

For a new installation only, open a Bash terminal on the NAS as an administrator. Adjust the path before creating three private folders.

```bash
install -d -o 1000 -g 1000 -m 0700 /mnt/user/appdata/lectivane/{config,data,downloads}
```

If Lectivane reports a missing private /config volume, check the paths and permissions. Substitute your actual container name and paths.

```bash
docker inspect lectivane --format '{{range .Mounts}}{{println .Source "->" .Destination}}{{end}}'
stat -c '%u:%g %a %n' /mnt/user/appdata/lectivane/{config,data,downloads}
```

Back up your files first. Only repair the private folder below if its path matches the mount exactly and contains no symbolic links. Avoid recursive changes and mode 777.

```bash
docker stop lectivane &&
chown 1000:1000 /mnt/user/appdata/lectivane/config &&
chmod 0700 /mnt/user/appdata/lectivane/config &&
docker start lectivane
```

**Port already in use**

Check the host ports to the left of the arrows. Never run two instances against the same folders.

```bash
docker ps --format 'table {{.Names}}\t{{.Ports}}'
ss -ltnp | grep -E ':(8792|8793)[[:space:]]'
```

If port 8793 is free, use `LECTIVANE_NATIVE_PORT=8793` with the official Compose file or `LECTIVANE_PORT=8793` if your Unraid template reads that variable. For a fixed mapping, use `8793:8792`. Keep internal port 8792. Redeploy the stack and update your HTTPS proxy.

```bash
docker compose config --quiet &&
docker compose up -d --wait &&
docker compose port lectivane 8792
```

</details>

The link below always downloads the Compose file for the [latest stable release](https://github.com/Lectivane/lectivane/releases/latest). The file pins the matching image version. Use Docker Compose with `--wait` support.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Finish setup in your browser

1. On the server, run `docker compose exec lectivane cat /config/setup-code`. Keep this code private. If you set `SETUP_TOKEN` yourself, use that value.
2. Open [Lectivane](http://localhost:8792/) on the Docker host. From another device, use your configured HTTPS address. In version 1.8 and later, the wizard also accepts the private IP and published HTTP port on a trusted LAN with `COOKIE_SECURE=false`. HTTP sends the code and passwords in plain text. Use HTTPS on shared networks.
3. Leave **SQLite** selected for a built-in database. For **PostgreSQL 16+**, enter the host, port, empty database name, user and password. On a trusted private network, the new wizard connects to a local database without encryption by default. Select **Require TLS for local connections too** to verify its certificate. Remote servers always require TLS.
4. Enter the code, click **Check and continue**, then use the same code to create the first account.

<p align="center">
  <a href="https://lectivane.org/en/documentation.html#installer"><img src="docs/github/installation-en.png" width="430" alt="Lectivane setup with SQLite selected and PostgreSQL available"></a><br>
  <a href="https://lectivane.org/en/documentation.html#installer"><strong>View the illustrated installation guide</strong></a>
</p>

> Already installed? Keep your existing volumes and database. Add `/config` before upgrading from 1.6. The wizard only appears on a fresh installation. It does not convert an existing database.

### Other installation methods

<details>
<summary>Automated setup and external PostgreSQL</summary>

To skip the wizard, set `LECTIVANE_DATABASE_ENGINE=sqlite` or supply a PostgreSQL connection URL. See the [database and upgrade guide](docs/postgresql.md).

Prepare an empty database and a dedicated role on your PostgreSQL server. Store the full connection URL in `/srv/lectivane/secrets/db-url` and make it readable by UID 1000.

**Compose** · After the `curl` command above, create `compose.override.yaml` next to `compose.yaml` before the first start.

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

If your platform already injects secrets, `LECTIVANE_DATABASE_URL` accepts the full connection URL directly.

</details>

<details>
<summary>Docker without Compose</summary>

Use `docker pull ghcr.io/lectivane/lectivane:latest` to get the current stable image. The example below pins a specific version. For the wizard, read your code with `docker exec lectivane cat /config/setup-code`.

In a POSIX shell, keep `.env` and all three named volumes. For a separate download client, add `--mount type=bind,src=/srv/books/completed,dst=/incoming,readonly` before the image name, using your own host path.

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

</details>

<details>
<summary>Offline installation from GitHub</summary>

Download all six files from the same [release](https://github.com/Lectivane/lectivane/releases/tag/v1.9.0-go.1) into a new directory. After verifying the checksums, rename `compose.ghcr.yaml` to `compose.yaml` and follow the browser steps above.

1. `sha256sum --check SHA256SUMS`
2. `docker load -i lectivane-1.9.0-go.1-linux-amd64.tar.gz`
3. `docker compose up -d --pull never --wait`

</details>

<details>
<summary>Build from source</summary>

Use Git and Docker Compose to build the [image](Dockerfile) locally.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

</details>

### Your first book as the owner

The interface starts in French. You can change the language in your profile.

**New installation.** Create the first account in the browser. It immediately becomes the server owner on both SQLite and PostgreSQL. Leave `LECTIVANE_OWNER` empty.

Add a DRM-free EPUB you can share, check the metadata and confirm the entry. Open the book to try the reader.

**Existing server without an owner.** To appoint one, set `LECTIVANE_OWNER=Camille` in the service environment, using the exact login of an active local administrator. Recreate the container with its existing volumes. Other administrators become delegated administrators and must sign in again.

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

- **Network access.** Create the first account locally or over HTTPS. The wizard generates a code. For direct setup without the wizard or a preconfigured account, set a private `SETUP_TOKEN` before allowing network access. Set `BIND_ADDRESS` to the host’s LAN address.
- **HTTPS.** Behind an HTTPS reverse proxy, set `LECTIVANE_PUBLIC_URL` to the external HTTPS address without a path and `COOKIE_SECURE=true`.
- **Community mode.** The owner stays linked to that account. The owner manages external downloads by default and can grant other accounts upload rights by file type.

Apply `.env` changes by recreating the container as above. Keep the file private. The network and volume settings shown here apply to Compose. With `docker run` change the port and mount flags directly.

</details>

## Docker variables

Compose reads `.env` next to `compose.yaml` on the host. A dash means unset. Keep secrets private. With `docker run` set published ports and mounts directly.

| Variable | Default | Purpose |
| --- | --- | --- |
| `BIND_ADDRESS` | `127.0.0.1` | Host address. `0.0.0.0` binds all IPv4 interfaces. |
| `LECTIVANE_NATIVE_PORT` | `8792` | Port published on the host. |
| `LECTIVANE_DATABASE_ENGINE` | — | Empty opens setup on a new installation. `sqlite` starts directly. `postgresql` requires a connection. |
| `LECTIVANE_DATABASE_URL` | — | Full PostgreSQL 16+ URL. This alone selects PostgreSQL. Visible to Docker administrators. |
| `LECTIVANE_DATABASE_URL_FILE` | — | Read the URL from a file mounted read-only. Leave the direct URL empty. |
| `SETUP_TOKEN` | — | Optional with the wizard. If unset, read `/config/setup-code`. |
| `LECTIVANE_OWNER` | — | Optional. Appoint an existing local administrator on a server with no owner, or preconfigure the owner with a password file. |
| `LECTIVANE_OWNER_PASSWORD_FILE` | — | Mounted file for the initial owner password. Requires an empty database and `LECTIVANE_OWNER`. |
| `TZ` | `Europe/Paris` | IANA time zone for schedules. |
| `LECTIVANE_DEFAULT_LANGUAGE` | `fr` | Initial interface language. `fr` `en` `es` `it` `pt` |
| `LECTIVANE_PUBLIC_URL` | — | Base HTTPS URL for links and Kobo, without a path. |
| `COOKIE_SECURE` | `false` | Set `true` behind an HTTPS proxy. |
| `LECTIVANE_LOG_LEVEL` | `info` | Server logs. Choose `debug`, `info`, `warn`, `error` or `off`. |
| `LECTIVANE_LOG_FILE` | `false` | Set `true` and mount a private `/logs` directory for JSON logs. Up to three 10 MiB files. |
| `LECTIVANE_COLOR` | `auto` | Terminal banner colors. Choose `auto`, `always` or `never`. |

<details>
<summary><strong>Storage and import folders</strong></summary>

The official Compose file sets up named volumes for you. To mount a host directory, use its absolute path and keep the container path shown in the table. Mount completed transfers read-only.

**Private folder on Linux and Unraid.** As `root` on the host, run `cd /mnt/user/appdata/lectivane` to enter the directory containing `config/`. Adjust the path and check that `config/` is a dedicated Lectivane directory with no symbolic link.

```bash
chown 1000:1000 config/
chmod 700 config/
```

Run `stat -c '%u:%g %a %n' config/` to check for `1000:1000 700 config/`. Keep `/data` private and preserve any shared access to `/downloads`. Both directories must be writable by `1000:1000`.

| Compose | Default | In the container | Docker |
| --- | --- | --- | --- |
| `CONFIG_VOLUME` | `config` | — | `/config` |
| `DATA_VOLUME` | `data` | `DATA_DIR` | `/data` |
| `DOWNLOADS_VOLUME` | `downloads` | `DOWNLOAD_DIR` | `/downloads` |
| `INCOMING_VOLUME` | `incoming` | `INCOMING_DIR` | `/incoming:ro` |
| `CALIBRE_VOLUME` | `calibre_drop` | `CALIBRE_DROP_DIR` | `/imports/calibre` |
| `GRIMMORY_VOLUME` | `grimmory_drop` | `GRIMMORY_DROP_DIR` | `/imports/grimmory` |
| `BOOKORBIT_VOLUME` | `bookorbit_drop` | `BOOKORBIT_DROP_DIR` | `/imports/bookorbit` |
| `JELLYFIN_VOLUME` | `jellyfin_drop` | `JELLYFIN_DROP_DIR` | `/imports/jellyfin` |
| `AUDIOBOOKSHELF_VOLUME` | `audiobookshelf_drop` | `AUDIOBOOKSHELF_DROP_DIR` | `/imports/audiobookshelf` |
| `KAVITA_VOLUME` | `kavita_drop` | `KAVITA_DROP_DIR` | `/imports/kavita` |
| `KOMGA_VOLUME` | `komga_drop` | `KOMGA_DROP_DIR` | `/imports/komga` |

</details>

<details>
<summary><strong>Transfers, mail, cover cache and network</strong></summary>

| Variable | Default | Purpose |
| --- | --- | --- |
| `LECTIVANE_SYNC_MINUTES` | `60` | New catalogues in minutes. 0 for manual sync, otherwise 5–10080. |
| `LECTIVANE_PARALLEL_DOWNLOADS` | `2` | Concurrent transfers, 1–8. |
| `LECTIVANE_COVER_CACHE_MAX_MB` | `256` | Cover cache budget, 1–8192 MiB. |
| `LECTIVANE_MAIL_MAX_MB` | `20` | Initial SMTP attachment limit, 1–100 MiB. |
| `MAX_FILE_MB` | `4096` | Limit per file in MiB. |
| `WEB_HOSTS` | — | Allowed private web hostnames, separated by commas. |
| `USER_AGENT` | `Lectivane/1.0` | HTTP client identifier. |
| `PROXY_AUTH_SECRET` | — | Trusted proxy only. At least 32 bytes. |
| `LECTIVANE_SOURCE_URL` | `ZIP` | Exact public source archive on the license page. Empty in local builds. |

</details>

<details>
<summary><strong>Optional relay · <code>--profile assistant</code></strong></summary>

| Variable | Default | Purpose |
| --- | --- | --- |
| `LECTIVANE_MCP_TOKEN` | — | Lectivane token for proposals. |
| `LECTIVANE_AI_URL` | — | Full chat completions endpoint. |
| `LECTIVANE_AI_MODEL` | — | Model identifier. |
| `LECTIVANE_AI_KEY` | — | Optional model API key, separate from the MCP token. |

</details>

<details>
<summary><strong>Advanced variables to pass explicitly to the container</strong></summary>

| Variable | Default | Purpose |
| --- | --- | --- |
| `HOST` | `0.0.0.0` | Container listener address. |
| `PORT` | `8792` | Internal HTTP port. |
| `LECTIVANE_MANAGER_8_INCOMING_DIR` | — | Example for manager 8. Replace the ID and add a separate read-only mount. |
| `LECTIVANE_MCP_URL` | `http://127.0.0.1:8792/mcp` | MCP endpoint for the relay. |
| `FFMPEG` | `ffmpeg` | FFmpeg executable. |
| `LECTIVANE_OFFLINE` | — | `1` for isolated tests. Does not block all network traffic. |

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
| `config` | `/config` | Private configuration paired with the data volume |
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

Stop Lectivane with `docker compose stop`. Back up `config`, `data`, `downloads`, your `.env` if present and any custom folders. Keep the volumes when replacing the container. After verifying the backup, run these commands from the repository root.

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
