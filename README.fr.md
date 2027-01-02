<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Trouvez et téléchargez vos livres en EPUB sur votre propre serveur.</strong><br>
  Réunissez vos bibliothèques et complétez vos collections par torrent, via Usenet ou par lien direct.
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>Français</strong> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>

<p align="center">
  <a href="https://github.com/Lectivane/lectivane/releases/latest"><img src="https://img.shields.io/github/v/release/Lectivane/lectivane?label=Release&amp;labelColor=28303a&amp;color=bd4319" height="24" alt="Dernière version stable"></a>
  <a href="https://github.com/Lectivane/lectivane/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/Lectivane/lectivane/release.yml?branch=main&amp;label=Build&amp;labelColor=28303a" height="24" alt="État de la préparation de la release"></a>
  <a href="https://github.com/Lectivane/lectivane/pkgs/container/lectivane"><img src="https://img.shields.io/badge/GHCR-public-255f96?labelColor=28303a" height="24" alt="Image Docker publique sur GHCR"></a>
  <a href="https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml"><img src="docs/github/docker.svg" height="24" alt="Télécharger le dernier fichier Docker Compose"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="https://lectivane.org/fr/documentation.html"><img src="https://img.shields.io/badge/Docs-Wiki-3867a0?labelColor=28303a" height="24" alt="Guide illustré en français"></a>
</p>

<p align="center">
  <a href="#du-titre-au-téléchargement">Téléchargements</a> ·
  <a href="#installer-avec-docker">Installation</a> ·
  <a href="#variables-docker">Variables Docker</a> ·
  <a href="#applications-compatibles">Compatibilité</a> ·
  <a href="#lisez-à-votre-rythme">Lecture</a> ·
  <a href="#maintenance-du-serveur">Maintenance</a> ·
  <a href="https://lectivane.org/fr/documentation.html">Guide illustré</a>
</p>

<a name="télécharger-un-livre"></a>

## Du titre au téléchargement

Vous cherchez **Le Comte de Monte-Cristo en EPUB** ? Ouvrez la fiche du livre et choisissez un exemplaire disponible. Si l’édition manque, envoyez une demande et suivez son téléchargement.

Lectivane prend aussi en charge les **BD et mangas** (CBZ, CBR, PDF, EPUB 3) et les **livres audio** (M4B, MP3).

| Source | Où chercher | Comment récupérer le fichier |
| --- | --- | --- |
| **Torrent** | Prowlarr ou Jackett | Envoyez le torrent à **qBittorrent** ou **Transmission**. |
| **Usenet** | Prowlarr ou Newznab | Envoyez le fichier NZB à **SABnzbd**. |
| **Lien direct** | Projet Gutenberg ou LibriVox | Récupérez un EPUB ou les MP3 du livre audio en ZIP. |
| **Catalogue** | Fichiers locaux ou partagés | Choisissez un exemplaire et cliquez sur **Télécharger**. |

Les bibliothèques décident qui peut télécharger leurs fichiers. **Par défaut, les demandes de torrent des lecteurs nécessitent une validation.**

Pour ses propres livres, le propriétaire peut cliquer sur **Rechercher le fichier** depuis la fiche. **Choisir plus tard** enregistre le titre dans **Demandes → Fichier à choisir**, sans lancer de téléchargement.

<details>
<summary>Choix de l’édition, autorisations et dossier de téléchargement</summary>

**Quelle édition retenir ?** Lectivane compare les résultats par catégorie et regroupe les torrents en double. Pour un manga ou une BD, un EPUB 3 identifié comme tel passe devant un CBZ ou CBR équivalent. En cas de doute sur le tome ou le format, vérifiez le fichier avant de le choisir.

Selon les services activés, le propriétaire peut aussi utiliser **Soulseek** avec slskd et **Webshare.cz**. Les lots **IRC/XDCC** se sélectionnent manuellement.

En mode communautaire, le propriétaire traite les demandes externes par défaut. Un administrateur en mode avancé peut utiliser ses propres services après validation. Les lecteurs suivent leurs demandes sans voir les indexeurs privés ni les identifiants.

**Qui peut lancer un torrent ?** Avec l’accord du propriétaire, un administrateur peut activer le téléchargement automatique pour certains de ses lecteurs. Lectivane utilise alors les services de cet administrateur et ne lance le transfert que si une seule édition correspond de façon fiable. Le propriétaire et les administrateurs peuvent simuler les droits par catégorie, mémoriser un profil d’import et modifier plusieurs lecteurs à la fois.

**Vous utilisez un client de téléchargement séparé ?** Pour que Lectivane retrouve les fichiers terminés, indiquez dans `INCOMING_VOLUME` le chemin du dossier de fin de téléchargement sur l’hôte Docker. Compose le monte en lecture seule dans `/incoming`. Utilisez uniquement des contenus que vous êtes autorisé à télécharger et à partager.

</details>

![La page Découvrir de Lectivane avec Orgueil et Préjugés, des livres et des livres audio](docs/github/decouvrir-fr.jpg)

**[Nouveautés de la version 1.9.0-go.1](RELEASE.md)** · Tournez les pages du bout du doigt, prévisualisez un passage sans perdre le fil et conservez le zoom entre les planches PDF et CBZ. [Voir le guide d’installation illustré](https://lectivane.org/fr/documentation.html#installer)

> **Docker** · Si vous utilisez déjà Docker, ajoutez `-v lectivane_config:/config` ou intégrez le nouveau fichier Compose avant la mise à jour. Conservez `/data` et `/downloads` à l’identique.

## Une recherche dans toutes vos bibliothèques

Vos romans sont dans Calibre, un ami partage ses mangas depuis Kavita et vos BD attendent dans un dossier. Déposez les BD dans Lectivane et connectez les deux bibliothèques. Une seule recherche vous permet de comparer les exemplaires et de choisir votre édition. Chaque responsable garde la main sur ses fichiers et ses autorisations.

| Pour les lecteurs | Pour les responsables de bibliothèque |
| --- | --- |
| Retrouvez livres, livres audio, mangas et BD par titre, auteur ou ISBN. | Déposez plusieurs fichiers, vérifiez les doublons et relisez les fiches avant publication. |
| Lisez dans le navigateur, ajoutez un signet et reprenez sur un autre appareil. | Choisissez qui peut voir les fiches, demander un exemplaire ou le télécharger directement. |
| Demandez une édition manquante et suivez votre demande. | Traitez les demandes et choisissez les livres à copier dans votre bibliothèque connectée. |

## Comment Lectivane relie vos bibliothèques

Lectivane fonctionne aussi en autonomie. Connectez une bibliothèque pour explorer son catalogue sans copier tous ses fichiers. Par exemple, quand vous importez un EPUB de Calibre-Web dans Kavita, Lectivane vérifie les droits, le format et les doublons éventuels. L’original reste dans Calibre-Web.

[![Dix sources facultatives alimentent le catalogue de Lectivane. Sept destinations peuvent recevoir des copies. Les flèches en pointillé indiquent la synchronisation du catalogue et les flèches orange le transfert des fichiers. Pour une installation neuve, choisissez SQLite par défaut ou PostgreSQL 16+ sur un serveur externe. Les deux options utilisent /config, /data et /downloads. Un EPUB peut être copié de Calibre-Web vers Kavita en gardant l’original. Pour un torrent, Prowlarr ou Jackett trouve le fichier, qBittorrent ou Transmission le télécharge et Lectivane le vérifie avant toute copie vers les bibliothèques choisies.](docs/github/architecture-fr.svg)](docs/github/architecture-fr.svg)

## Installer avec Docker

### Installer la dernière version stable sur Linux AMD64

Dans un dossier vide, exécutez ces commandes. **Aucun compte GitHub, fichier `.env` ou serveur de base de données externe n’est nécessaire.** Compose télécharge l’image publique et crée le volume privé `/config` ainsi que `/data` et `/downloads`.

<details>
<summary>Dossiers et ports sur un NAS ou Unraid</summary>

Les volumes nommés du Compose officiel sont prêts à l’emploi. Pour monter des dossiers du NAS, utilisez trois chemins distincts et persistants, accessibles en écriture. Le compte du conteneur est `1000:1000`. Seul `/config` impose le propriétaire UID 1000 et le mode `0700`. Gardez `/data` privé et préservez les droits des autres applications sur `/downloads`.

Installation neuve uniquement. Dans le terminal Bash du NAS, en administrateur, adaptez le chemin avant de créer trois dossiers privés.

```bash
install -d -o 1000 -g 1000 -m 0700 /mnt/user/appdata/lectivane/{config,data,downloads}
```

Si Lectivane signale « volume privé /config requis », vérifiez les chemins et les droits. Adaptez le nom du conteneur et les chemins aux résultats de votre installation.

```bash
docker inspect lectivane --format '{{range .Mounts}}{{println .Source "->" .Destination}}{{end}}'
stat -c '%u:%g %a %n' /mnt/user/appdata/lectivane/{config,data,downloads}
```

Après sauvegarde, corrigez uniquement le dossier privé indiqué si le montage correspond exactement et ne passe pas par un lien symbolique. Évitez les changements récursifs et le mode 777.

```bash
docker stop lectivane &&
chown 1000:1000 /mnt/user/appdata/lectivane/config &&
chmod 0700 /mnt/user/appdata/lectivane/config &&
docker start lectivane
```

**Port déjà utilisé**

Vérifiez les ports du NAS à gauche des flèches. Deux instances ne doivent jamais utiliser les mêmes dossiers.

```bash
docker ps --format 'table {{.Names}}\t{{.Ports}}'
ss -ltnp | grep -E ':(8792|8793)[[:space:]]'
```

Si le port 8793 est libre, utilisez `LECTIVANE_NATIVE_PORT=8793` avec le Compose officiel ou `LECTIVANE_PORT=8793` si votre modèle Unraid lit cette variable. Pour un port fixe, écrivez `8793:8792`. Gardez le port interne 8792. Relancez la pile et adaptez le proxy HTTPS.

```bash
docker compose config --quiet &&
docker compose up -d --wait &&
docker compose port lectivane 8792
```

</details>

Le lien ci-dessous télécharge toujours le fichier Compose de la [dernière version stable](https://github.com/Lectivane/lectivane/releases/latest). Ce fichier précise la version exacte de l’image à utiliser. Prévoyez Docker Compose avec l’option `--wait`.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Terminer l’installation dans le navigateur

1. Sur le serveur, exécutez `docker compose exec lectivane cat /config/setup-code`. Gardez ce code confidentiel. Si vous avez défini `SETUP_TOKEN`, utilisez sa valeur.
2. Ouvrez [Lectivane](http://localhost:8792/) sur la machine qui héberge Docker. Depuis un autre appareil, utilisez votre adresse HTTPS configurée. Depuis la version 1.8, l’assistant accepte aussi l’IP privée et le port HTTP publié sur un réseau de confiance avec `COOKIE_SECURE=false`. Le code et les mots de passe circulent en clair en HTTP. Utilisez HTTPS sur un réseau partagé.
3. Gardez **SQLite** pour utiliser la base intégrée. Pour **PostgreSQL 16+**, renseignez l’hôte, le port, le nom de la base vide, le compte et son mot de passe. Sur un réseau privé de confiance, le nouvel assistant se connecte par défaut à la base locale sans chiffrement. Cochez **Exiger TLS aussi en local** pour vérifier son certificat. TLS reste obligatoire à distance.
4. Saisissez le code, cliquez sur **Vérifier et continuer**, puis réutilisez ce code pour créer le premier compte.

<p align="center">
  <a href="https://lectivane.org/fr/documentation.html#installer"><img src="docs/github/installation-fr.png" width="430" alt="Assistant Lectivane avec SQLite présélectionné et PostgreSQL en option"></a><br>
  <a href="https://lectivane.org/fr/documentation.html#installer"><strong>Voir le guide d’installation illustré</strong></a>
</p>

> Déjà installé ? Conservez vos volumes et votre base. Ajoutez `/config` avant de passer de la version 1.6 à la version 1.7. L’assistant s’ouvre uniquement sur une installation neuve. Il ne convertit aucune base existante.

### Autres méthodes d’installation

<details>
<summary>Installation automatisée et PostgreSQL externe</summary>

Pour ignorer l’assistant, définissez `LECTIVANE_DATABASE_ENGINE=sqlite` ou fournissez une URL de connexion PostgreSQL. Consultez le [guide des bases de données et de la mise à jour](docs/postgresql.md).

Sur le serveur PostgreSQL, préparez une base vide et un compte dédié. Enregistrez l’URL complète dans `/srv/lectivane/secrets/db-url`, lisible par l’UID 1000.

**Compose** · Après la commande `curl` ci-dessus, créez `compose.override.yaml` à côté de `compose.yaml` avant le premier démarrage.

```yaml
services:
  lectivane:
    environment:
      LECTIVANE_DATABASE_URL_FILE: /run/secrets/lectivane-db
    volumes:
      - /srv/lectivane/secrets/db-url:/run/secrets/lectivane-db:ro
```

**Docker sans Compose** · Ajoutez ces deux options avant le nom de l’image dans la commande `docker run`.

```text
--env LECTIVANE_DATABASE_URL_FILE=/run/secrets/lectivane-db
--mount type=bind,src=/srv/lectivane/secrets/db-url,dst=/run/secrets/lectivane-db,readonly
```

Si votre plateforme injecte déjà les secrets, `LECTIVANE_DATABASE_URL` accepte directement l’URL complète.

</details>

<details>
<summary>Docker sans Compose</summary>

Utilisez `docker pull ghcr.io/lectivane/lectivane:latest` pour obtenir l’image stable actuelle. L’exemple ci-dessous fixe une version précise. Pour l’assistant, récupérez le code avec `docker exec lectivane cat /config/setup-code`.

Dans un terminal Linux ou macOS, conservez `.env` et les trois volumes nommés. Pour un client de téléchargement séparé, ajoutez `--mount type=bind,src=/srv/livres/termines,dst=/incoming,readonly` avant le nom de l’image, en adaptant le chemin sur l’hôte.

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
<summary>Installation hors ligne depuis GitHub</summary>

Téléchargez les six fichiers de la même [release](https://github.com/Lectivane/lectivane/releases/tag/v1.9.0-go.1) dans un nouveau dossier. Après vérification des empreintes, renommez `compose.ghcr.yaml` en `compose.yaml` puis suivez les étapes dans le navigateur indiquées plus haut.

1. `sha256sum --check SHA256SUMS`
2. `docker load -i lectivane-1.9.0-go.1-linux-amd64.tar.gz`
3. `docker compose up -d --pull never --wait`

</details>

<details>
<summary>Compilation depuis les sources</summary>

Avec Git et Docker Compose, construisez [l’image](Dockerfile) sur votre machine.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

</details>

### Votre premier livre en tant que propriétaire

L’interface s’ouvre en français. Vous pouvez changer la langue dans votre profil.

**Nouvelle installation.** Créez le premier compte dans le navigateur. Il devient immédiatement propriétaire du serveur, avec SQLite comme avec PostgreSQL. Laissez `LECTIVANE_OWNER` vide.

Déposez un EPUB sans DRM que vous pouvez partager, vérifiez sa fiche et validez-la. Ouvrez le livre pour essayer le lecteur.

**Serveur existant sans propriétaire.** Pour en désigner un, ajoutez `LECTIVANE_OWNER=Camille` à l’environnement du service en utilisant l’identifiant exact d’un administrateur local actif. Recréez le conteneur avec ses volumes actuels. Les autres administrateurs deviennent administrateurs délégués et doivent se reconnecter.

Si la page ne se charge pas, vérifiez [l’état du serveur](http://localhost:8792/health). Par défaut, le port est accessible uniquement depuis la machine hôte.

<details>
<summary><strong>Configurer un NAS ou partager le serveur</strong></summary>

Le fichier `.env` contient les réglages du serveur. Pour une nouvelle installation Compose, consultez [.env.example](.env.example). Cet exemple conserve l’accès local et le français.

```dotenv
BIND_ADDRESS=127.0.0.1
LECTIVANE_NATIVE_PORT=8792
LECTIVANE_DEFAULT_LANGUAGE=fr
TZ=Europe/Paris
LECTIVANE_COVER_CACHE_MAX_MB=256
```

- **Réseau local.** Créez le premier compte en local ou via HTTPS. Avec l’assistant, Lectivane génère le code. En installation directe sans assistant ni compte précréé, définissez un `SETUP_TOKEN` privé avant tout accès réseau. Réglez `BIND_ADDRESS` sur l’adresse locale du serveur.
- **HTTPS.** Derrière un proxy inverse HTTPS, renseignez `LECTIVANE_PUBLIC_URL` avec l’adresse HTTPS externe sans chemin et passez `COOKIE_SECURE` à `true`.
- **Mode communautaire.** Le rôle de propriétaire reste lié à ce compte. Le propriétaire gère par défaut les téléchargements externes et peut autoriser d’autres comptes à déposer certains formats.

Recréez le conteneur comme indiqué plus haut après toute modification de `.env`. Gardez ce fichier confidentiel. Les réglages de réseau et de volumes présentés ici concernent Compose. Avec `docker run`, adaptez directement les options de port et de montage.

</details>

## Variables Docker

Compose lit le `.env` de l’hôte à côté de `compose.yaml`. Un tiret indique une valeur vide. Gardez les secrets privés. Avec `docker run`, réglez directement les ports publiés et les montages.

| Variable | Par défaut | Utilisation |
| --- | --- | --- |
| `BIND_ADDRESS` | `127.0.0.1` | Adresse de l’hôte. `0.0.0.0` écoute sur toutes les interfaces IPv4. |
| `LECTIVANE_NATIVE_PORT` | `8792` | Port publié sur l’hôte. |
| `LECTIVANE_DATABASE_ENGINE` | — | Vide, ouvre l’assistant sur une installation neuve. `sqlite` démarre directement. `postgresql` exige une connexion. |
| `LECTIVANE_DATABASE_URL` | — | URL PostgreSQL 16+ complète. Elle suffit à sélectionner PostgreSQL. Les administrateurs Docker peuvent la lire. |
| `LECTIVANE_DATABASE_URL_FILE` | — | Chemin dans le conteneur du fichier contenant l’URL, monté en lecture seule. Laisser l’URL directe vide. |
| `SETUP_TOKEN` | — | Facultatif avec l’assistant. Sans valeur, lisez `/config/setup-code`. |
| `LECTIVANE_OWNER` | — | Facultatif. Désigne un administrateur local sur un serveur sans propriétaire ou préconfigure le propriétaire avec un fichier de mot de passe. |
| `LECTIVANE_OWNER_PASSWORD_FILE` | — | Fichier monté du mot de passe initial du propriétaire. Requiert une base vide et `LECTIVANE_OWNER`. |
| `TZ` | `Europe/Paris` | Fuseau horaire IANA des tâches. |
| `LECTIVANE_DEFAULT_LANGUAGE` | `fr` | Langue initiale de l’interface. `fr` `en` `es` `it` `pt` |
| `LECTIVANE_PUBLIC_URL` | — | Adresse HTTPS des liens et de Kobo, sans chemin. |
| `COOKIE_SECURE` | `false` | Activer avec `true` derrière un proxy HTTPS. |
| `LECTIVANE_LOG_LEVEL` | `info` | Journal serveur. Valeurs possibles `debug`, `info`, `warn`, `error` et `off`. |
| `LECTIVANE_LOG_FILE` | `false` | Avec `true` et un dossier privé monté sur `/logs`, enregistre les journaux JSON dans trois fichiers de 10 Mio au maximum. |
| `LECTIVANE_COLOR` | `auto` | Couleurs de la bannière du terminal. Valeurs possibles `auto`, `always` et `never`. |

<details>
<summary><strong>Stockage et dossiers d’import</strong></summary>

Les volumes nommés du Compose officiel sont prêts à l’emploi. Pour monter un dossier de l’hôte, indiquez son chemin absolu et gardez le chemin du conteneur indiqué dans le tableau. Montez les transferts terminés en lecture seule.

**Rappel pour le dossier privé sur Linux et Unraid.** Dans le terminal de l’hôte, en tant que `root`, placez-vous dans le dossier qui contient `config/` avec `cd /mnt/user/appdata/lectivane`. Adaptez ce chemin et vérifiez que `config/` est bien le dossier dédié à Lectivane, sans lien symbolique.

```bash
chown 1000:1000 config/
chmod 700 config/
```

Vérifiez avec `stat -c '%u:%g %a %n' config/`. Le résultat attendu est `1000:1000 700 config/`. Gardez `/data` privé et préservez les droits de partage de `/downloads`. Les deux dossiers doivent rester accessibles en écriture à `1000:1000`.

| Compose | Par défaut | Dans le conteneur | Docker |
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
<summary><strong>Transferts, e-mails, cache et réseau</strong></summary>

| Variable | Par défaut | Utilisation |
| --- | --- | --- |
| `LECTIVANE_SYNC_MINUTES` | `60` | Intervalle initial des catalogues en minutes. 0 pour le mode manuel, sinon 5 à 10080. |
| `LECTIVANE_PARALLEL_DOWNLOADS` | `2` | Transferts simultanés, 1 à 8. |
| `LECTIVANE_COVER_CACHE_MAX_MB` | `256` | Cache des jaquettes, 1 à 8192 Mio. |
| `LECTIVANE_MAIL_MAX_MB` | `20` | Limite initiale des pièces jointes SMTP, 1 à 100 Mio. |
| `MAX_FILE_MB` | `4096` | Taille maximale par fichier en Mio. |
| `WEB_HOSTS` | — | Noms d’hôtes Web privés autorisés, séparés par des virgules. |
| `USER_AGENT` | `Lectivane/1.0` | Identifiant du client HTTP. |
| `PROXY_AUTH_SECRET` | — | Proxy de confiance uniquement. Au moins 32 octets. |
| `LECTIVANE_SOURCE_URL` | `ZIP` | Archive exacte des sources sur la page de licence. Vide en compilation locale. |

</details>

<details>
<summary><strong>Relais facultatif · <code>--profile assistant</code></strong></summary>

| Variable | Par défaut | Utilisation |
| --- | --- | --- |
| `LECTIVANE_MCP_TOKEN` | — | Jeton Lectivane pour les propositions. |
| `LECTIVANE_AI_URL` | — | URL complète du service de conversation. |
| `LECTIVANE_AI_MODEL` | — | Nom du modèle. |
| `LECTIVANE_AI_KEY` | — | Clé API facultative du modèle, distincte du jeton MCP. |

</details>

<details>
<summary><strong>Variables avancées à transmettre explicitement au conteneur</strong></summary>

| Variable | Par défaut | Utilisation |
| --- | --- | --- |
| `HOST` | `0.0.0.0` | Adresse d’écoute interne. |
| `PORT` | `8792` | Port HTTP interne. |
| `LECTIVANE_MANAGER_8_INCOMING_DIR` | — | Exemple pour le responsable 8. Adapter l’identifiant et ajouter un montage distinct en lecture seule. |
| `LECTIVANE_MCP_URL` | `http://127.0.0.1:8792/mcp` | Adresse MCP du relais. |
| `FFMPEG` | `ffmpeg` | Exécutable FFmpeg. |
| `LECTIVANE_OFFLINE` | — | `1` pour les tests isolés. Le réseau reste accessible. |

</details>

## Applications compatibles

Lectivane peut héberger vos fichiers en toute autonomie. Pour connecter une autre bibliothèque, privilégiez un compte dédié. Le tableau indique les fonctions disponibles après configuration.

| Application | Accès au catalogue | Connexion et import des lecteurs | Copie depuis Lectivane |
| --- | --- | --- | --- |
| **Lectivane** | Clé de partage | Non | Non |
| **Calibre** | Serveur de contenu via OPDS | Non | Non |
| **Calibre-Web** | OPDS | Oui | Envoi web / dossier Calibre-Web Automated |
| **Kavita** | Clé d’authentification | Oui | Dossier partagé |
| **Komga** | Clé API | Oui | Dossier partagé |
| **Grimmory** | OPDS | Oui | API / Bookdrop |
| **BookOrbit** | OPDS | Oui | Clé API / Library Dock |
| **Jellyfin** | Bibliothèque de livres | Oui | Dossier partagé |
| **Audiobookshelf** | Clé API | Oui | Dossier audio partagé |
| **OPDS 1.2** | Flux d’acquisition | Non | Non |

**Relier deux instances Lectivane.** Sur le serveur source, ouvrez **Connexions → Bibliothèques** et créez une clé de partage pour le serveur destinataire. Sur ce dernier, ajoutez une bibliothèque Lectivane avec l’adresse de la source et sa clé. La clé partage toutes les fiches locales admissibles, y compris les ajouts futurs. Le téléchargement des fichiers doit être autorisé des deux côtés. Les catalogues connectés et les comptes restent privés. Révoquer la clé bloque les prochains accès. Les copies déjà reçues restent sur le serveur destinataire.

Voir une fiche ne donne pas forcément accès au fichier. Le partage et les droits du lecteur déterminent cet accès. Pour copier un livre depuis Lectivane, il faut une destination activée et autorisée. Un dossier partagé doit être accessible aux deux applications.

- **Connexion** avec un compte local, OIDC ou Plex. La double authentification accepte les codes TOTP et les clés d’accès. Chaque administrateur sélectionne au préalable ses lecteurs Plex. Ils s’identifient chez Plex et reviennent dans Lectivane sans choisir de serveur. Plex ne partage aucun média.
- **Gestion des lecteurs** · Chaque compte indique son origine. Combinez la recherche par nom et le filtre par serveur pour retrouver les lecteurs d’une bibliothèque.
- **Notifications** · Les lecteurs choisissent les étapes de leurs demandes à suivre par e-mail. Chaque administrateur peut configurer son webhook. Le propriétaire gère le SMTP commun. Marquer les notifications comme lues laisse les demandes en attente de validation.
- **Métadonnées** · Les fiches peuvent être enrichies avec Apple Books, Google Books, Open Library ou la BnF.

## Lisez à votre rythme

Ouvrez un EPUB sans DRM, un fichier TXT, un PDF non protégé ou une archive CBZ. Essayez le défilement, la page simple ou la double page. Avec votre étagère personnelle activée, vous retrouvez votre progression et vos notes sur votre compte.

![Le lecteur en mode papier avec les réglages de police, de marges et de pagination](docs/github/lecture-fr.jpg)

**Livres audio** · Retrouvez les titres dans le catalogue et téléchargez les fichiers autorisés pour les écouter dans votre application habituelle. Pour un livre Audiobookshelf en plusieurs pistes, ouvrez le serveur d’origine.

**Kobo** · La synchronisation expérimentale transfère les EPUB sélectionnés. Vous pouvez aussi synchroniser la progression dans les deux sens. La liseuse doit pouvoir joindre Lectivane en HTTPS.

## Maintenance du serveur

| Volume Docker | Chemin | Contenu |
| --- | --- | --- |
| `config` | `/config` | Configuration privée liée au volume des données |
| `data` | `/data` | Base SQLite par défaut, état local et cache des jaquettes |
| `downloads` | `/downloads` | Livres locaux et téléchargements |
| `incoming` | `/incoming` | Téléchargements externes terminés, en lecture seule |

Sur un NAS neuf, `DATA_VOLUME` et `DOWNLOADS_VOLUME` acceptent des chemins absolus sur l’hôte. Le compte `1000:1000` doit pouvoir y écrire. Changer de chemin ne déplace aucun fichier.

| Opération | Commande |
| --- | --- |
| Consulter les derniers journaux | `docker compose logs --tail=80 lectivane` |
| Vérifier le serveur | `docker compose exec -T lectivane lectivane -health` |
| Arrêter le service | `docker compose stop` |
| Redémarrer le service arrêté | `docker compose start --wait` |

**Mettre à jour une installation avec une image précompilée**

Sauvegardez vos données, `.env` et `compose.yaml` avant la mise à jour. La commande `docker compose pull` suit la version indiquée dans votre fichier local. Reprenez la commande `curl` ci-dessus avec `-o compose.new.yaml`, comparez les deux fichiers et reportez les changements dans `compose.yaml` en conservant vos réglages et vos volumes. Exécutez ensuite `docker compose config --quiet`, `docker compose pull` et `docker compose up -d --wait`.

Avec `docker run`, utilisez la nouvelle étiquette de l’image et conservez les mêmes volumes. Pour revenir en arrière, restaurez aussi la sauvegarde des données de la version précédente.

### Mettre à jour depuis Git

Arrêtez Lectivane avec `docker compose stop`. Sauvegardez `config`, `data`, `downloads`, votre fichier `.env` s’il existe et vos dossiers personnalisés. Conservez les volumes quand vous remplacez le conteneur. Après avoir vérifié la sauvegarde, exécutez ces commandes à la racine du dépôt.

```sh
git pull --ff-only
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

## Participer au projet

[Guide de contribution](CONTRIBUTING.md) · [Signaler un problème](https://github.com/Lectivane/lectivane/issues) · [Signaler une faille en privé](SECURITY.md)

Le logiciel est sous [GNU AGPL v3 uniquement](LICENSE). Les textes originaux de la documentation sont sous [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). Consultez les [crédits des composants tiers](THIRD_PARTY_NOTICES.md) et les [conditions d’utilisation de la marque et des illustrations](TRADEMARKS.md). La licence du logiciel ne couvre pas vos livres.

<p align="center">
  <a href="README.md">English</a> · <strong>Français</strong> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>
