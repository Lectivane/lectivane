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
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="compose.yaml"><img src="docs/github/docker.svg" height="24" alt="Docker Compose"></a>
  <a href="lectivane-native/internal/core/migrations"><img src="docs/github/sqlite.svg" height="24" alt="SQLite"></a>
</p>

<p align="center">
  <a href="#avvio-rapido">Avvio rapido</a> ·
  <a href="https://lectivane.org/it/documentation.html">Guida illustrata</a> ·
  <a href="#biblioteche-collegate">Biblioteche collegate</a> ·
  <a href="CONTRIBUTING.md">Contribuisci</a>
</p>

![La pagina Scopri con Orgoglio e pregiudizio, libri e audiolibri](docs/github/decouvrir-it.jpg)

## Una ricerca in tutte le tue biblioteche

Tieni i romanzi in Calibre, un amico condivide i manga da Kavita e i tuoi fumetti sono in una cartella. Carica i fumetti in Lectivane e collega le due biblioteche. Con una sola ricerca puoi confrontare le copie disponibili e scegliere l’edizione che preferisci. Ogni responsabile mantiene il controllo dei propri file e permessi.

| Per chi legge | Per chi gestisce una biblioteca |
| --- | --- |
| Trova libri, audiolibri, manga e fumetti per titolo, autore o ISBN. | Carica più file, controlla i duplicati e verifica le schede prima della pubblicazione. |
| Leggi nel browser, aggiungi un segnalibro e riprendi da un altro dispositivo. | Decidi chi può vedere le schede, richiedere una copia o scaricarla direttamente. |
| Richiedi un’edizione mancante e segui lo stato della richiesta. | Gestisci le richieste e scegli quali libri copiare nella biblioteca collegata. |

## Leggi al tuo ritmo

Apri un EPUB senza DRM, un file TXT, un PDF non protetto o un archivio CBZ. Scegli tra scorrimento continuo, pagina singola e pagina doppia. Con lo scaffale personale attivo, ritrovi i progressi e le note sul tuo account.

![Il lettore con tema carta e impostazioni per caratteri, margini e impaginazione](site/captures/it/lecture.jpg)

**Audiolibri** · Cerca i titoli nel catalogo e scarica i file autorizzati per ascoltarli con la tua app preferita. Per i titoli Audiobookshelf con più tracce, apri il server di origine.

**Kobo** · La sincronizzazione sperimentale trasferisce gli EPUB selezionati. Puoi anche sincronizzare i progressi in entrambe le direzioni. L’eReader deve poter raggiungere il server tramite HTTPS.

## Avvio rapido

Installa Git e Docker Compose ed esegui questi comandi sul tuo computer.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build
```

Apri [localhost:8792](http://localhost:8792/) e crea il primo account amministratore. L’interfaccia si avvia in francese. Scegli l’italiano nel tuo profilo. Carica un libro che puoi condividere, controlla la scheda e aprilo nel lettore.

La porta è accessibile inizialmente solo dal computer locale. Consulta [la configurazione](.env.example) prima di aprire l’accesso alla rete. Configura HTTPS e salva una copia dei dati e dei download prima di aggiornare. La piattaforma di riferimento è Linux AMD64.

## Biblioteche collegate

Lectivane funziona anche in autonomia. Puoi collegare altri server quando vuoi.

| Collezione | Servizi compatibili |
| --- | --- |
| Libri e fumetti | Calibre, Calibre-Web, Kavita, Komga, Grimmory, BookOrbit |
| Audio e multimedia | Audiobookshelf, Jellyfin |
| Cataloghi | Feed di acquisizione OPDS 1.2 |

Le funzioni variano in base al connettore e all’account. Una scheda visibile non garantisce l’accesso al file. Per copiare libri in un’altra biblioteca servono una destinazione configurata e i relativi permessi. In modalità comunità, il proprietario gestisce i download esterni per impostazione predefinita.

## Partecipa al progetto

[Guida per contribuire](CONTRIBUTING.md) · [Segnala un problema](https://github.com/Lectivane/lectivane/issues) · [Segnala una vulnerabilità in privato](SECURITY.md)

Il software è distribuito con licenza [GNU AGPL solo versione 3](LICENSE). I testi originali della documentazione sono disponibili con licenza [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). Consulta i [riconoscimenti a terzi](THIRD_PARTY_NOTICES.md) e le [condizioni per il marchio e le illustrazioni](TRADEMARKS.md). La licenza del software non copre i tuoi libri.

<p align="center">
  <a href="README.md">English</a> · <a href="README.fr.md">Français</a> · <a href="README.es.md">Español</a> · <strong>Italiano</strong> · <a href="README.pt.md">Português</a>
</p>
