# Utiliser PostgreSQL avec Lectivane

Depuis la [version 1.6.0-go.1](https://github.com/Lectivane/lectivane/releases/tag/v1.6.0-go.1), une **installation neuve** peut utiliser un serveur PostgreSQL 16 ou plus récent. La même image Docker prend en charge les deux moteurs.

## Premier démarrage de Lectivane 1.7 dans Docker

Le serveur Docker 1.7 exige un volume de configuration privé. Commencez par la [section de mise à jour](#volumes-et-mise-à-jour) si vous utilisez déjà Lectivane.

Enregistrez le [Compose de la dernière version stable](https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml) sous le nom `compose.yaml` dans un dossier vide. Gardez le port sur la boucle locale. Exécutez `docker compose pull` puis `docker compose up -d --wait`. Compose crée les volumes automatiquement. Pour suivre le [guide illustré](https://lectivane.org/fr/documentation.html#installer), vous pouvez laisser les variables de base de données vides et démarrer sans fichier `.env`.

1. Ouvrez [Lectivane](http://localhost:8792/) sur l’hôte ou utilisez votre adresse HTTPS.
2. Sur le serveur, exécutez `docker compose exec lectivane cat /config/setup-code`. Si vous avez défini `SETUP_TOKEN`, utilisez sa valeur. Gardez le code confidentiel pour la création du premier administrateur.
3. Conservez **SQLite** pour un stockage intégré ou choisissez **PostgreSQL** pour connecter votre serveur externe. Dans ce cas, renseignez la connexion et vérifiez-la avant de confirmer l’installation.

| Démarrage souhaité | Configuration |
| --- | --- |
| Choix guidé | Ne définir ni moteur, ni URL, ni création automatique de compte. Préparation limitée à l’assistant et à `/health`. Le champ `databaseReady` vaut `false` pendant cette étape. |
| SQLite direct | `LECTIVANE_DATABASE_ENGINE=sqlite`. Le déploiement automatisé avec fichier de mot de passe propriétaire, sans URL, conserve aussi le démarrage SQLite. |
| PostgreSQL direct | Une seule variable d’URL suffit. `LECTIVANE_DATABASE_ENGINE=postgresql` est facultatif et bloque un démarrage sans connexion. |
| Reprise | Réutiliser la configuration et les données de la même instance. Une connexion fournie par Docker doit rester fournie par Docker. Aucun remplacement silencieux d’une connexion saisie dans l’assistant. |

L’assistant exige HTTPS ou localhost pour la saisie et vérifie le certificat du serveur PostgreSQL. Il attend un nom d’hôte, un port, une base déjà créée et un compte dédié. Les noms de compte et de base simples acceptent les lettres latines sans accents, les chiffres, les points, le tiret et le tiret bas. Pour une autorité de certification privée, des noms complexes ou une rotation gérée par votre infrastructure, utilisez la configuration directe par fichier. Le formulaire ne modifie jamais le `.env` de l’hôte. Après installation, il n’est plus disponible.

### Volumes et mise à jour

- Dans le fichier Compose existant, ajouter `- "${CONFIG_VOLUME:-config}:/config"` au service Lectivane et `config:` à la liste des volumes nommés. Avec `docker run` ajouter `-v lectivane_config:/config`. Garder les montages distincts de `/data` et `/downloads`, et le nom de projet existant. Ne pas monter `/config` dans le relais.
- Pour un dossier sur un NAS, créer un répertoire privé vide appartenant à l’UID 1000, de mode `0700`, hors des partages et de tout répertoire de livres. Le stockage doit accepter les verrous et les liens physiques. Ne pas utiliser `tmpfs`. Le serveur vérifie la présence de montages persistants accessibles en écriture pour `/config` et `/data`. Il refuse un simple répertoire de l’image à la place du volume.
- Au premier démarrage de la version 1.7, les installations existantes conservent le moteur et les paramètres Docker. L’assistant ne s’ouvre pas pour une base SQLite existante ou un répertoire PostgreSQL marqué. Sauvegarder avant la mise à jour. Le remplacement d’un seul volume déjà associé, un contenu illisible ou une incohérence empêchent le démarrage. Restaurer les deux volumes du même point. Ne supprimer ni marqueur, ni clé pour forcer le démarrage.
- `/config/instance.bin` contient le choix du moteur et, uniquement en mode guidé, l’adresse PostgreSQL avec ses identifiants. Le fichier est chiffré et authentifié avec AES-256-GCM. La clé privée `/data/.lectivane-key` est distincte. Préserver les fichiers cachés et les droits `0600`, y compris pour `/config/setup-code` quand il est généré. Un administrateur ayant accès aux deux volumes peut lire cette configuration. Sauvegarder l’ensemble sous protection séparée. Le chiffrement ne couvre ni les bases, ni les livres, ni un `.env`.

## Configuration directe par variables Docker

| Variables au premier démarrage | Moteur |
|---|---|
| Les deux sont vides ou absentes | Assistant pour une nouvelle instance Docker 1.7 sans autre réglage. SQLite par défaut en 1.6, en natif ou avec `LECTIVANE_DATABASE_ENGINE=sqlite`. |
| `LECTIVANE_DATABASE_URL_FILE` seule | PostgreSQL, URL lue depuis un fichier dans le conteneur |
| `LECTIVANE_DATABASE_URL` seule | PostgreSQL, URL complète fournie par la plateforme |
| Les deux sont renseignées, ou la configuration est invalide | Démarrage refusé |

Il n’y a pas de variable de type `DB_TYPE`. La valeur `postgres` seule ne suffit pas. Préférer le fichier pour éviter d’inscrire les identifiants dans le Compose.

Lorsque vous choisissez SQLite, Lectivane crée sa base dans `/data`. Pour PostgreSQL, prévoir une base externe dédiée à une seule instance Lectivane, un volume de données neuf et un volume de téléchargements distinct. Le serveur ne copie ni ne convertit une ancienne bibliothèque. La commande `-migrate-from` est réservée à SQLite.

Un dossier contenant `lectivane-native.sqlite` bloque le passage à PostgreSQL. Avec PostgreSQL, le marqueur `.postgresql` empêche une création SQLite accidentelle au prochain démarrage si le secret manque. Conserver ce fichier. Vérifier également le nom de la base avant chaque modification de l’adresse. Le marqueur ne contrôle pas l’identité du serveur distant.

## Préparer le serveur de base de données

1. Prévoir PostgreSQL 16 ou supérieur, une base UTF-8 et un rôle de connexion réservé à Lectivane, sans droits de superutilisateur. Sur une base vide, son administrateur peut créer le schéma avec `CREATE SCHEMA lectivane AUTHORIZATION lectivane_app;` pour le rôle choisi. Sinon, le rôle doit pouvoir créer ce schéma. L’application crée les objets et applique les migrations au démarrage.
2. Limiter l’accès à l’hôte de Lectivane. Utiliser le nom du serveur joignable **depuis le conteneur**. `localhost` désigne le conteneur lui-même. Ne pas exposer PostgreSQL sur Internet.
3. Enregistrer l’URL complète sur une ligne dans un fichier privé, hors du projet et de ses sauvegardes. Encoder séparément les caractères réservés du nom et du mot de passe. Le format attendu est `postgresql://<compte>:<mot-de-passe-encodé>@<hôte>:5432/<base>?sslmode=verify-full`.
4. Le client demande `verify-full` par défaut. Pour une autorité privée, monter le certificat racine en lecture seule et ajouter `&sslrootcert=/run/secrets/ca.crt` à l’URL. Le nom du serveur doit correspondre au certificat. Voir le [guide TLS de PostgreSQL](https://www.postgresql.org/docs/17/libpq-ssl.html). Le mode explicite `sslmode=disable` est réservé aux essais locaux isolés. Le client ne tente aucun repli sur une connexion en clair.

## Installer avec Compose

### Image publique prête à l’emploi

Dans un nouveau dossier, télécharger le fichier de la dernière version stable. Le nom de projet `lectivane-pg` doit être libre pour créer de nouveaux volumes.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
```

Créer `compose.override.yaml` dans ce même dossier. Le fichier privé `/srv/lectivane/secrets/db-url` doit déjà exister et être lisible par l’UID 1000. Si une autorité de certification privée est utilisée, adapter et décommenter le second montage.

```yaml
services:
  lectivane:
    environment:
      LECTIVANE_DATABASE_URL_FILE: /run/secrets/lectivane-db
    volumes:
      - /srv/lectivane/secrets/db-url:/run/secrets/lectivane-db:ro
      # - /srv/lectivane/secrets/ca.crt:/run/secrets/ca.crt:ro
```

Laisser `LECTIVANE_DATABASE_URL` vide. Garder les variables de volumes de l’instance précédente hors de ce dossier et de cet environnement. Vérifier la configuration et démarrer sur le port local 8792, ou choisir un port libre avec `LECTIVANE_NATIVE_PORT`.

```sh
docker compose -p lectivane-pg config --quiet
docker compose -p lectivane-pg pull
docker compose -p lectivane-pg up -d --wait
docker compose -p lectivane-pg ps
```

Après la création du propriétaire, ouvrir **Administration → Serveur** et vérifier que **Base de données** indique PostgreSQL. Garder le dossier, la surcharge et le même nom de projet pour les mises à jour.

### Compilation locale depuis les sources

Dans une copie de travail dédiée au test, préparer une surcharge `compose.pg.yaml` à côté de `compose.yaml`. Adapter le chemin du fichier privé. Il doit être lisible par l’utilisateur 1000 du conteneur. S’assurer que les variables de volumes de l’instance habituelle sont absentes et prendre un port libre.

```yaml
services:
  lectivane:
    image: lectivane:essai-postgres
    environment:
      LECTIVANE_DATABASE_URL_FILE: /run/secrets/lectivane-db
    volumes:
      - /srv/lectivane/secrets/db-url:/run/secrets/lectivane-db:ro
```

Dans un fichier `.env.pg` distinct, indiquer uniquement `LECTIVANE_NATIVE_PORT=8794`. L’option `-p` isole les volumes nommés du projet de test.

```sh
docker compose --env-file .env.pg -p lectivane-pg -f compose.yaml -f compose.pg.yaml config --quiet
docker compose --env-file .env.pg -p lectivane-pg -f compose.yaml -f compose.pg.yaml up --build -d --wait
```

Ouvrir [l’instance locale de test](http://127.0.0.1:8794/), terminer la création du propriétaire et vérifier le champ **Base de données** dans **Administration → Serveur**. Un arrêt suivi d’un démarrage sur les mêmes volumes et la même base doit conserver le compte. Pour arrêter cette instance, utiliser la même commande Compose avec `stop`.

Hors Compose, monter le fichier en lecture seule et fournir `LECTIVANE_DATABASE_URL_FILE` avec le chemin interne. Une plateforme qui injecte déjà les secrets peut fournir `LECTIVANE_DATABASE_URL` directement. Choisir une seule des deux variables. Ne pas mettre le secret dans la ligne de commande. Les erreurs de démarrage n’affichent pas l’URL.

## Sauvegarde et retour arrière

Arrêter les écritures de Lectivane. Conserver une sauvegarde cohérente de la base externe complète (par exemple avec `pg_dump -Fc`), de `/config`, de `/data`, de `/downloads` et des éventuels dossiers d’import. Le cache local des jaquettes reste un fichier SQLite régénérable. Sauvegarder la configuration et le secret séparément. Le ZIP du projet ne contient aucune copie de la base externe.

Pour vérifier une restauration, utiliser une base distincte et vide, rendre le rôle propriétaire du schéma et de ses objets, restaurer les volumes au même point et ouvrir une instance isolée de version compatible. Contrôler les comptes, les droits et un téléchargement avant remise en service. Pour retrouver une installation SQLite antérieure, relancer sa version avec ses volumes d’origine et sans les variables PostgreSQL. Les changements effectués entre-temps dans PostgreSQL ne seront pas reportés.

## Tests destinés au développement

Utiliser une base de laboratoire vide, distincte du déploiement, et fournir son URL au processus de test via `LECTIVANE_TEST_POSTGRES` uniquement. Le rôle de test doit pouvoir créer des schémas. Depuis `lectivane-native`, lancer `go test -mod=readonly -count=1 -timeout 25m ./internal/core`. Chaque scénario applicatif crée puis enlève son propre schéma aléatoire. Les tests de migration et de restauration SQLite utilisent des fichiers temporaires. Sans cette variable, la suite standard reste sur SQLite.
