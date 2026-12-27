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
  <a href="#démarrage-rapide">Démarrage rapide</a> ·
  <a href="https://lectivane.org/fr/documentation.html">Guide illustré</a> ·
  <a href="#bibliothèques-connectées">Bibliothèques connectées</a> ·
  <a href="CONTRIBUTING.md">Contribuer</a>
</p>

![La page Découvrir de Lectivane avec Orgueil et Préjugés, des livres et des livres audio](docs/github/decouvrir-fr.jpg)

## Une recherche dans toutes vos bibliothèques

Vos romans sont dans Calibre, un ami partage ses mangas depuis Kavita et vos BD attendent dans un dossier. Déposez les BD dans Lectivane et connectez les deux bibliothèques. Une seule recherche vous permet de comparer les exemplaires et de choisir votre édition. Chaque responsable garde la main sur ses fichiers et ses autorisations.

| Pour les lecteurs | Pour les responsables de bibliothèque |
| --- | --- |
| Retrouvez livres, livres audio, mangas et BD par titre, auteur ou ISBN. | Déposez plusieurs fichiers, vérifiez les doublons et relisez les fiches avant publication. |
| Lisez dans le navigateur, ajoutez un signet et reprenez sur un autre appareil. | Choisissez qui peut voir les fiches, demander un exemplaire ou le télécharger directement. |
| Demandez une édition manquante et suivez votre demande. | Traitez les demandes et choisissez les livres à copier dans votre bibliothèque connectée. |

## Lisez à votre rythme

Ouvrez un EPUB sans DRM, un fichier TXT, un PDF non protégé ou une archive CBZ. Essayez le défilement, la page simple ou la double page. Avec votre étagère personnelle activée, vous retrouvez votre progression et vos notes sur votre compte.

![Le lecteur en mode papier avec les réglages de police, de marges et de pagination](site/captures/lecture.jpg)

**Livres audio** · Retrouvez les titres dans le catalogue et téléchargez les fichiers autorisés pour les écouter dans votre application habituelle. Pour un livre Audiobookshelf en plusieurs pistes, ouvrez le serveur d’origine.

**Kobo** · La synchronisation expérimentale transfère les EPUB sélectionnés. Vous pouvez aussi synchroniser la progression dans les deux sens. La liseuse doit pouvoir joindre Lectivane en HTTPS.

## Démarrage rapide

Après avoir installé Git et Docker Compose, exécutez ces commandes sur votre ordinateur.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build
```

Ouvrez [localhost:8792](http://localhost:8792/) et créez le premier compte administrateur. Vous pouvez choisir la langue dans votre profil. Déposez un livre que vous avez le droit de partager, vérifiez sa fiche et ouvrez-le dans le lecteur.

Par défaut, seul cet ordinateur peut accéder au port. Consultez [les réglages](.env.example) avant d’ouvrir l’accès au réseau. Configurez HTTPS et sauvegardez vos données et téléchargements avant toute mise à jour. La plateforme de référence est Linux AMD64.

## Bibliothèques connectées

Lectivane fonctionne en autonomie. Vous pouvez y connecter un serveur existant à tout moment.

| Collection | Services compatibles |
| --- | --- |
| Livres et BD | Calibre, Calibre-Web, Kavita, Komga, Grimmory, BookOrbit |
| Audio et multimédia | Audiobookshelf, Jellyfin |
| Catalogues | Flux d’acquisition OPDS 1.2 |

Les fonctions varient selon le connecteur et le compte. Une fiche visible ne donne pas forcément accès au fichier. Pour copier un livre vers une autre bibliothèque, il faut une destination configurée et une autorisation. En mode communautaire, le propriétaire gère par défaut les téléchargements externes.

## Participer au projet

[Guide de contribution](CONTRIBUTING.md) · [Signaler un problème](https://github.com/Lectivane/lectivane/issues) · [Signaler une faille en privé](SECURITY.md)

Le logiciel est sous [GNU AGPL v3 uniquement](LICENSE). Les textes originaux de la documentation sont sous [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). Consultez les [crédits des composants tiers](THIRD_PARTY_NOTICES.md) et les [conditions d’utilisation de la marque et des illustrations](TRADEMARKS.md). La licence du logiciel ne couvre pas vos livres.

<p align="center">
  <a href="README.md">English</a> · <strong>Français</strong> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>
