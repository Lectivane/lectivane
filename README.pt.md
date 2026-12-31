<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Os seus livros, juntos no seu próprio servidor.</strong><br>
  Crie uma biblioteca com os seus ficheiros ou reúna várias coleções. Cada responsável escolhe o que partilhar.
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
  <a href="#transferir-um-livro">Transferências</a> ·
  <a href="#instalação-com-docker">Instalação</a> ·
  <a href="#aplicações-compatíveis">Compatibilidade</a> ·
  <a href="#leia-ao-seu-ritmo">Leitura</a> ·
  <a href="#manutenção-do-servidor">Manutenção</a> ·
  <a href="https://lectivane.org/pt/documentation.html">Guia ilustrado</a>
</p>

![A página Descobrir com Orgulho e Preconceito, livros e audiolivros](docs/github/decouvrir-pt.jpg)

**[Novidades da versão 1.6.0-go.1](RELEASE.md)** · Escolha a ordem dos clássicos em destaque ou apresente-os por ordem aleatória. Um disco atrás da capa identifica os audiolivros. Nas novas instalações pode escolher PostgreSQL 16+ como alternativa ao SQLite, a opção predefinida.

## Uma pesquisa em todas as suas bibliotecas

Guarda os seus romances no Calibre, um amigo partilha mangas através do Kavita e tem uma pasta de banda desenhada. Adicione a banda desenhada ao Lectivane e ligue as duas bibliotecas. Uma única pesquisa permite comparar exemplares e escolher a edição que prefere. Cada responsável mantém o controlo dos seus ficheiros e permissões.

| Para quem lê | Para quem gere bibliotecas |
| --- | --- |
| Encontre livros, audiolivros, mangas e banda desenhada por título, autor ou ISBN. | Carregue vários ficheiros, verifique os duplicados e reveja as fichas antes de as publicar. |
| Leia no navegador, adicione um marcador e continue noutro dispositivo. | Escolha quem pode ver as fichas, pedir um exemplar ou transferi-lo diretamente. |
| Peça uma edição em falta e acompanhe o pedido. | Trate dos pedidos e escolha os livros a copiar para a sua biblioteca. |

## Como o Lectivane liga as suas bibliotecas

O Lectivane também funciona de forma autónoma. Ligue uma biblioteca para pesquisar no catálogo sem copiar todos os ficheiros. Por exemplo, ao importar um EPUB do Calibre-Web para o Kavita, o Lectivane verifica as permissões, o formato e a existência de duplicados. O original permanece no Calibre-Web.

[![Dez fontes opcionais alimentam o catálogo do Lectivane. Sete destinos podem receber cópias. As setas tracejadas indicam a sincronização do catálogo e as setas cor de laranja a transferência dos ficheiros. Numa instalação nova pode escolher o SQLite por predefinição ou um servidor PostgreSQL 16+ externo. Ambas as opções utilizam /data e /downloads.](docs/github/architecture-pt.svg)](docs/github/architecture-pt.svg)

## Transferir um livro

Se o livro já estiver disponível, abra a ficha, escolha o exemplar e selecione **Transferir**. Se não encontrar a edição, envie um pedido. A pessoa responsável pode procurar o ficheiro a partir dos dados da ficha.

| Origem | Como obter o livro |
| --- | --- |
| Biblioteca ligada | Transfira o ficheiro diretamente se a biblioteca e a sua conta o permitirem. |
| Transferência direta da web | O Lectivane obtém ficheiros a partir de ligações autorizadas, como os EPUB do Projeto Gutenberg. |
| BitTorrent | Consulte os indexadores com o **Prowlarr** ou o **Jackett**, confirme a edição e envie o torrent para o **qBittorrent** ou o **Transmission**. |
| Usenet | Procure o livro com o Prowlarr ou o Newznab e envie o ficheiro NZB para o **SABnzbd**. |

No modo comunitário, o proprietário trata dos pedidos externos por predefinição. No modo avançado, o administrador pode utilizar os seus próprios serviços após aprovação. Os leitores acompanham os pedidos sem ver os indexadores privados nem as credenciais.

**Encontrar a edição certa.** O Lectivane classifica separadamente livros, audiolivros, manga e banda desenhada. A pesquisa de um audiolivro dá prioridade aos ficheiros de áudio. Para manga e banda desenhada, um ficheiro identificado como EPUB 3 tem prioridade sobre um CBZ ou CBR equivalente. Os torrents duplicados são agrupados. Se houver dúvidas sobre o volume ou o formato, é necessária uma verificação manual.

**Usa um cliente de transferências separado?** Indique em `INCOMING_VOLUME` o caminho da pasta de transferências concluídas no computador que aloja o Docker. O Compose monta a pasta em modo só de leitura em `/incoming`. Transfira e partilhe apenas conteúdos para os quais tem autorização.

Cada biblioteca decide que ficheiros partilha. O proprietário e os administradores podem simular permissões por categoria, guardar um perfil de importação e editar vários leitores de uma vez. Por predefinição, os pedidos por torrent exigem aprovação. Com a autorização do proprietário, o responsável pode permitir a um leitor iniciar a transferência quando existe uma única correspondência fiável.

## Instalação com Docker

Escolha **um único método** numa pasta nova. A imagem para Linux AMD64 inclui o servidor Go, a interface web e SQLite. Pode começar com os seus livros. Os clientes de transferências são opcionais.

O SQLite é a opção predefinida. Numa instalação nova pode utilizar [uma base de dados PostgreSQL externa](docs/postgresql.md). Os dados do SQLite não são convertidos automaticamente. Guarde uma cópia da base de dados externa juntamente com os volumes.

<details>
<summary>PostgreSQL 16+ externo com Docker ou Compose</summary>

Prepare uma base de dados vazia e um utilizador dedicado no servidor PostgreSQL. Guarde o URL completo em `/srv/lectivane/secrets/db-url` e dê permissão de leitura ao UID 1000.

**Compose** · Depois de executar o comando `curl` abaixo, crie `compose.override.yaml` ao lado de `compose.yaml` antes do primeiro arranque.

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

Se a plataforma já gerir os segredos, `LECTIVANE_DATABASE_URL` aceita diretamente o URL completo. Defina apenas uma variável. Se ambas estiverem vazias, o Lectivane utiliza SQLite.

</details>

Para obter a imagem estável mais recente, use `docker pull ghcr.io/lectivane/lectivane:latest`. Os comandos seguintes indicam a versão exata para permitir repetir a instalação.

### Compose com a imagem pré-compilada

A ligação abaixo transfere sempre o ficheiro Compose da [versão estável mais recente](https://github.com/Lectivane/lectivane/releases/latest). O ficheiro indica a versão exata da imagem. Precisa do Docker Compose com a opção `--wait`.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Docker sem Compose

Num terminal POSIX, conserve `.env` e os dois volumes com nome. Se utilizar um cliente de transferências separado, adicione `--mount type=bind,src=/srv/livros/concluidos,dst=/incoming,readonly` antes do nome da imagem e adapte o caminho no computador anfitrião.

```sh
touch .env
docker pull ghcr.io/lectivane/lectivane:1.6.0-go.1
docker run -d --name lectivane --init --restart unless-stopped --stop-timeout 25 \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true \
  --env-file .env -p 127.0.0.1:8792:8792 \
  -v lectivane_data:/data -v lectivane_downloads:/downloads \
  ghcr.io/lectivane/lectivane:1.6.0-go.1
docker ps --filter name=lectivane
```

### Compilar a partir do código-fonte

Com o Git e o Docker Compose, pode criar a [imagem](Dockerfile) no seu computador.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

### Primeiro acesso

1. Abra o [Lectivane](http://localhost:8792/) no computador que aloja o serviço e crie o primeiro administrador local. A interface inicia-se em francês. Pode alterar o idioma no seu perfil.
2. **Depois de criar a conta**, adicione `LECTIVANE_OWNER=Camille` a `.env` e substitua `Camille` pelo nome de utilizador exato do administrador. Assim, o proprietário poderá adicionar livros.
3. Com o Compose, execute `docker compose up -d --wait`. Com `docker run`, pare e remova apenas o contentor com `docker stop lectivane && docker rm lectivane`. Repita `docker run` com os mesmos volumes. Volte a iniciar sessão.
4. Adicione um EPUB sem DRM que possa partilhar, verifique os dados e confirme a ficha. Abra o livro para experimentar o leitor.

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

- **Rede local.** Crie primeiro o administrador localmente. Se precisar de acesso remoto durante a configuração inicial, defina um `SETUP_TOKEN` único e confidencial antes de iniciar. Para permitir o acesso na rede local, indique em `BIND_ADDRESS` o endereço IP local do servidor.
- **HTTPS.** Se utilizar um proxy inverso HTTPS, indique em `LECTIVANE_PUBLIC_URL` o endereço HTTPS externo sem caminho e defina `COOKIE_SECURE=true`.
- **Modo comunitário.** A conta mantém o papel de proprietário. Por predefinição, o proprietário gere as transferências externas e pode autorizar outras contas a carregar determinados formatos.

Depois de editar `.env`, volte a criar o contentor como indicado acima. Mantenha o ficheiro privado. As definições de rede e de volumes aplicam-se ao Compose. Com `docker run`, altere diretamente as opções da porta e dos volumes.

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

Pare o Lectivane com `docker compose stop`. Faça uma cópia de segurança de `data`, `downloads`, do ficheiro `.env` se existir e das pastas personalizadas. Mantenha os volumes ao substituir o contentor. Depois de verificar a cópia, execute estes comandos na raiz do repositório.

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
