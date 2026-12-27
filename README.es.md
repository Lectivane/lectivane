<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Tus libros, juntos en tu propio servidor.</strong><br>
  Crea una biblioteca con tus archivos o reúne varias colecciones. Cada responsable decide qué compartir.
</p>

<p align="center">
  <a href="README.md">English</a> · <a href="README.fr.md">Français</a> · <strong>Español</strong> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>

<p align="center">
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="compose.yaml"><img src="docs/github/docker.svg" height="24" alt="Docker Compose"></a>
  <a href="lectivane-native/internal/core/migrations"><img src="docs/github/sqlite.svg" height="24" alt="SQLite"></a>
</p>

<p align="center">
  <a href="#inicio-rápido">Inicio rápido</a> ·
  <a href="https://lectivane.org/es/documentation.html">Guía ilustrada</a> ·
  <a href="#bibliotecas-conectadas">Bibliotecas conectadas</a> ·
  <a href="CONTRIBUTING.md">Contribuir</a>
</p>

![La página Descubrir con Orgullo y prejuicio, libros y audiolibros](docs/github/decouvrir-es.jpg)

## Una búsqueda en todas tus bibliotecas

Tienes novelas en Calibre, un amigo comparte manga desde Kavita y guardas tus cómics en una carpeta. Sube los cómics a Lectivane y conecta las dos bibliotecas. Una sola búsqueda te permite comparar los ejemplares disponibles y elegir la edición que prefieras. Cada responsable conserva el control de sus archivos y permisos.

| Para quienes leen | Para quienes gestionan bibliotecas |
| --- | --- |
| Encuentra libros, audiolibros, manga y cómics por título, autor o ISBN. | Sube varios archivos, comprueba los duplicados y revisa las fichas antes de publicarlas. |
| Lee en el navegador, añade un marcador y continúa en otro dispositivo. | Decide quién puede ver las fichas, pedir un ejemplar o descargarlo directamente. |
| Solicita la edición que te falta y sigue el estado de la solicitud. | Atiende las solicitudes y elige qué libros copiar a tu biblioteca conectada. |

## Lee a tu ritmo

Abre un EPUB sin DRM, un archivo TXT, un PDF sin protección o un archivo CBZ. Prueba el desplazamiento continuo, la página individual o la página doble. Si activas tu estantería personal, tu cuenta guarda el progreso y las notas.

![El lector con fondo de papel y ajustes de fuente, márgenes y paginación](site/captures/es/lecture.jpg)

**Audiolibros** · Busca títulos en el catálogo y descarga los archivos autorizados para escucharlos en tu reproductor habitual. Si el título de Audiobookshelf tiene varias pistas, abre el servidor de origen.

**Kobo** · La sincronización experimental permite enviar los EPUB seleccionados y, si lo deseas, sincronizar el progreso en ambos sentidos. El lector electrónico necesita acceso al servidor por HTTPS.

## Inicio rápido

Instala Git y Docker Compose y ejecuta estos comandos en tu ordenador.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build
```

Abre [localhost:8792](http://localhost:8792/) y crea la primera cuenta de administrador. La interfaz se inicia en francés. Elige el español en tu perfil. Sube un libro que puedas compartir, revisa su ficha y ábrelo en el lector.

Por defecto, el puerto solo es accesible desde este ordenador. Consulta [la configuración](.env.example) antes de permitir el acceso desde la red. Configura HTTPS y haz una copia de seguridad de tus datos y descargas antes de actualizar. La plataforma de referencia es Linux AMD64.

## Bibliotecas conectadas

Lectivane funciona de forma autónoma. Puedes conectar otros servidores cuando lo necesites.

| Colección | Servicios compatibles |
| --- | --- |
| Libros y cómics | Calibre, Calibre-Web, Kavita, Komga, Grimmory, BookOrbit |
| Audio y multimedia | Audiobookshelf, Jellyfin |
| Catálogos | Fuentes de adquisición OPDS 1.2 |

Las funciones dependen del conector y de la cuenta. Ver una ficha no garantiza el acceso al archivo. Copiar un libro a otra biblioteca requiere un destino configurado y el permiso correspondiente. En el modo comunitario, el propietario gestiona por defecto las descargas externas.

## Participa en el proyecto

[Guía de contribución](CONTRIBUTING.md) · [Informar de un problema](https://github.com/Lectivane/lectivane/issues) · [Comunicar una vulnerabilidad en privado](SECURITY.md)

El software se distribuye bajo la [GNU AGPL v3 únicamente](LICENSE). Los textos originales de la documentación utilizan [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). Consulta los [créditos de terceros](THIRD_PARTY_NOTICES.md) y las [condiciones de uso de la marca y las ilustraciones](TRADEMARKS.md). La licencia del software no cubre tus libros.

<p align="center">
  <a href="README.md">English</a> · <a href="README.fr.md">Français</a> · <strong>Español</strong> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>
