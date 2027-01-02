# Utiliser PostgreSQL avec Lectivane

Depuis la [version 1.6.0-go.1](https://github.com/Lectivane/lectivane/releases/tag/v1.6.0-go.1), une **installation neuve** peut utiliser un serveur PostgreSQL 16 ou plus récent. La même image Docker prend en charge les deux moteurs.

## Premier démarrage de Lectivane 1.7 dans Docker

Le serveur Docker 1.7 exige un volume de configuration privé. Commencez par la [section de mise à jour](#volumes-et-mise-à-jour) si vous utilisez déjà Lectivane.

Enregistrez le [Compose de la dernière version stable](https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml) sous le nom `compose.yaml` dans un dossier vide. Gardez le port sur la boucle locale. Exécutez `docker compose pull` puis `docker compose up -d --wait`. Compose crée les volumes automatiquement. Pour suivre le [guide illustré](https://lectivane.org/fr/documentation.html#installer), vous pouvez laisser les variables de base de données vides et démarrer sans fichier `.env`.

1. Ouvrez [Lectivane](http://localhost:8792/) sur l’hôte ou utilisez votre adresse HTTPS. Depuis la version 1.8, l’IP privée et le port HTTP publié conviennent aussi sur un réseau de confiance.
2. Sur le serveur, exécutez `docker compose exec lectivane cat /config/setup-code`. Si vous avez défini `SETUP_TOKEN`, utilisez sa valeur. Gardez le code confidentiel pour la création du compte propriétaire.
3. Conservez **SQLite** pour un stockage intégré ou choisissez **PostgreSQL** pour connecter votre serveur externe. Dans ce cas, renseignez la connexion et vérifiez-la avant de confirmer l’installation.

| Démarrage souhaité | Configuration |
| --- | --- |
| Choix guidé | Ne définir ni moteur, ni URL, ni création automatique de compte. Préparation limitée à l’assistant et à `/health`. Le champ `databaseReady` vaut `false` pendant cette étape. |
| SQLite direct | `LECTIVANE_DATABASE_ENGINE=sqlite`. Le déploiement automatisé avec fichier de mot de passe propriétaire, sans URL, conserve aussi le démarrage SQLite. |
| PostgreSQL direct | Une seule variable d’URL suffit. `LECTIVANE_DATABASE_ENGINE=postgresql` est facultatif et bloque un démarrage sans connexion. |
| Reprise | Réutiliser la configuration et les données de la même instance. Une connexion fournie par Docker doit rester fournie par Docker. Aucun remplacement silencieux d’une connexion saisie dans l’assistant. |

### Connexion de l’assistant à PostgreSQL

Préparez une base vide et un compte dédié. Saisissez l’hôte sans protocole, le port, la base, le compte et son mot de passe. Les noms de compte et de base simples acceptent les lettres latines sans accents, les chiffres, les points, le tiret et le tiret bas. Le formulaire ne modifie jamais le `.env` de l’hôte. Après installation, il n’est plus disponible.

Le HTTPS du navigateur vers Traefik et le TLS de Lectivane vers PostgreSQL se règlent séparément. **Depuis la version 1.8.1-go.1**, la case **Exiger TLS aussi en local** est décochée par défaut. Les assistants antérieurs exigent TLS pour toute base PostgreSQL.

| Serveur PostgreSQL | Réglage dans le nouvel assistant |
| --- | --- |
| Réseau privé de confiance, sans certificat | Laissez la case décochée. Les échanges ne sont pas chiffrés. Utilisez une IP privée ou le nom du conteneur sur un réseau Docker commun. |
| Réseau local avec certificat | Cochez la case. Lectivane vérifie le certificat et l’identité du serveur (`verify-full`). |
| Adresse publique ou nom de domaine ordinaire | Lectivane impose `verify-full` même si la case est décochée. Un certificat invalide bloque la connexion. |

Les connexions sans TLS sont limitées aux adresses privées ou de bouclage, aux noms simples comme `postgresql17` et aux noms se terminant par `.local`, `.lan`, `.home.arpa`, `.internal` ou `.localhost`. Chaque nouvelle connexion sans TLS doit atteindre une IP privée ou de bouclage, y compris après un redémarrage. Un échec TLS ne déclenche jamais une seconde tentative en clair. Les réglages des installations existantes restent inchangés.

Dans pgAdmin, exécutez `SHOW ssl;` pour savoir si le serveur accepte TLS. Si vous l’exigez, [configurez le certificat et la clé côté PostgreSQL](https://www.postgresql.org/docs/17/ssl-tcp.html). L’hôte saisi doit être couvert par le certificat. Pour une autorité privée, des noms complexes ou une rotation gérée par votre infrastructure, utilisez la configuration directe par fichier. Vérifiez aussi que [les règles de PostgreSQL](https://www.postgresql.org/docs/17/auth-pg-hba-conf.html) autorisent le compte et le réseau de Lectivane dans le mode choisi. Une règle `hostssl` seule ne permet pas de connexion sans TLS.

### Dossiers Docker sur un NAS

Avec les volumes nommés du Compose officiel, Docker prépare les trois volumes. Passez directement à l’assistant. Ce qui suit concerne les **dossiers de l’hôte** montés dans le conteneur, par exemple sur Unraid. Le même réglage s’applique à SQLite et à PostgreSQL.

| Montage | Contenu | Droits sur le dossier de l’hôte |
| --- | --- | --- |
| `/config` | Choix de la base, code privé et configuration | Propriétaire UID **1000**, mode **0700** obligatoire. Seul le propriétaire peut lister, modifier et traverser ce dossier. |
| `/data` | Clé privée, données de l’instance et base SQLite éventuelle | Lecture, écriture et traversée pour l’UID 1000. Gardez-le privé, y compris avec PostgreSQL. |
| `/downloads` | Livres et fichiers téléchargés | Mêmes accès pour Lectivane. Si un autre logiciel les utilise, préservez également ses droits. |

L’image tourne sous `1000:1000` (utilisateur et groupe du processus). Il est inutile de créer un compte Lectivane sur le NAS. Un montage masque le dossier de l’image. Si Docker a créé le répertoire hôte en tant que root, Lectivane ne peut pas s’en attribuer la propriété. Gardez trois dossiers persistants et distincts, accessibles en écriture même avec `read_only: true`. Réservez `:ro` aux entrées en lecture seule. [Fonctionnement des montages Docker](https://docs.docker.com/engine/storage/bind-mounts/#bind-mounting-over-existing-data).

#### Installation neuve sur Unraid

Dans le terminal Bash du NAS, en administrateur, adaptez le chemin avant toute commande. Exécutez ceci **avant le premier démarrage**, uniquement pour trois dossiers neufs et privés. Le mode privé est ici un choix pour `data` et `downloads`.

```bash
install -d -o 1000 -g 1000 -m 0700 /mnt/user/appdata/lectivane/{config,data,downloads}
```

**Si seul `config/` reste à préparer**, placez-vous dans son dossier parent avec `cd /mnt/user/appdata/lectivane`. Vérifiez le chemin et l’absence de lien symbolique. Depuis le terminal `root` de l’hôte, exécutez ces deux commandes sur le dossier dédié à Lectivane.

```bash
chown 1000:1000 config/
chmod 700 config/
```

`stat -c '%u:%g %a %n' config/` doit afficher `1000:1000 700 config/`. Ces commandes laissent `data/` et `downloads/` intacts.

Avec un Compose personnalisé, définissez `LECTIVANE_DIR=/mnt/user/appdata/lectivane` dans le `.env` et ajoutez au service les trois sous-dossiers.

```yaml
    volumes:
      - "${LECTIVANE_DIR:?Dossier manquant}/config:/config"
      - "${LECTIVANE_DIR:?Dossier manquant}/data:/data"
      - "${LECTIVANE_DIR:?Dossier manquant}/downloads:/downloads"
```

Avec le Compose officiel, indiquez plutôt les chemins complets dans `CONFIG_VOLUME`, `DATA_VOLUME` et `DOWNLOADS_VOLUME`. Ce modèle ne lit pas `LECTIVANE_DIR`. Changer de chemin ne déplace aucune donnée.

#### Corriger « volume privé /config requis »

Ces exemples utilisent un conteneur nommé `lectivane`. Si le nom diffère, identifiez-le avec `docker compose ps -a` et remplacez-le dans les commandes Docker. Comparez les chemins réellement montés aux dossiers attendus. Un affichage `1000:1000 700` correspond au mode `0700`.

```bash
docker inspect lectivane --format '{{range .Mounts}}{{println .Source "->" .Destination}}{{end}}'
stat -c '%u:%g %a %n' /mnt/user/appdata/lectivane/{config,data,downloads}
```

Si le montage est incorrect, rectifiez le Compose. Si le chemin de `/config` correspond exactement au dossier dédié ci-dessous, sans lien symbolique, sauvegardez d’abord l’installation existante puis corrigez uniquement ce dossier.

```bash
docker stop lectivane &&
chown 1000:1000 /mnt/user/appdata/lectivane/config &&
chmod 0700 /mnt/user/appdata/lectivane/config &&
docker start lectivane
```

Vérifiez avec `docker logs --since 30s lectivane`. Gardez les journaux privés. Ne changez pas les droits de toute l’arborescence. Évitez `-R` et `777`. Si le propriétaire et les permissions sont déjà corrects, vérifiez le montage persistant et les droits d’écriture. Ne supprimez aucun fichier pour relancer l’assistant.

#### Port 8792 déjà utilisé

En cas de `port is already allocated`, vérifiez les ports publiés à gauche de la flèche et les services du NAS. Si une autre instance utilise vos dossiers, identifiez-la avant toute nouvelle installation. Deux instances ne doivent jamais partager les mêmes données.

```bash
docker ps --format 'table {{.Names}}\t{{.Ports}}'
ss -ltnp | grep -E ':(8792|8793)[[:space:]]'
```

Si le port **8793** est libre, adaptez le port de l’hôte dans le `.env` du modèle Unraid (`LECTIVANE_PORT=8793`) ou du Compose officiel (`LECTIVANE_NATIVE_PORT=8793`). Pour un port écrit en dur, remplacez `8792:8792` par `8793:8792` en conservant l’adresse d’écoute. Le port interne reste 8792. Exécutez les commandes suivantes à côté de `compose.yaml` et adaptez la cible du proxy HTTPS.

```bash
docker compose config --quiet &&
docker compose up -d --wait &&
docker compose port lectivane 8792
```

#### Code de première installation

Avec l’assistant, omettez `SETUP_TOKEN` et les variables de base de données. Le code est généré dans le volume privé. Une fois le conteneur démarré, lisez-le dans le terminal du NAS.

```bash
docker exec lectivane cat /config/setup-code
```

Utilisez le même code pour valider la base et créer le premier compte. Celui-ci devient propriétaire du serveur, comme avec SQLite. Gardez le code secret. En déploiement direct sans assistant, prévoyez un code privé avant toute ouverture réseau ou préconfigurez le premier compte.

### Accès à l’assistant sur le réseau local

Jusqu’à l’image `1.7.1-go.1` incluse, ouvrez le domaine HTTPS ou utilisez localhost. À partir de la version 1.8, laissez `COOKIE_SECURE=false` et ouvrez `http://IP_PRIVÉE:PORT_PUBLIÉ` depuis le réseau local de confiance. Indiquez l’IP privée du NAS ou un nom en `.local`, `.lan` ou `.home.arpa`. La connexion doit venir d’une adresse privée ou de la boucle locale. L’origine du navigateur doit correspondre au nom et au port. Aucune option à cocher.

Le code et les mots de passe passent en clair sur ce trajet HTTP. Utilisez HTTPS sur un réseau partagé ou à distance. Le port du conteneur parle HTTP. Pour utiliser HTTPS, ouvrez l’adresse du proxy avec son certificat. Si `COOKIE_SECURE=true`, utilisez le domaine HTTPS dès le départ.

### HTTPS derrière un proxy inverse

Le navigateur ouvre par exemple `https://livres.example.org`. Le DNS pointe vers le proxy. Ce dernier porte le certificat et peut joindre Lectivane sur `http://192.168.1.2:8793` si ce trajet reste privé et contrôlé. Si les deux conteneurs partagent un réseau Docker, le proxy peut utiliser `http://lectivane:8792` sur ce réseau. Limitez l’accès direct au port HTTP. Le proxy doit préserver le nom de domaine et le port public éventuel dans `Host` ainsi que l’en-tête `Origin` du navigateur. Laissez passer le flux `/api/events` sans mise en tampon.

Avec le Compose officiel ou le modèle Unraid guidé, ajoutez ces deux lignes au `.env` après avoir configuré le proxy. Remplacez le domaine par celui du navigateur.

```dotenv
LECTIVANE_PUBLIC_URL=https://livres.example.org
COOKIE_SECURE=true
```

L’adresse doit correspondre à l’origine HTTPS, sans sous-dossier ni paramètres. Indiquez le port uniquement si le navigateur utilise un port HTTPS différent de 443. Elle sert aux clés d’accès, à Kobo et aux liens par courriel. Lectivane ne la déduit pas des en-têtes du proxy. Le réglage `COOKIE_SECURE=true` réserve les cookies à HTTPS. Utilisez ensuite le domaine plutôt que l’IP en HTTP. Aucune entrée dans `WEB_HOSTS` n’est nécessaire pour le domaine de Lectivane.

Si vous utilisez votre propre Compose, ajoutez également ces deux variables sous `environment` du service. Le fichier `.env` sert à la substitution.

```yaml
    environment:
      LECTIVANE_PUBLIC_URL: "${LECTIVANE_PUBLIC_URL:-}"
      COOKIE_SECURE: "${COOKIE_SECURE:-false}"
```

Depuis le dossier du fichier `compose.yaml`, appliquez les changements et vérifiez le point de santé du domaine.

```bash
docker compose config --quiet &&
docker compose up -d --wait &&
curl -fsS https://livres.example.org/health
```

Une réponse avec `"ok":true` et `"databaseReady":false` est normale tant que l’assistant attend le choix de la base. Vérifiez ensuite que la connexion se maintient sur le domaine HTTPS.

### Exemple avec Traefik et PostgreSQL sur le même NAS

Si PostgreSQL utilise le réseau Docker `bridge` par défaut, vérifiez le port déjà publié avec `docker port postgresql17 5432/tcp`. Adaptez le nom du conteneur. Pour un résultat `0.0.0.0:5433`, utilisez l’IP privée du NAS et le port **5433** dans l’assistant. Ce trajet doit être autorisé par le pare-feu et PostgreSQL. Limitez l’accès au réseau de confiance.

Si le port est privé, préférez un [réseau Docker commun](https://docs.docker.com/engine/network/drivers/bridge/). Voici un exemple pour un conteneur PostgreSQL existant, un réseau `traefik` déjà en service et un domaine couvert par son certificat. Créez le réseau privé une seule fois.

```sh
docker network create --driver bridge --internal lectivane-db
docker network connect --alias postgresql17 lectivane-db postgresql17
```

Conservez le réseau d’origine de PostgreSQL. Si vous recréez son conteneur, rétablissez la seconde connexion ou déclarez-la dans sa configuration permanente. Un réseau interne ne ferme pas les ports déjà publiés ailleurs.

Pour une **installation neuve**, remplacez `livres.example.org` aux deux endroits. Traefik doit déjà gérer le certificat de ce domaine sur `websecure`. Conservez les règles de protection de votre proxy. Pour un serveur existant, gardez impérativement ses montages au lieu de créer de nouveaux volumes.

```yaml
name: lectivane
services:
  lectivane:
    image: ghcr.io/lectivane/lectivane:1.9.0-go.1
    container_name: lectivane
    init: true
    restart: unless-stopped
    stop_grace_period: 25s
    networks: [traefik, lectivane-db]
    environment:
      LECTIVANE_PUBLIC_URL: "https://livres.example.org"
      COOKIE_SECURE: "true"
    volumes:
      - config:/config
      - data:/data
      - downloads:/downloads
    labels:
      traefik.enable: "true"
      traefik.docker.network: "traefik"
      traefik.http.routers.lectivane.rule: "Host(`livres.example.org`)"
      traefik.http.routers.lectivane.entrypoints: "websecure"
      traefik.http.routers.lectivane.tls: "true"
      traefik.http.services.lectivane.loadbalancer.server.port: "8792"
    read_only: true
    tmpfs: [/tmp]
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
volumes:
  config:
  data:
  downloads:
networks:
  traefik:
    external: true
  lectivane-db:
    external: true
```

Démarrez avec `docker compose up -d --wait`. Vérifiez `docker exec lectivane wget -qO- http://127.0.0.1:8792/health` puis `curl -fsS https://livres.example.org/health`. Si le premier répond et que le second renvoie 404, vérifiez le nom du domaine, la destination DNS et le [routeur Traefik](https://doc.traefik.io/traefik/getting-started/faq/). Pour une erreur 502, vérifiez aussi le réseau commun avec Traefik et le port interne **8792** en HTTP. Le port HTTPS **443** est celui du proxy.

Ouvrez le domaine HTTPS, choisissez **PostgreSQL**, puis indiquez `postgresql17` et **5432**. Le nom est résolu sur le réseau privé. Le conteneur de la base n’a pas besoin de rejoindre le réseau du proxy.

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
4. Pour une URL fournie par Docker, Lectivane demande `verify-full` par défaut. Pour une autorité privée, monter le certificat racine en lecture seule et ajouter `&sslrootcert=/run/secrets/ca.crt` à l’URL. Le nom du serveur doit correspondre au certificat. Voir le [guide TLS de PostgreSQL](https://www.postgresql.org/docs/17/libpq-ssl.html). Le mode explicite `sslmode=disable` supprime le chiffrement sans appliquer le contrôle d’adresse de l’assistant. Le réserver à un réseau privé de confiance. Le client ne tente aucun repli sur une connexion en clair.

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
