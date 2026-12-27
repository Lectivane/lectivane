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
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="compose.yaml"><img src="docs/github/docker.svg" height="24" alt="Docker Compose"></a>
  <a href="lectivane-native/internal/core/migrations"><img src="docs/github/sqlite.svg" height="24" alt="SQLite"></a>
</p>

<p align="center">
  <a href="#início-rápido">Início rápido</a> ·
  <a href="https://lectivane.org/pt/documentation.html">Guia ilustrado</a> ·
  <a href="#bibliotecas-ligadas">Bibliotecas ligadas</a> ·
  <a href="CONTRIBUTING.md">Contribuir</a>
</p>

![A página Descobrir com Orgulho e Preconceito, livros e audiolivros](docs/github/decouvrir-pt.jpg)

## Uma pesquisa em todas as suas bibliotecas

Guarda os seus romances no Calibre, um amigo partilha mangas através do Kavita e tem uma pasta de banda desenhada. Adicione a banda desenhada ao Lectivane e ligue as duas bibliotecas. Uma única pesquisa permite comparar exemplares e escolher a edição que prefere. Cada responsável mantém o controlo dos seus ficheiros e permissões.

| Para quem lê | Para quem gere bibliotecas |
| --- | --- |
| Encontre livros, audiolivros, mangas e banda desenhada por título, autor ou ISBN. | Carregue vários ficheiros, verifique os duplicados e reveja as fichas antes de as publicar. |
| Leia no navegador, adicione um marcador e continue noutro dispositivo. | Escolha quem pode ver as fichas, pedir um exemplar ou transferi-lo diretamente. |
| Peça uma edição em falta e acompanhe o pedido. | Trate dos pedidos e escolha os livros a copiar para a sua biblioteca. |

## Leia ao seu ritmo

Abra um EPUB sem DRM, um ficheiro TXT, um PDF sem proteção ou um arquivo CBZ. Experimente o deslocamento contínuo, a página simples ou a página dupla. Com a estante pessoal ativa, o progresso e as notas ficam na sua conta.

![O leitor no tema papel com opções de tipo de letra, margens e paginação](site/captures/pt/lecture.jpg)

**Audiolivros** · Encontre títulos no catálogo e transfira os ficheiros autorizados para os ouvir na sua aplicação habitual. Para títulos do Audiobookshelf com várias faixas, abra o servidor de origem.

**Kobo** · A sincronização experimental envia os EPUB selecionados. Também pode sincronizar o progresso nos dois sentidos. O seu leitor tem de conseguir aceder ao servidor por HTTPS.

## Início rápido

Instale o Git e o Docker Compose e execute estes comandos no seu computador.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build
```

Abra [localhost:8792](http://localhost:8792/) e crie a primeira conta de administrador. A interface inicia-se em francês. Escolha português no seu perfil. Adicione um livro que possa partilhar, verifique a ficha e abra-o no leitor.

Por predefinição, a porta só está acessível neste computador. Consulte [a configuração](.env.example) antes de permitir o acesso pela rede. Configure o HTTPS e faça uma cópia de segurança dos dados e das transferências antes de atualizar. A plataforma de referência é Linux AMD64.

## Bibliotecas ligadas

O Lectivane funciona de forma autónoma. Pode ligar outros servidores quando precisar.

| Coleção | Serviços compatíveis |
| --- | --- |
| Livros e banda desenhada | Calibre, Calibre-Web, Kavita, Komga, Grimmory, BookOrbit |
| Áudio e multimédia | Audiobookshelf, Jellyfin |
| Catálogos | Feeds de aquisição OPDS 1.2 |

As funções dependem do conector e da conta. Ver uma ficha não garante o acesso ao ficheiro. Para copiar livros para outra biblioteca, é preciso configurar um destino e ter permissão. No modo comunitário, o proprietário gere as transferências externas por predefinição.

## Participe no projeto

[Guia de contribuição](CONTRIBUTING.md) · [Comunicar um problema](https://github.com/Lectivane/lectivane/issues) · [Comunicar uma vulnerabilidade em privado](SECURITY.md)

O software é distribuído ao abrigo da [GNU AGPL apenas na versão 3](LICENSE). Os textos originais da documentação estão disponíveis sob a licença [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). Consulte os [créditos de terceiros](THIRD_PARTY_NOTICES.md) e as [condições de utilização da marca e das ilustrações](TRADEMARKS.md). A licença do software não abrange os seus livros.

<p align="center">
  <a href="README.md">English</a> · <a href="README.fr.md">Français</a> · <a href="README.es.md">Español</a> · <a href="README.it.md">Italiano</a> · <strong>Português</strong>
</p>
