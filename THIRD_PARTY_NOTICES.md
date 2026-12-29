# Lectivane · licensing and credits

Copyright © 2026 Lectivane contributors.

The original program, including the Go server, web client, migrations, tests and build scripts, is free software. You can redistribute it and/or modify it under the terms of the [GNU Affero General Public License](LICENSE) as published by the Free Software Foundation, **version 3 only** (`AGPL-3.0-only`). It comes without warranty, including the implied warranties of merchantability and fitness for a particular purpose, to the extent permitted by law. See sections 15 and 16 of the license. The sample notice in the license appendix does not select a later version for Lectivane.

The original written documentation, including the READMEs and the text of the illustrated wiki, is available under [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). Credit “Lectivane contributors”, link to the [project](https://github.com/Lectivane/lectivane) and [license](https://creativecommons.org/licenses/by-sa/4.0/), identify modifications and share adaptations under the same terms. Code examples follow the software license. This grant excludes third-party material, legal texts, brands and artwork. See [visual assets and marks](TRADEMARKS.md).

## Included components

| Component | Terms and source |
| --- | --- |
| Go runtime, standard library and modules | [Go](https://go.dev/), [versions](lectivane-native/go.mod), [checksums](lectivane-native/go.sum). See the compiled notices for the Go license, module licenses, patent grants and upstream notices. |
| [PDF.js](https://github.com/mozilla/pdf.js) 6.5.438 | Mozilla Foundation · [Apache 2.0](lectivane-native/public/assets/reader/pdf.LICENSE.txt). Includes the PDF worker. |
| [zip.js](https://github.com/gildas-lormeau/zip.js) 2.29.0 | Gildas Lormeau · [BSD 3-Clause](lectivane-native/public/assets/reader/zip.LICENSE.txt) |
| [Lora](https://github.com/cyrealtype/Lora-Cyrillic), [DM Sans](https://github.com/googlefonts/dm-fonts) | SIL Open Font License 1.1 · [Lora](lectivane-native/public/assets/lora-OFL.txt) · [DM Sans](lectivane-native/public/assets/dm-sans-OFL.txt) |
| [Lucide](https://lucide.dev/) and icons derived from Feather | [ISC and MIT notices](lectivane-native/public/assets/lucide-LICENSE.txt) |
| Jellyfin icon | [Source and attribution](lectivane-native/public/assets/jellyfin-LICENSE.txt) · CC BY-SA 4.0 |
| Comic Vine logo | [Source and credit](docs/logos.md) · Third-party artwork used to identify the connector. No explicit redistribution licence confirmed. |
| Generic connector icons | [Lucide pictograms and credits](docs/logos.md) · ISC and MIT |

The full bundled notices are available at [notices.txt](lectivane-native/public/assets/notices.txt) and from the license page of the running server. Upstream copyright and license statements remain in force. The inventory includes direct and indirect modules even where a specific build omits some code.

## Distribution boundaries

The Docker runtime contains separately licensed Alpine packages, including BusyBox, FFmpeg and its codecs, CA certificates and time zone data. Terms depend on the exact build. Retain the package inventory, notices and corresponding source required for **that image**, including applicable GPL and LGPL obligations, before redistributing it. The Lectivane source ZIP alone does not supply these packages. See [Alpine packages](https://pkgs.alpinelinux.org/) and [FFmpeg licensing](https://ffmpeg.org/legal.html).

Development tools and external services keep their own terms. User libraries, book files, covers, external metadata and accounts are outside the software license. Use and share only material you are entitled to use and share.
