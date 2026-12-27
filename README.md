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
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="compose.yaml"><img src="docs/github/docker.svg" height="24" alt="Docker Compose"></a>
  <a href="lectivane-native/internal/core/migrations"><img src="docs/github/sqlite.svg" height="24" alt="SQLite"></a>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="https://lectivane.org/en/documentation.html">Illustrated guide</a> ·
  <a href="#connected-libraries">Connected libraries</a> ·
  <a href="CONTRIBUTING.md">Contribute</a>
</p>

![Lectivane’s Discover page with Pride and Prejudice, books and audiobooks](docs/github/decouvrir-en.jpg)

## One search across your shelves

Suppose you keep novels in Calibre, a friend runs Kavita and you have a folder of comics. Add the comics directly to Lectivane and connect the other two libraries. Search once for a title, compare the available copies and choose the edition you want. Each library keeps its own files and permissions.

| For readers | For library managers |
| --- | --- |
| Discover books, audiobooks, manga and comics by title, author or ISBN. | Import files in batches, check duplicates and review metadata before sharing. |
| Read in the browser, save a bookmark and pick up on another device. | Decide who can see a title, request a copy or download it directly. |
| Request a missing edition and follow its progress. | Review requests and choose which books to copy into a connected library. |

## Read at your pace

Open a DRM-free EPUB, a TXT file, an unprotected PDF or a CBZ archive. Try scrolling, single pages or a two-page spread. With your personal shelf enabled, your place and notes follow your account.

![The web reader with paper theme, font, margins and page layout settings](site/captures/en/lecture.jpg)

**Audiobooks** can be catalogued and downloaded when permitted. Listen in your usual player. For multi-track Audiobookshelf titles, open the original server.

**Kobo** sync is experimental. It supports selected EPUBs and optional two-way reading progress. Your e-reader must be able to reach the server over HTTPS.

## Quick start

With Git and Docker Compose installed, run the following commands on your computer.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build
```

Open [localhost:8792](http://localhost:8792/) and create the first administrator. The interface starts in French. Choose your language in your profile. Add a book you have the right to share, check the details and open it in the reader.

The default port is bound to the local machine. Review [the configuration](.env.example) before opening network access. Set up HTTPS and back up your data and downloads before upgrading. The reference platform is Linux AMD64.

## Connected libraries

Lectivane can run on its own. Connect an existing server whenever you need it.

| Collection | Compatible services |
| --- | --- |
| Books and comics | Calibre, Calibre-Web, Kavita, Komga, Grimmory, BookOrbit |
| Audio and multimedia | Audiobookshelf, Jellyfin |
| Catalogues | OPDS 1.2 acquisition feeds |

Capabilities vary by connector and account. A catalogue entry does not guarantee access to a file. Copies to another library require a configured destination and permission. In community mode, the owner handles external downloads by default.

## Help shape Lectivane

[Contribution guide](CONTRIBUTING.md) · [Report a bug](https://github.com/Lectivane/lectivane/issues) · [Report a security issue privately](SECURITY.md)

The software is licensed under [GNU AGPL v3 only](LICENSE). Original documentation text is licensed under [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). See [third-party credits](THIRD_PARTY_NOTICES.md) and [brand and artwork terms](TRADEMARKS.md). Your books remain outside the software license.

<p align="center">
  <strong>English</strong> · <a href="README.fr.md">Français</a> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>

