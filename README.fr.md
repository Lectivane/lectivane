<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Vos livres réunis sur votre propre serveur.</strong><br>
  Créez une bibliothèque avec vos fichiers ou réunissez plusieurs collections. Chaque responsable choisit ce qu’il partage.
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>Français</strong> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="compose.yaml"><img src="docs/github/docker.svg" height="24" alt="Docker Compose"></a>
  <a href="lectivane-native/internal/core/migrations"><img src="docs/github/sqlite.svg" height="24" alt="SQLite"></a>
</p>

<p align="center">
  <a href="#télécharger-un-livre">Téléchargements</a> ·
  <a href="#installer-avec-docker">Installation</a> ·
  <a href="#applications-compatibles">Compatibilité</a> ·
  <a href="#lisez-à-votre-rythme">Lecture</a> ·
  <a href="#maintenance-du-serveur">Maintenance</a> ·
  <a href="https://lectivane.org/fr/documentation.html">Guide illustré</a>
</p>

![La page Découvrir de Lectivane avec Orgueil et Préjugés, des livres et des livres audio](docs/github/decouvrir-fr.jpg)

## Une recherche dans toutes vos bibliothèques

Vos romans sont dans Calibre, un ami partage ses mangas depuis Kavita et vos BD attendent dans un dossier. Déposez les BD dans Lectivane et connectez les deux bibliothèques. Une seule recherche vous permet de comparer les exemplaires et de choisir votre édition. Chaque responsable garde la main sur ses fichiers et ses autorisations.

| Pour les lecteurs | Pour les responsables de bibliothèque |
| --- | --- |
| Retrouvez livres, livres audio, mangas et BD par titre, auteur ou ISBN. | Déposez plusieurs fichiers, vérifiez les doublons et relisez les fiches avant publication. |
| Lisez dans le navigateur, ajoutez un signet et reprenez sur un autre appareil. | Choisissez qui peut voir les fiches, demander un exemplaire ou le télécharger directement. |
| Demandez une édition manquante et suivez votre demande. | Traitez les demandes et choisissez les livres à copier dans votre bibliothèque connectée. |

## Comment Lectivane relie vos bibliothèques

Lectivane fonctionne aussi en autonomie. Connectez une bibliothèque pour explorer son catalogue sans copier tous ses fichiers. Par exemple, quand vous importez un EPUB de Calibre-Web dans Kavita, Lectivane vérifie les droits, le format et les doublons éventuels. L’original reste dans Calibre-Web.

[![Neuf sources facultatives alimentent le catalogue de Lectivane. Sept destinations peuvent recevoir des copies. Les flèches en pointillé indiquent la synchronisation du catalogue et les flèches orange le transfert des fichiers.](docs/github/architecture-fr.svg)](docs/github/architecture-fr.svg)

## Télécharger un livre

Le livre est déjà partagé ? Ouvrez sa fiche, choisissez votre exemplaire et cliquez sur **Télécharger**. Si l’édition manque, envoyez une demande. Le responsable peut alors lancer **Rechercher le fichier** à partir de la fiche du livre.

| Source | Comment récupérer le livre |
| --- | --- |
| Bibliothèque connectée | Téléchargez directement le fichier si la bibliothèque et votre compte le permettent. |
| Téléchargement web direct | Lectivane récupère les fichiers accessibles par un lien autorisé, par exemple un EPUB du projet Gutenberg. |
| BitTorrent | Interrogez vos indexeurs avec **Prowlarr** ou **Jackett**, vérifiez l’édition et envoyez le torrent à **qBittorrent** ou **Transmission**. |
| Usenet | Recherchez le livre avec Prowlarr ou Newznab et envoyez le fichier NZB à **SABnzbd**. |

En mode communautaire, le propriétaire traite les demandes externes par défaut. Un administrateur en mode avancé peut utiliser ses propres services après validation. Les lecteurs suivent leurs demandes sans voir les indexeurs privés ni les identifiants.

**Vous utilisez un client de téléchargement séparé ?** Pour que Lectivane retrouve les fichiers terminés, indiquez dans `INCOMING_VOLUME` le chemin du dossier de fin de téléchargement sur l’hôte Docker. Compose le monte en lecture seule dans `/incoming`. Utilisez uniquement des contenus que vous êtes autorisé à télécharger et à partager.

## Installer avec Docker

Choisissez **une seule méthode** dans un nouveau dossier. L’image Linux AMD64 réunit le serveur Go, l’interface web et SQLite. Vous pouvez commencer avec vos propres livres. Les clients de téléchargement sont facultatifs.

### Compose avec l’image prête à l’emploi

L’[image et les fichiers de la version](https://github.com/Lectivane/lectivane/releases) seront accessibles dès publication. Si la version ne figure pas dans la liste, utilisez la compilation depuis les sources ci-dessous. Prévoyez Docker Compose avec l’option `--wait`.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/download/v1.4.1-go.2/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Docker sans Compose

Dans un terminal Linux ou macOS, conservez `.env` et les deux volumes nommés. Pour un client de téléchargement séparé, ajoutez `--mount type=bind,src=/srv/livres/termines,dst=/incoming,readonly` avant le nom de l’image, en adaptant le chemin sur l’hôte.

```sh
touch .env
docker pull ghcr.io/lectivane/lectivane:1.4.1-go.2
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.4.1-go.2
docker ps --filter name=lectivane
```

### Compilation depuis les sources

Avec Git et Docker Compose, construisez [l’image](Dockerfile) sur votre machine. Cette méthode fonctionne aussi avant la première publication de l’image.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

### Première connexion

1. Ouvrez [Lectivane](http://localhost:8792/) sur la machine hôte et créez le premier administrateur local. Le français est la langue par défaut. Chacun peut changer de langue dans son profil.
2. **Après la création du compte**, ajoutez `LECTIVANE_OWNER=Camille` au fichier `.env` en remplaçant `Camille` par l’identifiant exact de l’administrateur. Le propriétaire pourra alors déposer des livres.
3. Avec Compose, lancez `docker compose up -d --wait`. Avec `docker run`, arrêtez et retirez uniquement le conteneur avec `docker stop lectivane && docker rm lectivane`, puis relancez `docker run` avec les mêmes volumes. Reconnectez-vous.
4. Déposez un EPUB sans DRM que vous pouvez partager, vérifiez sa fiche et validez-la. Ouvrez le livre pour essayer le lecteur.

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

- **Réseau local.** Créez d’abord l’administrateur en local. Si la première connexion doit se faire à distance, définissez un `SETUP_TOKEN` unique et confidentiel avant le démarrage. Pour donner accès au réseau local, indiquez l’adresse IP locale de la machine dans `BIND_ADDRESS`.
- **HTTPS.** Derrière un proxy inverse HTTPS, renseignez `LECTIVANE_PUBLIC_URL` avec l’adresse HTTPS externe sans chemin et passez `COOKIE_SECURE` à `true`.
- **Mode communautaire.** Le rôle de propriétaire reste lié à ce compte. Le propriétaire gère par défaut les téléchargements externes et peut autoriser d’autres comptes à déposer certains formats.

Recréez le conteneur comme indiqué plus haut après toute modification de `.env`. Gardez ce fichier confidentiel. Les réglages de réseau et de volumes présentés ici concernent Compose. Avec `docker run`, adaptez directement les options de port et de montage.

</details>

## Applications compatibles

Lectivane peut héberger vos fichiers en toute autonomie. Pour connecter une autre bibliothèque, privilégiez un compte dédié. Le tableau indique les fonctions disponibles après configuration.

| Application | Accès au catalogue | Connexion et import des lecteurs | Copie depuis Lectivane |
| --- | --- | --- | --- |
| **Calibre** | Serveur de contenu via OPDS | Non | Non |
| **Calibre-Web** | OPDS | Oui | Envoi web / dossier Calibre-Web Automated |
| **Kavita** | Clé d’authentification | Oui | Dossier partagé |
| **Komga** | Clé API | Oui | Dossier partagé |
| **Grimmory** | OPDS | Oui | API / Bookdrop |
| **BookOrbit** | OPDS | Oui | Clé API / Library Dock |
| **Jellyfin** | Bibliothèque de livres | Oui | Dossier partagé |
| **Audiobookshelf** | Clé API | Oui | Dossier audio partagé |
| **OPDS 1.2** | Flux d’acquisition | Non | Non |

Voir une fiche ne donne pas forcément accès au fichier. Le partage et les droits du lecteur déterminent cet accès. Pour copier un livre depuis Lectivane, il faut une destination activée et autorisée. Un dossier partagé doit être accessible aux deux applications.

- **Connexion** · Comptes locaux, OIDC et Plex. Plex sert uniquement à se connecter. La double authentification accepte les codes TOTP et les clés d’accès.
- **Métadonnées** · Les fiches peuvent être enrichies avec Apple Books, Google Books, Open Library ou la BnF.

## Lisez à votre rythme

Ouvrez un EPUB sans DRM, un fichier TXT, un PDF non protégé ou une archive CBZ. Essayez le défilement, la page simple ou la double page. Avec votre étagère personnelle activée, vous retrouvez votre progression et vos notes sur votre compte.

![Le lecteur en mode papier avec les réglages de police, de marges et de pagination](site/captures/lecture.jpg)

**Livres audio** · Retrouvez les titres dans le catalogue et téléchargez les fichiers autorisés pour les écouter dans votre application habituelle. Pour un livre Audiobookshelf en plusieurs pistes, ouvrez le serveur d’origine.

**Kobo** · La synchronisation expérimentale transfère les EPUB sélectionnés. Vous pouvez aussi synchroniser la progression dans les deux sens. La liseuse doit pouvoir joindre Lectivane en HTTPS.

## Maintenance du serveur

| Volume Docker | Chemin | Contenu |
| --- | --- | --- |
| `data` | `/data` | Base SQLite, comptes et réglages |
| `downloads` | `/downloads` | Livres locaux et téléchargements |
| `incoming` | `/incoming` | Téléchargements externes terminés, en lecture seule |

Sur un NAS neuf, `DATA_VOLUME` et `DOWNLOADS_VOLUME` acceptent des chemins absolus sur l’hôte. Le compte `1000:1000` doit pouvoir y écrire. Changer de chemin ne déplace aucun fichier.

| Opération | Commande |
| --- | --- |
| Consulter les derniers journaux | `docker compose logs --tail=80 lectivane` |
| Vérifier le serveur | `docker compose exec -T lectivane lectivane -health` |
| Arrêter le service | `docker compose stop` |
| Redémarrer le service arrêté | `docker compose start --wait` |

Pour une image précompilée, sauvegardez vos données, consultez la nouvelle release et reprenez son fichier Compose ou son numéro d’image dans `docker run`. Conservez les mêmes volumes. Pour revenir en arrière, restaurez aussi la sauvegarde des données de la version précédente.

### Mettre à jour depuis Git

Arrêtez Lectivane avec `docker compose stop`. Sauvegardez `data`, `downloads`, votre fichier `.env` s’il existe et vos dossiers personnalisés. Conservez les volumes quand vous remplacez le conteneur. Après avoir vérifié la sauvegarde, exécutez ces commandes à la racine du dépôt.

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
