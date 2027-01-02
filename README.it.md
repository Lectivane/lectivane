<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Trova e scarica libri in formato EPUB sul tuo server.</strong><br>
  Riunisci le tue biblioteche e amplia la collezione con i torrent, Usenet o i link diretti.
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.fr.md">Français</a> · <a href="README.es.md">Español</a> · <strong>Italiano</strong> · <a href="README.pt.md">Português</a>
</p>

<p align="center">
  <a href="https://github.com/Lectivane/lectivane/releases/latest"><img src="https://img.shields.io/github/v/release/Lectivane/lectivane?label=Release&amp;labelColor=28303a&amp;color=bd4319" height="24" alt="Ultima versione stabile"></a>
  <a href="https://github.com/Lectivane/lectivane/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/Lectivane/lectivane/release.yml?branch=main&amp;label=Build&amp;labelColor=28303a" height="24" alt="Stato della build di rilascio"></a>
  <a href="https://github.com/Lectivane/lectivane/pkgs/container/lectivane"><img src="https://img.shields.io/badge/GHCR-public-255f96?labelColor=28303a" height="24" alt="Immagine Docker pubblica su GHCR"></a>
  <a href="https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml"><img src="docs/github/docker.svg" height="24" alt="Scarica il file Docker Compose più recente"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="https://lectivane.org/it/documentation.html"><img src="https://img.shields.io/badge/Docs-Wiki-3867a0?labelColor=28303a" height="24" alt="Guida illustrata in italiano"></a>
</p>

<p align="center">
  <a href="#dalla-ricerca-al-download">Download</a> ·
  <a href="#installazione-con-docker">Installazione</a> ·
  <a href="#variabili-docker">Variabili Docker</a> ·
  <a href="#applicazioni-compatibili">Compatibilità</a> ·
  <a href="#leggi-al-tuo-ritmo">Lettura</a> ·
  <a href="#manutenzione-del-server">Manutenzione</a> ·
  <a href="https://lectivane.org/it/documentation.html">Guida illustrata</a>
</p>

<a name="scaricare-un-libro"></a>

## Dalla ricerca al download

Cerchi **Il conte di Montecristo in EPUB**? Apri la scheda del libro e scegli una copia disponibile. Se manca l’edizione che cerchi, richiedila e segui l’avanzamento del download.

Lectivane supporta anche **fumetti e manga** (CBZ, CBR, PDF, EPUB 3) e **audiolibri** (M4B, MP3).

| Fonte | Dove cercare | Come ottenere il file |
| --- | --- | --- |
| **Torrent** | Prowlarr o Jackett | Invia il torrent a **qBittorrent** o **Transmission**. |
| **Usenet** | Prowlarr o Newznab | Invia il file NZB a **SABnzbd**. |
| **Link diretto** | Progetto Gutenberg o LibriVox | Scarica un EPUB o uno ZIP con gli MP3 dell’audiolibro. |
| **Catalogo** | File locali o condivisi | Scegli una copia e seleziona **Scarica**. |

Ogni biblioteca decide quali file condividere. **Per impostazione predefinita, le richieste via torrent dei lettori vanno approvate.**

Per i propri libri, il proprietario può selezionare **Cerca il file** nella scheda. **Scegli più tardi** salva il titolo in **Richieste → File da scegliere** senza avviare il download.

<details>
<summary>Scelta dell’edizione, permessi e cartella dei download</summary>

**Come si sceglie l’edizione?** Lectivane ordina i risultati per categoria e raggruppa i torrent duplicati. Per manga e fumetti, un file indicato come EPUB 3 ha la priorità rispetto a un CBZ o CBR equivalente. In caso di dubbi sul volume o sul formato, verifica il file prima di sceglierlo.

Il proprietario può anche attivare **Soulseek** tramite slskd e **Webshare.cz**. I pacchetti **IRC/XDCC** si scelgono manualmente.

In modalità comunitaria il proprietario gestisce per impostazione predefinita le richieste esterne. In modalità avanzata, un amministratore può usare i propri servizi dopo l’approvazione. I lettori possono seguire le richieste senza vedere gli indicizzatori privati o le credenziali.

**Chi può avviare un torrent?** Con il consenso del proprietario, il responsabile può consentire a singoli lettori di avviare il download automatico tramite i propri servizi, solo se esiste un’unica corrispondenza affidabile. Il proprietario e gli amministratori possono simulare i permessi per categoria, salvare un profilo di importazione e modificare più lettori insieme.

**Usi un client di download separato?** In `INCOMING_VOLUME` indica il percorso della cartella dei download completati sul computer che ospita Docker. Compose la monta in sola lettura in `/incoming`. Scarica e condividi solo contenuti autorizzati.

</details>

![La pagina Scopri con Orgoglio e pregiudizio, libri e audiolibri](docs/github/decouvrir-it.jpg)

**[Novità della versione 1.9.0-go.1](RELEASE.md)** · Sfoglia le pagine con un gesto, visualizza un brano in anteprima senza perdere il segno e mantieni lo zoom tra le pagine PDF e CBZ. [Apri la guida illustrata all’installazione](https://lectivane.org/it/documentation.html#installer)

> **Docker** · Se usi già Docker, aggiungi `-v lectivane_config:/config` o integra il nuovo file Compose prima di aggiornare. Mantieni `/data` e `/downloads` invariati.

## Una ricerca in tutte le tue biblioteche

Tieni i romanzi in Calibre, un amico condivide i manga da Kavita e i tuoi fumetti sono in una cartella. Carica i fumetti in Lectivane e collega le due biblioteche. Con una sola ricerca puoi confrontare le copie disponibili e scegliere l’edizione che preferisci. Ogni responsabile mantiene il controllo dei propri file e permessi.

| Per chi legge | Per chi gestisce una biblioteca |
| --- | --- |
| Trova libri, audiolibri, manga e fumetti per titolo, autore o ISBN. | Carica più file, controlla i duplicati e verifica le schede prima della pubblicazione. |
| Leggi nel browser, aggiungi un segnalibro e riprendi da un altro dispositivo. | Decidi chi può vedere le schede, richiedere una copia o scaricarla direttamente. |
| Richiedi un’edizione mancante e segui lo stato della richiesta. | Gestisci le richieste e scegli quali libri copiare nella biblioteca collegata. |

## Come Lectivane collega le tue biblioteche

Lectivane funziona anche in autonomia. Collega una biblioteca per consultarne il catalogo senza copiare tutti i file. Ad esempio, quando importi un EPUB da Calibre-Web in Kavita, Lectivane controlla i permessi, il formato e gli eventuali duplicati. L’originale rimane in Calibre-Web.

[![Dieci fonti facoltative alimentano il catalogo di Lectivane. Sette destinazioni possono ricevere copie. Le frecce tratteggiate indicano la sincronizzazione del catalogo e quelle arancioni il trasferimento dei file. Per una nuova installazione scegli SQLite, il database predefinito, oppure un server PostgreSQL 16+ esterno. Entrambe le opzioni usano /config, /data e /downloads. Puoi copiare un EPUB da Calibre-Web a Kavita conservando l’originale. Per un torrent, Prowlarr o Jackett trova il file, qBittorrent o Transmission lo scarica e Lectivane lo verifica prima di copiarlo nelle biblioteche selezionate.](docs/github/architecture-it.svg)](docs/github/architecture-it.svg)

## Installazione con Docker

### Installare l’ultima versione stabile su Linux AMD64

Esegui questi comandi in una cartella vuota. **Non servono un account GitHub, un file `.env` o un database esterno.** Compose scarica l’immagine pubblica e crea il volume privato `/config` insieme a `/data` e `/downloads`.

<details>
<summary>Cartelle e porte su NAS o Unraid</summary>

Il file Compose ufficiale prepara i volumi con nome. Se monti cartelle del NAS, usa tre percorsi distinti, persistenti e scrivibili. Il contenitore usa `1000:1000`. Solo `/config` richiede il proprietario con UID 1000 e la modalità `0700`. Mantieni `/data` privato e conserva i permessi delle altre applicazioni su `/downloads`.

Solo per una nuova installazione. Apri Bash sul NAS come amministratore e adatta il percorso prima di creare tre cartelle private.

```bash
install -d -o 1000 -g 1000 -m 0700 /mnt/user/appdata/lectivane/{config,data,downloads}
```

Se Lectivane richiede il volume privato /config, verifica i percorsi e i permessi. Adatta il nome del contenitore e i percorsi alla tua installazione.

```bash
docker inspect lectivane --format '{{range .Mounts}}{{println .Source "->" .Destination}}{{end}}'
stat -c '%u:%g %a %n' /mnt/user/appdata/lectivane/{config,data,downloads}
```

Esegui prima un backup. Correggi solo la cartella privata indicata se il percorso corrisponde esattamente al volume montato e non contiene collegamenti simbolici. Evita modifiche ricorsive e la modalità 777.

```bash
docker stop lectivane &&
chown 1000:1000 /mnt/user/appdata/lectivane/config &&
chmod 0700 /mnt/user/appdata/lectivane/config &&
docker start lectivane
```

**Porta già in uso**

Controlla le porte del NAS a sinistra delle frecce. Non usare mai le stesse cartelle per due istanze.

```bash
docker ps --format 'table {{.Names}}\t{{.Ports}}'
ss -ltnp | grep -E ':(8792|8793)[[:space:]]'
```

Se la porta 8793 è libera, usa `LECTIVANE_NATIVE_PORT=8793` con il Compose ufficiale o `LECTIVANE_PORT=8793` se il tuo modello Unraid legge questa variabile. Per una porta fissa usa `8793:8792`. Mantieni la porta interna 8792. Ridistribuisci i servizi e aggiorna il proxy HTTPS.

```bash
docker compose config --quiet &&
docker compose up -d --wait &&
docker compose port lectivane 8792
```

</details>

Il link seguente scarica sempre il file Compose dell’[ultima versione stabile](https://github.com/Lectivane/lectivane/releases/latest). Il file indica la versione esatta dell’immagine. Serve Docker Compose con l’opzione `--wait`.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Completare l’installazione nel browser

1. Sul server esegui `docker compose exec lectivane cat /config/setup-code`. Mantieni segreto il codice. Se hai impostato `SETUP_TOKEN`, usa quel valore.
2. Apri [Lectivane](http://localhost:8792/) sul computer che ospita Docker. Da un altro dispositivo usa l’indirizzo HTTPS che hai configurato. Dalla versione 1.8, la procedura guidata accetta anche l’IP privato e la porta HTTP pubblicata su una rete fidata con `COOKIE_SECURE=false`. HTTP invia il codice e le password in chiaro. Usa HTTPS sulle reti condivise.
3. Lascia selezionato **SQLite** per usare il database integrato. Per **PostgreSQL 16+**, inserisci host, porta, nome del database vuoto, utente e password. Su una rete privata affidabile, la nuova procedura guidata si collega al database locale senza cifratura per impostazione predefinita. Seleziona **Richiedi TLS anche per le connessioni locali** per verificare il certificato. TLS resta obbligatorio per i server remoti.
4. Inserisci il codice, premi **Verifica e continua** e usa di nuovo il codice per creare il primo account.

<p align="center">
  <a href="https://lectivane.org/it/documentation.html#installer"><img src="docs/github/installation-it.png" width="430" alt="Installazione di Lectivane con SQLite selezionato e PostgreSQL disponibile"></a><br>
  <a href="https://lectivane.org/it/documentation.html#installer"><strong>Apri la guida illustrata all’installazione</strong></a>
</p>

> Hai già installato Lectivane? Conserva i volumi e il database. Aggiungi `/config` prima di aggiornare dalla versione 1.6. La procedura guidata appare solo sulle nuove installazioni e non converte i database esistenti.

### Altri metodi di installazione

<details>
<summary>Installazione automatica e PostgreSQL esterno</summary>

Per saltare la procedura guidata, imposta `LECTIVANE_DATABASE_ENGINE=sqlite` o fornisci un URL di connessione a PostgreSQL. Consulta la [guida ai database e agli aggiornamenti](docs/postgresql.md).

Prepara un database vuoto e un utente dedicato sul server PostgreSQL. Salva l’URL completo in `/srv/lectivane/secrets/db-url` e consenti all’UID 1000 di leggere il file.

**Compose** · Dopo il comando `curl` riportato sopra, crea `compose.override.yaml` accanto a `compose.yaml` prima del primo avvio.

```yaml
services:
  lectivane:
    environment:
      LECTIVANE_DATABASE_URL_FILE: /run/secrets/lectivane-db
    volumes:
      - /srv/lectivane/secrets/db-url:/run/secrets/lectivane-db:ro
```

**Docker senza Compose** · Aggiungi queste due opzioni prima del nome dell’immagine nel comando `docker run`.

```text
--env LECTIVANE_DATABASE_URL_FILE=/run/secrets/lectivane-db
--mount type=bind,src=/srv/lectivane/secrets/db-url,dst=/run/secrets/lectivane-db,readonly
```

Se la piattaforma gestisce già i segreti, `LECTIVANE_DATABASE_URL` accetta direttamente l’URL completo.

</details>

<details>
<summary>Docker senza Compose</summary>

Usa `docker pull ghcr.io/lectivane/lectivane:latest` per scaricare l’immagine stabile corrente. L’esempio seguente usa una versione specifica. Per la procedura guidata, leggi il codice con `docker exec lectivane cat /config/setup-code`.

In un terminale POSIX, conserva `.env` e i tre volumi con nome. Se usi un client di download separato, aggiungi `--mount type=bind,src=/srv/libri/completati,dst=/incoming,readonly` prima del nome dell’immagine, adattando il percorso sul computer host.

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
<summary>Installazione offline da GitHub</summary>

Scarica i sei file della stessa [versione](https://github.com/Lectivane/lectivane/releases/tag/v1.9.0-go.1) in una nuova cartella. Dopo aver verificato le somme di controllo, rinomina `compose.ghcr.yaml` in `compose.yaml` e segui i passaggi nel browser indicati sopra.

1. `sha256sum --check SHA256SUMS`
2. `docker load -i lectivane-1.9.0-go.1-linux-amd64.tar.gz`
3. `docker compose up -d --pull never --wait`

</details>

<details>
<summary>Compilazione dai sorgenti</summary>

Con Git e Docker Compose puoi creare [l’immagine](Dockerfile) sul tuo computer.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

</details>

### Il tuo primo libro come proprietario

L’interfaccia si apre in francese. Puoi cambiare lingua nel profilo.

**Nuova installazione.** Crea il primo account nel browser. Diventa subito proprietario del server, sia con SQLite sia con PostgreSQL. Lascia vuota la variabile `LECTIVANE_OWNER`.

Aggiungi un EPUB senza DRM che puoi condividere, controlla i dati e conferma la scheda. Apri il libro per provare il lettore.

**Server esistente senza proprietario.** Per designarne uno, aggiungi `LECTIVANE_OWNER=Camille` alle variabili di ambiente del servizio usando il nome utente esatto di un amministratore locale attivo. Ricrea il contenitore con i volumi attuali. Gli altri amministratori diventano amministratori delegati e devono accedere di nuovo.

Se la pagina non si carica, controlla lo [stato del server](http://localhost:8792/health). Per impostazione predefinita la porta è accessibile solo dal computer che ospita il servizio.

<details>
<summary><strong>Configurare un NAS o condividere il server</strong></summary>

Il file `.env` contiene le impostazioni del server. Per una nuova installazione con Compose, consulta [.env.example](.env.example). Questo esempio mantiene l’accesso locale e seleziona l’italiano.

```dotenv
BIND_ADDRESS=127.0.0.1
LECTIVANE_NATIVE_PORT=8792
LECTIVANE_DEFAULT_LANGUAGE=it
TZ=Europe/Rome
LECTIVANE_COVER_CACHE_MAX_MB=256
```

- **Rete locale.** Crea il primo account in locale o tramite HTTPS. La procedura guidata genera il codice. Per un’installazione diretta senza procedura guidata né account preconfigurato, imposta un `SETUP_TOKEN` privato prima di consentire l’accesso dalla rete. Imposta `BIND_ADDRESS` sull’indirizzo locale del server.
- **HTTPS.** Se usi un proxy inverso HTTPS, imposta `LECTIVANE_PUBLIC_URL` sull’indirizzo HTTPS esterno senza percorso e `COOKIE_SECURE=true`.
- **Modalità comunitaria.** Il ruolo di proprietario resta associato all’account. Per impostazione predefinita il proprietario gestisce i download esterni e può autorizzare altri account a caricare determinati formati.

Dopo aver modificato `.env`, ricrea il contenitore come indicato sopra. Mantieni il file riservato. Le impostazioni di rete e dei volumi riguardano Compose. Con `docker run`, modifica direttamente le opzioni della porta e dei volumi.

</details>

## Variabili Docker

Compose legge `.env` accanto a `compose.yaml` sull’host. Un trattino indica un valore vuoto. Proteggi i segreti. Con `docker run` imposta direttamente porte e volumi.

| Variable | Valore predefinito | Utilizzo |
| --- | --- | --- |
| `BIND_ADDRESS` | `127.0.0.1` | Indirizzo host. `0.0.0.0` ascolta su tutte le interfacce IPv4. |
| `LECTIVANE_NATIVE_PORT` | `8792` | Porta pubblicata sull’host. |
| `LECTIVANE_DATABASE_ENGINE` | — | Vuoto apre la configurazione iniziale. `sqlite` avvia direttamente. `postgresql` richiede una connessione. |
| `LECTIVANE_DATABASE_URL` | — | URL completo PostgreSQL 16+. Basta per scegliere PostgreSQL. Visibile agli amministratori Docker. |
| `LECTIVANE_DATABASE_URL_FILE` | — | File con l’URL montato in sola lettura nel contenitore. Lascia vuoto l’URL diretto. |
| `SETUP_TOKEN` | — | Facoltativo con la procedura guidata. Se omesso, leggi `/config/setup-code`. |
| `LECTIVANE_OWNER` | — | Facoltativa. Designa un amministratore locale su un server senza proprietario o preconfigura il proprietario con un file di password. |
| `LECTIVANE_OWNER_PASSWORD_FILE` | — | File montato con password iniziale del proprietario. Richiede un database vuoto e `LECTIVANE_OWNER`. |
| `TZ` | `Europe/Paris` | Fuso orario IANA per le attività. |
| `LECTIVANE_DEFAULT_LANGUAGE` | `fr` | Lingua iniziale dell’interfaccia. `fr` `en` `es` `it` `pt` |
| `LECTIVANE_PUBLIC_URL` | — | URL HTTPS per link e Kobo, senza percorso. |
| `COOKIE_SECURE` | `false` | Usa `true` dietro un proxy HTTPS. |
| `LECTIVANE_LOG_LEVEL` | `info` | Log del server. Scegli `debug`, `info`, `warn`, `error` oppure `off`. |
| `LECTIVANE_LOG_FILE` | `false` | Con `true` e una cartella privata montata su `/logs`, salva i log JSON in un massimo di tre file da 10 MiB. |
| `LECTIVANE_COLOR` | `auto` | Colori del titolo nel terminale. Scegli `auto`, `always` oppure `never`. |

<details>
<summary><strong>Archiviazione e importazione</strong></summary>

Il file Compose ufficiale prepara i volumi con nome. Per montare una cartella dell’host, usa il suo percorso assoluto e mantieni il percorso del contenitore indicato nella tabella. Monta i download completati in sola lettura.

**Cartella privata su Linux e Unraid.** Nel terminale dell’host, come `root`, esegui `cd /mnt/user/appdata/lectivane` per entrare nella cartella che contiene `config/`. Adatta il percorso e verifica che `config/` sia una cartella dedicata a Lectivane senza collegamenti simbolici.

```bash
chown 1000:1000 config/
chmod 700 config/
```

Verifica con `stat -c '%u:%g %a %n' config/` che il risultato sia `1000:1000 700 config/`. Mantieni privata la cartella `/data` e conserva i permessi di condivisione di `/downloads`. `1000:1000` deve poter scrivere in entrambe le cartelle.

| Compose | Valore predefinito | Nel contenitore | Docker |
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
<summary><strong>Trasferimenti, posta, cache e rete</strong></summary>

| Variable | Valore predefinito | Utilizzo |
| --- | --- | --- |
| `LECTIVANE_SYNC_MINUTES` | `60` | Intervallo iniziale in minuti. 0 per il modo manuale o 5–10080. |
| `LECTIVANE_PARALLEL_DOWNLOADS` | `2` | Trasferimenti simultanei, 1–8. |
| `LECTIVANE_COVER_CACHE_MAX_MB` | `256` | Cache delle copertine, 1–8192 MiB. |
| `LECTIVANE_MAIL_MAX_MB` | `20` | Limite iniziale allegati SMTP, 1–100 MiB. |
| `MAX_FILE_MB` | `4096` | Limite per file in MiB. |
| `WEB_HOSTS` | — | Host web privati consentiti, separati da virgole. |
| `USER_AGENT` | `Lectivane/1.0` | Identificativo del client HTTP. |
| `PROXY_AUTH_SECRET` | — | Solo proxy fidato. Minimo 32 byte. |
| `LECTIVANE_SOURCE_URL` | `ZIP` | Archivio esatto dei sorgenti nella pagina della licenza. Vuoto nelle build locali. |

</details>

<details>
<summary><strong>Servizio facoltativo · <code>--profile assistant</code></strong></summary>

| Variable | Valore predefinito | Utilizzo |
| --- | --- | --- |
| `LECTIVANE_MCP_TOKEN` | — | Token Lectivane per le proposte. |
| `LECTIVANE_AI_URL` | — | URL completo del servizio di chat. |
| `LECTIVANE_AI_MODEL` | — | Nome del modello. |
| `LECTIVANE_AI_KEY` | — | Chiave API facoltativa del modello, separata dal token MCP. |

</details>

<details>
<summary><strong>Variabili avanzate da passare esplicitamente al contenitore</strong></summary>

| Variable | Valore predefinito | Utilizzo |
| --- | --- | --- |
| `HOST` | `0.0.0.0` | Indirizzo di ascolto interno. |
| `PORT` | `8792` | Porta HTTP interna. |
| `LECTIVANE_MANAGER_8_INCOMING_DIR` | — | Esempio per il gestore 8. Sostituisci l’ID e aggiungi un volume separato in sola lettura. |
| `LECTIVANE_MCP_URL` | `http://127.0.0.1:8792/mcp` | Indirizzo MCP del relay. |
| `FFMPEG` | `ffmpeg` | Eseguibile FFmpeg. |
| `LECTIVANE_OFFLINE` | — | `1` per test isolati. La rete resta accessibile. |

</details>

## Applicazioni compatibili

Lectivane può ospitare i tuoi file in autonomia. Se colleghi un’altra biblioteca, usa un account dedicato. La tabella mostra le funzioni disponibili dopo la configurazione.

| Applicazione | Accesso al catalogo | Accesso e importazione dei lettori | Copia da Lectivane |
| --- | --- | --- | --- |
| **Lectivane** | Chiave di condivisione | No | No |
| **Calibre** | Server dei contenuti via OPDS | No | No |
| **Calibre-Web** | OPDS | Sì | Caricamento web / cartella di Calibre-Web Automated |
| **Kavita** | Chiave di autenticazione | Sì | Cartella condivisa |
| **Komga** | Chiave API | Sì | Cartella condivisa |
| **Grimmory** | OPDS | Sì | API / Bookdrop |
| **BookOrbit** | OPDS | Sì | Chiave API / Library Dock |
| **Jellyfin** | Biblioteca di libri | Sì | Cartella condivisa |
| **Audiobookshelf** | Chiave API | Sì | Cartella audio condivisa |
| **OPDS 1.2** | Feed di acquisizione | No | No |

**Collegare due server Lectivane.** Sul server di origine apri **Connessioni → Biblioteche** e crea una chiave per il server di destinazione. Su quest’ultimo aggiungi una biblioteca Lectivane con l’indirizzo di origine e la chiave. La chiave condivide tutte le schede locali idonee, comprese le aggiunte future. Entrambi i server devono autorizzare il download dei file. I cataloghi collegati e gli account restano privati. La revoca della chiave blocca gli accessi futuri e conserva le copie già ricevute.

La visibilità di una scheda non garantisce l’accesso al file. Valgono le regole di condivisione e i permessi del lettore. Per copiare un libro da Lectivane occorre una destinazione attiva e autorizzata. Entrambe le applicazioni devono poter accedere alla cartella condivisa.

- **Accesso** con un account locale, OIDC o Plex. La verifica in due passaggi supporta codici TOTP e passkey. Ogni amministratore seleziona prima i propri lettori Plex. I lettori si autenticano su Plex e tornano a Lectivane senza scegliere un server. Plex non condivide contenuti multimediali.
- **Gestione dei lettori** · Ogni account indica la propria origine. Combina la ricerca per nome con il filtro per server per trovare i lettori di una biblioteca.
- **Notifiche** · I lettori scelgono quali aggiornamenti sulle richieste ricevere via e-mail. Ogni amministratore può configurare il proprio webhook. Il proprietario gestisce il servizio SMTP condiviso. Le richieste restano in attesa di approvazione anche dopo aver contrassegnato le notifiche come lette.
- **Metadati** · Puoi completare le schede con Apple Books, Google Books, Open Library o la BnF.

## Leggi al tuo ritmo

Apri un EPUB senza DRM, un file TXT, un PDF non protetto o un archivio CBZ. Scegli tra scorrimento continuo, pagina singola e pagina doppia. Con lo scaffale personale attivo, ritrovi i progressi e le note sul tuo account.

![Il lettore con tema carta e impostazioni per caratteri, margini e impaginazione](docs/github/lecture-it.jpg)

**Audiolibri** · Cerca i titoli nel catalogo e scarica i file autorizzati per ascoltarli con la tua app preferita. Per i titoli Audiobookshelf con più tracce, apri il server di origine.

**Kobo** · La sincronizzazione sperimentale trasferisce gli EPUB selezionati. Puoi anche sincronizzare i progressi in entrambe le direzioni. L’eReader deve poter raggiungere il server tramite HTTPS.

## Manutenzione del server

| Volume Docker | Percorso | Contenuto |
| --- | --- | --- |
| `config` | `/config` | Configurazione privata associata ai dati |
| `data` | `/data` | Database SQLite predefinito, dati locali e cache delle copertine |
| `downloads` | `/downloads` | Libri locali e download |
| `incoming` | `/incoming` | Download esterni completati, in sola lettura |

Su un NAS nuovo, `DATA_VOLUME` e `DOWNLOADS_VOLUME` accettano percorsi assoluti del computer host. L’account `1000:1000` deve poter scrivere nelle cartelle. La modifica del percorso non sposta i file.

| Attività | Comando |
| --- | --- |
| Visualizzare i registri recenti | `docker compose logs --tail=80 lectivane` |
| Verificare il server | `docker compose exec -T lectivane lectivane -health` |
| Arrestare il servizio | `docker compose stop` |
| Riavviare il servizio arrestato | `docker compose start --wait` |

**Aggiornare un’installazione con un’immagine precompilata**

Prima di aggiornare, esegui il backup dei dati, di `.env` e di `compose.yaml`. Il comando `docker compose pull` usa la versione indicata nel file locale. Esegui il comando `curl` riportato sopra con `-o compose.new.yaml`, confronta i due file e integra le modifiche in `compose.yaml` mantenendo le tue impostazioni e i tuoi volumi. Poi esegui `docker compose config --quiet`, `docker compose pull` e `docker compose up -d --wait`.

Con `docker run`, usa il nuovo tag dell’immagine e conserva gli stessi volumi. Se torni alla versione precedente, ripristina anche il backup dei dati corrispondente.

### Aggiornare da Git

Arresta Lectivane con `docker compose stop`. Esegui il backup di `config`, `data`, `downloads`, del file `.env` se presente e delle cartelle personalizzate. Conserva i volumi quando sostituisci il contenitore. Dopo aver verificato il backup, esegui questi comandi dalla radice del repository.

```sh
git pull --ff-only
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

## Partecipa al progetto

[Guida per contribuire](CONTRIBUTING.md) · [Segnala un problema](https://github.com/Lectivane/lectivane/issues) · [Segnala una vulnerabilità in privato](SECURITY.md)

Il software è distribuito con licenza [GNU AGPL solo versione 3](LICENSE). I testi originali della documentazione sono disponibili con licenza [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). Consulta i [riconoscimenti a terzi](THIRD_PARTY_NOTICES.md) e le [condizioni per il marchio e le illustrazioni](TRADEMARKS.md). La licenza del software non copre i tuoi libri.

<p align="center">
  <a href="README.md">English</a> · <a href="README.fr.md">Français</a> · <a href="README.es.md">Español</a> · <strong>Italiano</strong> · <a href="README.pt.md">Português</a>
</p>
