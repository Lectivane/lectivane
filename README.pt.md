<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Encontre e transfira livros em EPUB no seu próprio servidor.</strong><br>
  Reúna as suas bibliotecas e aumente a sua coleção com torrents, Usenet ou ligações diretas.
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.fr.md">Français</a> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <strong>Português</strong>
</p>

<p align="center">
  <a href="https://github.com/Lectivane/lectivane/releases/latest"><img src="https://img.shields.io/github/v/release/Lectivane/lectivane?label=Release&amp;labelColor=28303a&amp;color=bd4319" height="24" alt="Última versão estável"></a>
  <a href="https://github.com/Lectivane/lectivane/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/Lectivane/lectivane/release.yml?branch=main&amp;label=Build&amp;labelColor=28303a" height="24" alt="Estado da compilação da versão"></a>
  <a href="https://github.com/Lectivane/lectivane/pkgs/container/lectivane"><img src="https://img.shields.io/badge/GHCR-public-255f96?labelColor=28303a" height="24" alt="Imagem Docker pública no GHCR"></a>
  <a href="https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml"><img src="docs/github/docker.svg" height="24" alt="Descarregar o ficheiro Docker Compose mais recente"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="https://lectivane.org/pt/documentation.html"><img src="https://img.shields.io/badge/Docs-Wiki-3867a0?labelColor=28303a" height="24" alt="Guia ilustrado em português"></a>
</p>

<p align="center">
  <a href="#da-pesquisa-à-transferência">Transferências</a> ·
  <a href="#instalação-com-docker">Instalação</a> ·
  <a href="#variáveis-docker">Variáveis Docker</a> ·
  <a href="#aplicações-compatíveis">Compatibilidade</a> ·
  <a href="#leia-ao-seu-ritmo">Leitura</a> ·
  <a href="#manutenção-do-servidor">Manutenção</a> ·
  <a href="https://lectivane.org/pt/documentation.html">Guia ilustrado</a>
</p>

<a name="transferir-um-livro"></a>

## Da pesquisa à transferência

Procura **O Conde de Monte Cristo em EPUB**? Abra a ficha do livro e escolha um exemplar disponível. Se não encontrar a edição que pretende, peça-a e acompanhe a transferência.

O Lectivane também aceita **banda desenhada e manga** (CBZ, CBR, PDF, EPUB 3) e **audiolivros** (M4B, MP3).

| Fonte | Onde pesquisar | Como obter o ficheiro |
| --- | --- | --- |
| **Torrent** | Prowlarr ou Jackett | Envie o torrent para o **qBittorrent** ou o **Transmission**. |
| **Usenet** | Prowlarr ou Newznab | Envie o ficheiro NZB para o **SABnzbd**. |
| **Ligação direta** | Projeto Gutenberg ou LibriVox | Transfira um EPUB ou um ZIP com os MP3 do audiolivro. |
| **Biblioteca** | Catálogo local ou ligado | Escolha um exemplar e selecione **Transferir**. |

Cada biblioteca decide que ficheiros partilha. **Por predefinição, os pedidos de torrent dos leitores precisam de aprovação.**

Para os seus próprios livros, o proprietário pode selecionar **Procurar o ficheiro** na ficha. **Escolher mais tarde** guarda o título em **Pedidos → Ficheiro por escolher** sem iniciar a transferência.

<details>
<summary>Escolha da edição, permissões e pasta de transferências</summary>

**Como escolher a edição certa?** O Lectivane ordena os resultados por categoria e agrupa os torrents duplicados. Para manga e banda desenhada, um ficheiro identificado como EPUB 3 tem prioridade sobre um CBZ ou CBR equivalente. Se houver dúvidas sobre o volume ou o formato, verifique o ficheiro antes de o escolher.

O proprietário também pode ativar o **Soulseek** através do slskd e o **Webshare.cz**. Os pacotes de **IRC/XDCC** são selecionados manualmente.

No modo comunitário, o proprietário trata dos pedidos externos por predefinição. No modo avançado, o administrador pode utilizar os seus próprios serviços após aprovação. Os leitores acompanham os pedidos sem ver os indexadores privados nem as credenciais.

**Quem pode iniciar uma transferência por torrent?** Com autorização do proprietário, o responsável pode permitir que determinados leitores iniciem transferências automáticas através dos serviços que configurou. É necessário que exista uma única correspondência fiável. O proprietário e os administradores podem simular permissões por categoria, guardar um perfil de importação e editar vários leitores de uma vez.

**Usa um cliente de transferências separado?** Indique em `INCOMING_VOLUME` o caminho da pasta de transferências concluídas no computador que aloja o Docker. O Compose monta a pasta em modo só de leitura em `/incoming`. Transfira e partilhe apenas conteúdos para os quais tem autorização.

</details>

![A página Descobrir com Orgulho e Preconceito, livros e audiolivros](docs/github/decouvrir-pt.jpg)

**[Novidades da versão 1.9.0-go.1](RELEASE.md)** · Deslize o dedo para virar a página, pré-visualize uma passagem sem perder o lugar e mantenha o zoom entre páginas de PDF e CBZ. [Ver o guia de instalação ilustrado](https://lectivane.org/pt/documentation.html#installer)

> **Docker** · Se já utiliza Docker, adicione `-v lectivane_config:/config` ou integre o novo ficheiro Compose antes de atualizar. Mantenha `/data` e `/downloads` inalterados.

## Uma pesquisa em todas as suas bibliotecas

Guarda os seus romances no Calibre, um amigo partilha mangas através do Kavita e tem uma pasta de banda desenhada. Adicione a banda desenhada ao Lectivane e ligue as duas bibliotecas. Uma única pesquisa permite comparar exemplares e escolher a edição que prefere. Cada responsável mantém o controlo dos seus ficheiros e permissões.

| Para quem lê | Para quem gere bibliotecas |
| --- | --- |
| Encontre livros, audiolivros, mangas e banda desenhada por título, autor ou ISBN. | Carregue vários ficheiros, verifique os duplicados e reveja as fichas antes de as publicar. |
| Leia no navegador, adicione um marcador e continue noutro dispositivo. | Escolha quem pode ver as fichas, pedir um exemplar ou transferi-lo diretamente. |
| Peça uma edição em falta e acompanhe o pedido. | Trate dos pedidos e escolha os livros a copiar para a sua biblioteca. |

## Como o Lectivane liga as suas bibliotecas

O Lectivane também funciona de forma autónoma. Ligue uma biblioteca para pesquisar no catálogo sem copiar todos os ficheiros. Por exemplo, ao importar um EPUB do Calibre-Web para o Kavita, o Lectivane verifica as permissões, o formato e a existência de duplicados. O original permanece no Calibre-Web.

[![Dez fontes opcionais alimentam o catálogo do Lectivane. Sete destinos podem receber cópias. As setas tracejadas indicam a sincronização do catálogo e as setas cor de laranja a transferência dos ficheiros. Numa instalação nova pode escolher o SQLite por predefinição ou um servidor PostgreSQL 16+ externo. Ambas as opções utilizam /config, /data e /downloads. Pode copiar um EPUB do Calibre-Web para o Kavita e manter o original. Para um torrent, o Prowlarr ou o Jackett encontra o ficheiro, o qBittorrent ou o Transmission transfere-o e o Lectivane verifica-o antes de o copiar para as bibliotecas escolhidas.](docs/github/architecture-pt.svg)](docs/github/architecture-pt.svg)

## Instalação com Docker

### Instalar a última versão estável no Linux AMD64

Execute estes comandos numa pasta vazia. **Não precisa de uma conta GitHub, de um ficheiro `.env` nem de uma base de dados externa.** O Compose transfere a imagem pública e cria o volume privado `/config` juntamente com `/data` e `/downloads`.

<details>
<summary>Pastas e portas num NAS ou Unraid</summary>

O ficheiro Compose oficial prepara os volumes com nome. Se montar pastas do NAS, utilize três caminhos distintos, persistentes e com acesso de escrita. O contentor usa `1000:1000`. Só `/config` exige o proprietário com UID 1000 e o modo `0700`. Mantenha `/data` privado e preserve o acesso das outras aplicações a `/downloads`.

Apenas para uma instalação nova. Abra o Bash no NAS como administrador e ajuste o caminho antes de criar três pastas privadas.

```bash
install -d -o 1000 -g 1000 -m 0700 /mnt/user/appdata/lectivane/{config,data,downloads}
```

Se o Lectivane pedir o volume privado /config, verifique os caminhos e as permissões. Adapte o nome do contentor e os caminhos à sua instalação.

```bash
docker inspect lectivane --format '{{range .Mounts}}{{println .Source "->" .Destination}}{{end}}'
stat -c '%u:%g %a %n' /mnt/user/appdata/lectivane/{config,data,downloads}
```

Faça primeiro uma cópia de segurança. Corrija apenas a pasta privada indicada se o caminho corresponder exatamente ao volume montado e não contiver ligações simbólicas. Evite alterações recursivas e o modo 777.

```bash
docker stop lectivane &&
chown 1000:1000 /mnt/user/appdata/lectivane/config &&
chmod 0700 /mnt/user/appdata/lectivane/config &&
docker start lectivane
```

**Porta já em utilização**

Verifique as portas do NAS à esquerda das setas. Nunca utilize as mesmas pastas para duas instâncias.

```bash
docker ps --format 'table {{.Names}}\t{{.Ports}}'
ss -ltnp | grep -E ':(8792|8793)[[:space:]]'
```

Se a porta 8793 estiver livre, utilize `LECTIVANE_NATIVE_PORT=8793` com o Compose oficial ou `LECTIVANE_PORT=8793` se o seu modelo Unraid ler esta variável. Para uma porta fixa, utilize `8793:8792`. Mantenha a porta interna 8792. Volte a implementar os serviços e ajuste o proxy HTTPS.

```bash
docker compose config --quiet &&
docker compose up -d --wait &&
docker compose port lectivane 8792
```

</details>

A ligação abaixo transfere sempre o ficheiro Compose da [versão estável mais recente](https://github.com/Lectivane/lectivane/releases/latest). O ficheiro indica a versão exata da imagem. Precisa do Docker Compose com a opção `--wait`.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Concluir a instalação no navegador

1. No servidor, execute `docker compose exec lectivane cat /config/setup-code`. Guarde o código em privado. Se definiu `SETUP_TOKEN`, utilize esse valor.
2. Abra o [Lectivane](http://localhost:8792/) no computador que aloja o Docker. Noutro dispositivo, utilize o endereço HTTPS que configurou. A partir da versão 1.8, o assistente aceita também o IP privado e a porta HTTP publicada numa rede de confiança com `COOKIE_SECURE=false`. O HTTP envia o código e as palavras-passe sem cifragem. Utilize HTTPS em redes partilhadas.
3. Mantenha **SQLite** selecionado para utilizar a base integrada. Para **PostgreSQL 16+**, indique o servidor, a porta, o nome da base vazia, o utilizador e a palavra-passe. Numa rede privada de confiança, o novo assistente liga-se à base de dados local sem cifragem por predefinição. Selecione **Exigir TLS também nas ligações locais** para verificar o certificado. As ligações remotas exigem sempre TLS.
4. Introduza o código, clique em **Verificar e continuar** e volte a usar o código para criar a primeira conta.

<p align="center">
  <a href="https://lectivane.org/pt/documentation.html#installer"><img src="docs/github/installation-pt.png" width="430" alt="Assistente do Lectivane com SQLite selecionado e PostgreSQL disponível"></a><br>
  <a href="https://lectivane.org/pt/documentation.html#installer"><strong>Ver o guia de instalação ilustrado</strong></a>
</p>

> Já instalou o Lectivane? Mantenha os volumes e a base de dados. Adicione `/config` antes de atualizar a partir da versão 1.6. O assistente abre apenas nas novas instalações e não converte as bases existentes.

### Outras formas de instalação

<details>
<summary>Instalação automática e PostgreSQL externo</summary>

Para ignorar o assistente, defina `LECTIVANE_DATABASE_ENGINE=sqlite` ou indique um URL de ligação ao PostgreSQL. Consulte o [guia de bases de dados e atualizações](docs/postgresql.md).

Prepare uma base de dados vazia e um utilizador dedicado no servidor PostgreSQL. Guarde o URL completo em `/srv/lectivane/secrets/db-url` e dê permissão de leitura ao UID 1000.

**Compose** · Depois de executar o comando `curl` acima, crie `compose.override.yaml` ao lado de `compose.yaml` antes do primeiro arranque.

```yaml
services:
  lectivane:
    environment:
      LECTIVANE_DATABASE_URL_FILE: /run/secrets/lectivane-db
    volumes:
      - /srv/lectivane/secrets/db-url:/run/secrets/lectivane-db:ro
```

**Docker sem Compose** · Adicione estas duas opções antes do nome da imagem no comando `docker run`.

```text
--env LECTIVANE_DATABASE_URL_FILE=/run/secrets/lectivane-db
--mount type=bind,src=/srv/lectivane/secrets/db-url,dst=/run/secrets/lectivane-db,readonly
```

Se a plataforma já gerir os segredos, `LECTIVANE_DATABASE_URL` aceita diretamente o URL completo.

</details>

<details>
<summary>Docker sem Compose</summary>

Utilize `docker pull ghcr.io/lectivane/lectivane:latest` para obter a imagem estável atual. O exemplo seguinte fixa uma versão específica. Para o assistente, consulte o código com `docker exec lectivane cat /config/setup-code`.

Num terminal POSIX, conserve `.env` e os três volumes com nome. Se utilizar um cliente de transferências separado, adicione `--mount type=bind,src=/srv/livros/concluidos,dst=/incoming,readonly` antes do nome da imagem e adapte o caminho no computador anfitrião.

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
<summary>Instalação offline a partir do GitHub</summary>

Transfira os seis ficheiros da mesma [versão](https://github.com/Lectivane/lectivane/releases/tag/v1.9.0-go.1) para uma pasta nova. Depois de verificar as somas de controlo, mude o nome de `compose.ghcr.yaml` para `compose.yaml` e siga os passos no navegador indicados acima.

1. `sha256sum --check SHA256SUMS`
2. `docker load -i lectivane-1.9.0-go.1-linux-amd64.tar.gz`
3. `docker compose up -d --pull never --wait`

</details>

<details>
<summary>Compilar a partir do código-fonte</summary>

Com o Git e o Docker Compose, pode criar a [imagem](Dockerfile) no seu computador.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

</details>

### O seu primeiro livro como proprietário

A interface abre em francês. Pode alterar o idioma no perfil.

**Nova instalação.** Crie a primeira conta no navegador. Torna-se imediatamente proprietária do servidor, tanto com SQLite como com PostgreSQL. Deixe `LECTIVANE_OWNER` em branco.

Adicione um EPUB sem DRM que possa partilhar, verifique os dados e confirme a ficha. Abra o livro para experimentar o leitor.

**Servidor existente sem proprietário.** Para designar um, adicione `LECTIVANE_OWNER=Camille` ao ambiente do serviço com o nome de utilizador exato de um administrador local ativo. Volte a criar o contentor com os volumes atuais. Os restantes administradores passam a administradores delegados e têm de iniciar sessão novamente.

Se a página não abrir, verifique o [estado do servidor](http://localhost:8792/health). Por predefinição, a porta só está acessível no computador que aloja o serviço.

<details>
<summary><strong>Configurar um NAS ou partilhar o servidor</strong></summary>

O ficheiro `.env` contém as definições do servidor. Para uma instalação nova com Compose, consulte [.env.example](.env.example). Este exemplo mantém o acesso local e seleciona o português.

```dotenv
BIND_ADDRESS=127.0.0.1
LECTIVANE_NATIVE_PORT=8792
LECTIVANE_DEFAULT_LANGUAGE=pt
TZ=Europe/Lisbon
LECTIVANE_COVER_CACHE_MAX_MB=256
```

- **Rede local.** Crie a primeira conta localmente ou por HTTPS. O assistente gera o código. Na instalação direta sem assistente nem conta pré-configurada, defina um `SETUP_TOKEN` privado antes de permitir o acesso pela rede. Defina `BIND_ADDRESS` com o endereço local do servidor.
- **HTTPS.** Se utilizar um proxy inverso HTTPS, indique em `LECTIVANE_PUBLIC_URL` o endereço HTTPS externo sem caminho e defina `COOKIE_SECURE=true`.
- **Modo comunitário.** A conta mantém o papel de proprietário. Por predefinição, o proprietário gere as transferências externas e pode autorizar outras contas a carregar determinados formatos.

Depois de editar `.env`, volte a criar o contentor como indicado acima. Mantenha o ficheiro privado. As definições de rede e de volumes aplicam-se ao Compose. Com `docker run`, altere diretamente as opções da porta e dos volumes.

</details>

## Variáveis Docker

O Compose lê o `.env` junto de `compose.yaml` no anfitrião. Um traço indica um valor vazio. Proteja os segredos. Com `docker run` indique diretamente as portas e os volumes.

| Variable | Predefinição | Utilização |
| --- | --- | --- |
| `BIND_ADDRESS` | `127.0.0.1` | Endereço do anfitrião. `0.0.0.0` escuta em todas as interfaces IPv4. |
| `LECTIVANE_NATIVE_PORT` | `8792` | Porta publicada no anfitrião. |
| `LECTIVANE_DATABASE_ENGINE` | — | Em branco abre o assistente na primeira instalação. `sqlite` inicia diretamente. `postgresql` requer uma ligação. |
| `LECTIVANE_DATABASE_URL` | — | URL completo do PostgreSQL 16+. Basta para selecionar PostgreSQL. Visível aos administradores Docker. |
| `LECTIVANE_DATABASE_URL_FILE` | — | Ficheiro com o URL montado apenas para leitura no contentor. Deixe o URL direto vazio. |
| `SETUP_TOKEN` | — | Opcional com o assistente. Se estiver vazio, consulte `/config/setup-code`. |
| `LECTIVANE_OWNER` | — | Opcional. Designa um administrador local num servidor sem proprietário ou pré-configura o proprietário com um ficheiro de palavra-passe. |
| `LECTIVANE_OWNER_PASSWORD_FILE` | — | Ficheiro montado com a palavra-passe inicial do proprietário. Requer base vazia e `LECTIVANE_OWNER`. |
| `TZ` | `Europe/Paris` | Fuso horário IANA das tarefas. |
| `LECTIVANE_DEFAULT_LANGUAGE` | `fr` | Idioma inicial da interface. `fr` `en` `es` `it` `pt` |
| `LECTIVANE_PUBLIC_URL` | — | URL HTTPS para ligações e Kobo, sem caminho. |
| `COOKIE_SECURE` | `false` | Use `true` atrás de um proxy HTTPS. |
| `LECTIVANE_LOG_LEVEL` | `info` | Registo do servidor. Escolha `debug`, `info`, `warn`, `error` ou `off`. |
| `LECTIVANE_LOG_FILE` | `false` | Com `true` e uma pasta privada montada em `/logs`, guarda registos JSON num máximo de três ficheiros de 10 MiB. |
| `LECTIVANE_COLOR` | `auto` | Cores do título no terminal. Escolha `auto`, `always` ou `never`. |

<details>
<summary><strong>Armazenamento e importação</strong></summary>

O ficheiro Compose oficial prepara os volumes com nome. Para montar uma pasta do anfitrião, use o respetivo caminho absoluto e mantenha o caminho do contentor indicado na tabela. Monte as transferências concluídas apenas para leitura.

**Pasta privada em Linux e Unraid.** No terminal do anfitrião, como `root`, execute `cd /mnt/user/appdata/lectivane` para entrar na pasta que contém `config/`. Adapte o caminho e confirme que `config/` é uma pasta reservada ao Lectivane sem ligações simbólicas.

```bash
chown 1000:1000 config/
chmod 700 config/
```

Execute `stat -c '%u:%g %a %n' config/` e confirme que o resultado é `1000:1000 700 config/`. Mantenha `/data` privado e preserve as permissões de partilha de `/downloads`. `1000:1000` deve poder escrever nas duas pastas.

| Compose | Predefinição | No contentor | Docker |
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
<summary><strong>Transferências, correio, cache e rede</strong></summary>

| Variable | Predefinição | Utilização |
| --- | --- | --- |
| `LECTIVANE_SYNC_MINUTES` | `60` | Intervalo inicial em minutos. 0 para modo manual ou 5–10080. |
| `LECTIVANE_PARALLEL_DOWNLOADS` | `2` | Transferências simultâneas, 1–8. |
| `LECTIVANE_COVER_CACHE_MAX_MB` | `256` | Cache de capas, 1–8192 MiB. |
| `LECTIVANE_MAIL_MAX_MB` | `20` | Limite inicial de anexos SMTP, 1–100 MiB. |
| `MAX_FILE_MB` | `4096` | Limite por ficheiro em MiB. |
| `WEB_HOSTS` | — | Servidores web privados permitidos, separados por vírgulas. |
| `USER_AGENT` | `Lectivane/1.0` | Identificador do cliente HTTP. |
| `PROXY_AUTH_SECRET` | — | Apenas proxy de confiança. Mínimo 32 bytes. |
| `LECTIVANE_SOURCE_URL` | `ZIP` | Arquivo exato do código na página de licença. Vazio em compilações locais. |

</details>

<details>
<summary><strong>Serviço opcional · <code>--profile assistant</code></strong></summary>

| Variable | Predefinição | Utilização |
| --- | --- | --- |
| `LECTIVANE_MCP_TOKEN` | — | Token Lectivane para propostas. |
| `LECTIVANE_AI_URL` | — | URL completo do serviço de conversação. |
| `LECTIVANE_AI_MODEL` | — | Nome do modelo. |
| `LECTIVANE_AI_KEY` | — | Chave API opcional do modelo, diferente do token MCP. |

</details>

<details>
<summary><strong>Variáveis avançadas a passar explicitamente ao contentor</strong></summary>

| Variable | Predefinição | Utilização |
| --- | --- | --- |
| `HOST` | `0.0.0.0` | Endereço de escuta interno. |
| `PORT` | `8792` | Porta HTTP interna. |
| `LECTIVANE_MANAGER_8_INCOMING_DIR` | — | Exemplo para o gestor 8. Ajuste o ID e adicione um volume separado apenas para leitura. |
| `LECTIVANE_MCP_URL` | `http://127.0.0.1:8792/mcp` | Endereço MCP do serviço. |
| `FFMPEG` | `ffmpeg` | Executável FFmpeg. |
| `LECTIVANE_OFFLINE` | — | `1` para testes isolados. A rede continua acessível. |

</details>

## Aplicações compatíveis

O Lectivane pode alojar os seus ficheiros de forma autónoma. Se ligar outra biblioteca, utilize uma conta dedicada. A tabela mostra as funções disponíveis após a configuração.

| Aplicação | Acesso ao catálogo | Início de sessão e importação de leitores | Cópia a partir do Lectivane |
| --- | --- | --- | --- |
| **Lectivane** | Chave de partilha | Não | Não |
| **Calibre** | Servidor de conteúdos por OPDS | Não | Não |
| **Calibre-Web** | OPDS | Sim | Envio web / pasta do Calibre-Web Automated |
| **Kavita** | Chave de autenticação | Sim | Pasta partilhada |
| **Komga** | Chave API | Sim | Pasta partilhada |
| **Grimmory** | OPDS | Sim | API / Bookdrop |
| **BookOrbit** | OPDS | Sim | Chave API / Library Dock |
| **Jellyfin** | Biblioteca de livros | Sim | Pasta partilhada |
| **Audiobookshelf** | Chave API | Sim | Pasta de áudio partilhada |
| **OPDS 1.2** | Feed de aquisição | Não | Não |

**Ligar dois servidores Lectivane.** No servidor de origem, abra **Ligações → Bibliotecas** e crie uma chave para o servidor de destino. Neste último, adicione uma biblioteca Lectivane com o endereço de origem e a chave. A chave partilha todas as fichas locais elegíveis, incluindo as futuras. Ambos os servidores têm de autorizar a transferência de ficheiros. Os catálogos ligados e as contas permanecem privados. Revogar a chave bloqueia os acessos futuros e mantém as cópias já recebidas.

Ver uma ficha não garante o acesso ao ficheiro. Aplicam-se as regras de partilha e as permissões do leitor. Para copiar um livro a partir do Lectivane, o destino tem de estar ativo e autorizado. Ambas as aplicações precisam de acesso à pasta partilhada.

- **Acesso** com uma conta local, OIDC ou Plex. A verificação em dois passos aceita códigos TOTP e chaves de acesso. Cada administrador seleciona primeiro os seus leitores do Plex. Os leitores autenticam-se no Plex e regressam ao Lectivane sem escolher um servidor. O Plex não partilha conteúdos multimédia.
- **Gestão de leitores** · Cada conta indica a sua origem. Combine a pesquisa por nome com o filtro por servidor para encontrar os leitores de uma biblioteca.
- **Notificações** · Os leitores escolhem as atualizações dos seus pedidos que querem receber por e-mail. Cada administrador pode configurar o seu próprio webhook. O proprietário gere o serviço SMTP partilhado. Marcar os avisos como lidos mantém as aprovações pendentes.
- **Metadados** · Pode completar as fichas com Apple Books, Google Books, Open Library ou a BnF.

## Leia ao seu ritmo

Abra um EPUB sem DRM, um ficheiro TXT, um PDF sem proteção ou um arquivo CBZ. Experimente o deslocamento contínuo, a página simples ou a página dupla. Com a estante pessoal ativa, o progresso e as notas ficam na sua conta.

![O leitor no tema papel com opções de tipo de letra, margens e paginação](docs/github/lecture-pt.jpg)

**Audiolivros** · Encontre títulos no catálogo e transfira os ficheiros autorizados para os ouvir na sua aplicação habitual. Para títulos do Audiobookshelf com várias faixas, abra o servidor de origem.

**Kobo** · A sincronização experimental envia os EPUB selecionados. Também pode sincronizar o progresso nos dois sentidos. O seu leitor tem de conseguir aceder ao servidor por HTTPS.

## Manutenção do servidor

| Volume Docker | Caminho | Conteúdo |
| --- | --- | --- |
| `config` | `/config` | Configuração privada associada ao volume de dados |
| `data` | `/data` | Base de dados SQLite por omissão, dados locais e cache das capas |
| `downloads` | `/downloads` | Livros locais e transferências |
| `incoming` | `/incoming` | Transferências externas concluídas, só de leitura |

Num NAS novo, `DATA_VOLUME` e `DOWNLOADS_VOLUME` aceitam caminhos absolutos do computador anfitrião. A conta `1000:1000` tem de ter permissão de escrita. Alterar o caminho não move os ficheiros.

| Tarefa | Comando |
| --- | --- |
| Consultar registos recentes | `docker compose logs --tail=80 lectivane` |
| Verificar o servidor | `docker compose exec -T lectivane lectivane -health` |
| Parar o serviço | `docker compose stop` |
| Voltar a iniciar o serviço | `docker compose start --wait` |

**Atualizar uma instalação com uma imagem pré-compilada**

Antes de atualizar, faça uma cópia de segurança dos dados, de `.env` e de `compose.yaml`. O comando `docker compose pull` usa a versão indicada no ficheiro local. Execute o comando `curl` acima com `-o compose.new.yaml`, compare os dois ficheiros e integre as alterações em `compose.yaml` mantendo as suas definições e os seus volumes. Em seguida, execute `docker compose config --quiet`, `docker compose pull` e `docker compose up -d --wait`.

Com `docker run`, use a nova etiqueta da imagem e conserve os mesmos volumes. Se regressar à versão anterior, reponha também a cópia de segurança correspondente.

### Atualizar a partir do Git

Pare o Lectivane com `docker compose stop`. Faça uma cópia de segurança de `config`, `data`, `downloads`, do ficheiro `.env` se existir e das pastas personalizadas. Mantenha os volumes ao substituir o contentor. Depois de verificar a cópia, execute estes comandos na raiz do repositório.

```sh
git pull --ff-only
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

## Participe no projeto

[Guia de contribuição](CONTRIBUTING.md) · [Comunicar um problema](https://github.com/Lectivane/lectivane/issues) · [Comunicar uma vulnerabilidade em privado](SECURITY.md)

O software é distribuído ao abrigo da [GNU AGPL apenas na versão 3](LICENSE). Os textos originais da documentação estão disponíveis sob a licença [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). Consulte os [créditos de terceiros](THIRD_PARTY_NOTICES.md) e as [condições de utilização da marca e das ilustrações](TRADEMARKS.md). A licença do software não abrange os seus livros.

<p align="center">
  <a href="README.md">English</a> · <a href="README.fr.md">Français</a> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <strong>Português</strong>
</p>
