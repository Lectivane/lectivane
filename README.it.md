<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Tutti i tuoi libri sul tuo server.</strong><br>
  Crea una biblioteca con i tuoi file o riunisci più collezioni. Chi gestisce ogni biblioteca decide cosa condividere.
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
  <a href="#scaricare-un-libro">Download</a> ·
  <a href="#installazione-con-docker">Installazione</a> ·
  <a href="#variabili-docker">Variabili Docker</a> ·
  <a href="#applicazioni-compatibili">Compatibilità</a> ·
  <a href="#leggi-al-tuo-ritmo">Lettura</a> ·
  <a href="#manutenzione-del-server">Manutenzione</a> ·
  <a href="https://lectivane.org/it/documentation.html">Guida illustrata</a>
</p>

![La pagina Scopri con Orgoglio e pregiudizio, libri e audiolibri](docs/github/decouvrir-it.jpg)

**[Novità della versione 1.7.0-go.1](RELEASE.md)** · Scegli SQLite o PostgreSQL prima di creare la biblioteca. Docker richiede il volume privato `/config`.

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

[![Dieci fonti facoltative alimentano il catalogo di Lectivane. Sette destinazioni possono ricevere copie. Le frecce tratteggiate indicano la sincronizzazione del catalogo e quelle arancioni il trasferimento dei file. Per una nuova installazione scegli SQLite, il database predefinito, oppure un server PostgreSQL 16+ esterno. Entrambe le opzioni usano /data e /downloads.](docs/github/architecture-it.svg)](docs/github/architecture-it.svg)

## Scaricare un libro

Se il libro è già condiviso, apri la scheda, scegli la copia e seleziona **Scarica**. Se manca l’edizione che cerchi, invia una richiesta. Il responsabile può cercare il file partendo dai dati della scheda.

| Origine | Come ottenere il libro |
| --- | --- |
| Biblioteca collegata | Scarica direttamente il file se la biblioteca e il tuo account lo consentono. |
| Download diretto dal web | Lectivane recupera i file dai link autorizzati, ad esempio gli EPUB del Progetto Gutenberg. |
| BitTorrent | Interroga i tuoi indicizzatori con **Prowlarr** o **Jackett**, controlla l’edizione e invia il torrent a **qBittorrent** o **Transmission**. |
| Usenet | Cerca il libro con Prowlarr o Newznab e invia il file NZB a **SABnzbd**. |

In modalità comunitaria il proprietario gestisce per impostazione predefinita le richieste esterne. In modalità avanzata, un amministratore può usare i propri servizi dopo l’approvazione. I lettori possono seguire le richieste senza vedere gli indicizzatori privati o le credenziali.

**Trovare l’edizione giusta.** Lectivane classifica separatamente libri, audiolibri, manga e fumetti. La ricerca di un audiolibro dà la precedenza ai file audio. Per manga e fumetti, un file indicato come EPUB 3 ha la priorità rispetto a un CBZ o CBR equivalente. I torrent duplicati vengono raggruppati. In caso di dubbi sul volume o sul formato è necessaria una verifica manuale.

**Usi un client di download separato?** In `INCOMING_VOLUME` indica il percorso della cartella dei download completati sul computer che ospita Docker. Compose la monta in sola lettura in `/incoming`. Scarica e condividi solo contenuti autorizzati.

Ogni biblioteca decide quali file condividere. Il proprietario e gli amministratori possono simulare i permessi per categoria, salvare un profilo di importazione e modificare più lettori insieme. Le richieste torrent richiedono approvazione per impostazione predefinita. Con il consenso del proprietario, il responsabile può autorizzare un singolo lettore ad avviare il download se esiste una sola corrispondenza affidabile.

## Installazione con Docker

Scegli **un solo metodo** in una nuova cartella. L’immagine Linux AMD64 include il server Go, l’interfaccia web e SQLite. Puoi cominciare con i tuoi libri. I client di download sono facoltativi.

SQLite è la scelta predefinita. Per una nuova installazione puoi usare [un database PostgreSQL esterno](docs/postgresql.md). I dati SQLite esistenti non vengono convertiti automaticamente. Salva il database esterno insieme ai volumi.

<details>
<summary>PostgreSQL 16+ esterno con Docker o Compose</summary>

Prepara un database vuoto e un utente dedicato sul server PostgreSQL. Salva l’URL completo in `/srv/lectivane/secrets/db-url` e consenti all’UID 1000 di leggere il file.

**Compose** · Dopo il comando `curl` riportato sotto, crea `compose.override.yaml` accanto a `compose.yaml` prima del primo avvio.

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

Se la piattaforma gestisce già i segreti, `LECTIVANE_DATABASE_URL` accetta direttamente l’URL completo. Senza URL, una nuova installazione apre la procedura guidata.

</details>

### Installare da GitHub

Scarica i sei file della stessa [versione](https://github.com/Lectivane/lectivane/releases/tag/v1.7.0-go.1) in una nuova cartella. Puoi avviare Lectivane dall’archivio anche prima che l’immagine sia disponibile su GHCR.

1. `sha256sum --check SHA256SUMS`
2. `docker load -i lectivane-1.7.0-go.1-linux-amd64.tar.gz`
3. `docker compose -f compose.ghcr.yaml up -d --pull never --wait`

> Usa i comandi di download seguenti solo se la versione corrispondente è disponibile su GHCR. Il tag `latest` può ancora indicare la versione precedente.
> `docker pull ghcr.io/lectivane/lectivane:latest`

### Compose con l’immagine precompilata

Il link seguente scarica sempre il file Compose dell’[ultima versione stabile](https://github.com/Lectivane/lectivane/releases/latest). Il file indica la versione esatta dell’immagine. Serve Docker Compose con l’opzione `--wait`.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Docker senza Compose

In un terminale POSIX, conserva `.env` e i tre volumi con nome. Se usi un client di download separato, aggiungi `--mount type=bind,src=/srv/libri/completati,dst=/incoming,readonly` prima del nome dell’immagine, adattando il percorso sul computer host.

```sh
touch .env
docker pull ghcr.io/lectivane/lectivane:1.7.0-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_config:/config -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.7.0-go.1
docker ps --filter name=lectivane
```

### Compilazione dai sorgenti

Con Git e Docker Compose puoi creare [l’immagine](Dockerfile) sul tuo computer.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

### Primo accesso

Per una nuova biblioteca, leggi il codice di installazione sul server e conservalo per il primo account.

- Compose · `docker compose exec lectivane cat /config/setup-code`
- Docker · `docker exec lectivane cat /config/setup-code`

1. Apri [Lectivane](http://localhost:8792/) sul computer che ospita il servizio e crea il primo amministratore locale. L’interfaccia si avvia in francese. Puoi cambiare la lingua nel tuo profilo.
2. **Dopo aver creato l’account**, aggiungi `LECTIVANE_OWNER=Camille` a `.env` e sostituisci `Camille` con il nome utente esatto dell’amministratore. Il proprietario potrà così caricare libri.
3. Con Compose, esegui `docker compose up -d --wait`. Con `docker run`, arresta e rimuovi solo il contenitore con `docker stop lectivane && docker rm lectivane`. Ripeti `docker run` con gli stessi volumi. Accedi di nuovo.
4. Aggiungi un EPUB senza DRM che puoi condividere, controlla i dati e conferma la scheda. Apri il libro per provare il lettore.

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

- **Rete locale.** Crea prima l’amministratore in locale. Se la configurazione iniziale richiede l’accesso remoto, imposta un `SETUP_TOKEN` univoco e riservato prima dell’avvio. Per consentire l’accesso dalla rete locale, assegna a `BIND_ADDRESS` l’indirizzo IP locale del server.
- **HTTPS.** Se usi un proxy inverso HTTPS, imposta `LECTIVANE_PUBLIC_URL` sull’indirizzo HTTPS esterno senza percorso e `COOKIE_SECURE=true`.
- **Modalità comunitaria.** Il ruolo di proprietario resta associato all’account. Per impostazione predefinita il proprietario gestisce i download esterni e può autorizzare altri account a caricare determinati formati.

Dopo aver modificato `.env`, ricrea il contenitore come indicato sopra. Mantieni il file riservato. Le impostazioni di rete e dei volumi riguardano Compose. Con `docker run`, modifica direttamente le opzioni della porta e dei volumi.

</details>

## Variabili Docker

Compose legge `.env` accanto a `compose.yaml` sull’host. Un trattino indica un valore vuoto. Proteggi i segreti. Con `docker run` imposta direttamente porte e volumi.

**Prima installazione** · Compose crea il volume privato `/config`. Conservalo insieme a `/data`. Al primo avvio senza configurazione del database, apri Lectivane tramite HTTPS o localhost, scegli SQLite o PostgreSQL e inserisci `SETUP_TOKEN`. Se è vuoto, esegui `docker compose exec lectivane cat /config/setup-code`. Conserva il codice per il primo account. Con `docker run` leggilo tramite `docker exec lectivane cat /config/setup-code`.

| Variable | Valore predefinito | Utilizzo |
| --- | --- | --- |
| `BIND_ADDRESS` | `127.0.0.1` | Indirizzo host. `0.0.0.0` ascolta su tutte le interfacce IPv4. |
| `LECTIVANE_NATIVE_PORT` | `8792` | Porta pubblicata sull’host. |
| `LECTIVANE_DATABASE_ENGINE` | — | Vuoto apre la configurazione iniziale. `sqlite` avvia direttamente. `postgresql` richiede una connessione. |
| `LECTIVANE_DATABASE_URL` | — | URL completo PostgreSQL 16+. Basta per scegliere PostgreSQL. Visibile agli amministratori Docker. |
| `LECTIVANE_DATABASE_URL_FILE` | — | File con l’URL montato in sola lettura nel contenitore. Lascia vuoto l’URL diretto. |
| `SETUP_TOKEN` | — | Codice privato iniziale. Impostalo prima di esporre il servizio. |
| `LECTIVANE_OWNER` | — | Amministratore locale proprietario della comunità. La scelta persiste. |
| `LECTIVANE_OWNER_PASSWORD_FILE` | — | File montato con password iniziale del proprietario. Richiede un database vuoto e `LECTIVANE_OWNER`. |
| `TZ` | `Europe/Paris` | Fuso orario IANA per le attività. |
| `LECTIVANE_DEFAULT_LANGUAGE` | `fr` | Lingua iniziale dell’interfaccia. `fr` `en` `es` `it` `pt` |
| `LECTIVANE_PUBLIC_URL` | — | URL HTTPS per link e Kobo, senza percorso. |
| `COOKIE_SECURE` | `false` | Usa `true` dietro un proxy HTTPS. |

<details>
<summary><strong>Archiviazione e importazione</strong></summary>

Indica un volume o un percorso assoluto sull’host. Il percorso interno è fisso. Per `/config` crea una cartella vuota con UID 1000 e permessi 0700. Monta i download completati in sola lettura.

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
