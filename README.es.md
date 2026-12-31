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
  <a href="https://github.com/Lectivane/lectivane/releases/latest"><img src="https://img.shields.io/github/v/release/Lectivane/lectivane?label=Release&amp;labelColor=28303a&amp;color=bd4319" height="24" alt="Última versión estable"></a>
  <a href="https://github.com/Lectivane/lectivane/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/Lectivane/lectivane/release.yml?branch=main&amp;label=Build&amp;labelColor=28303a" height="24" alt="Estado de la compilación de la versión"></a>
  <a href="https://github.com/Lectivane/lectivane/pkgs/container/lectivane"><img src="https://img.shields.io/badge/GHCR-public-255f96?labelColor=28303a" height="24" alt="Imagen Docker pública en GHCR"></a>
  <a href="https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml"><img src="docs/github/docker.svg" height="24" alt="Descargar el último archivo de Docker Compose"></a>
  <a href="lectivane-native/go.mod"><img src="docs/github/go.svg" height="24" alt="Go 1.27"></a>
  <a href="LICENSE"><img src="docs/github/agpl.svg" height="24" alt="AGPL-3.0-only"></a>
  <a href="https://lectivane.org/es/documentation.html"><img src="https://img.shields.io/badge/Docs-Wiki-3867a0?labelColor=28303a" height="24" alt="Guía ilustrada en español"></a>
</p>

<p align="center">
  <a href="#descargar-un-libro">Descargas</a> ·
  <a href="#instalación-con-docker">Instalación</a> ·
  <a href="#aplicaciones-compatibles">Compatibilidad</a> ·
  <a href="#lee-a-tu-ritmo">Lectura</a> ·
  <a href="#mantenimiento-del-servidor">Mantenimiento</a> ·
  <a href="https://lectivane.org/es/documentation.html">Guía ilustrada</a>
</p>

![La página Descubrir con Orgullo y prejuicio, libros y audiolibros](docs/github/decouvrir-es.jpg)

**[Novedades de 1.6.0-go.1](RELEASE.md)** · Elige el orden de los clásicos destacados o muéstralos al azar. Un disco detrás de la portada identifica los audiolibros. En instalaciones nuevas puedes elegir PostgreSQL 16+ como alternativa a SQLite, la opción predeterminada.

## Una búsqueda en todas tus bibliotecas

Tienes novelas en Calibre, un amigo comparte manga desde Kavita y guardas tus cómics en una carpeta. Sube los cómics a Lectivane y conecta las dos bibliotecas. Una sola búsqueda te permite comparar los ejemplares disponibles y elegir la edición que prefieras. Cada responsable conserva el control de sus archivos y permisos.

| Para quienes leen | Para quienes gestionan bibliotecas |
| --- | --- |
| Encuentra libros, audiolibros, manga y cómics por título, autor o ISBN. | Sube varios archivos, comprueba los duplicados y revisa las fichas antes de publicarlas. |
| Lee en el navegador, añade un marcador y continúa en otro dispositivo. | Decide quién puede ver las fichas, pedir un ejemplar o descargarlo directamente. |
| Solicita la edición que te falta y sigue el estado de la solicitud. | Atiende las solicitudes y elige qué libros copiar a tu biblioteca conectada. |

## Cómo conecta Lectivane tus bibliotecas

Lectivane funciona de forma autónoma. Conecta una biblioteca para buscar en su catálogo sin copiar todos sus archivos. Por ejemplo, al importar un EPUB de Calibre-Web a Kavita, Lectivane comprueba los permisos, el formato y los posibles duplicados. El original se queda en Calibre-Web.

[![Diez fuentes opcionales alimentan el catálogo de Lectivane. Siete destinos pueden recibir copias. Las flechas discontinuas indican la sincronización del catálogo y las naranjas la transferencia de archivos. En una instalación nueva puedes elegir SQLite por defecto o un servidor externo PostgreSQL 16+. Ambas opciones usan /data y /downloads.](docs/github/architecture-es.svg)](docs/github/architecture-es.svg)

## Descargar un libro

Si el libro ya está disponible, abre su ficha, elige el ejemplar y pulsa **Descargar**. Si falta la edición, envía una solicitud. La persona responsable puede buscar el archivo a partir de los datos de la ficha.

| Origen | Cómo obtener el libro |
| --- | --- |
| Biblioteca conectada | Descarga el archivo directamente si la biblioteca y tu cuenta lo permiten. |
| Descarga web directa | Lectivane obtiene los archivos desde enlaces autorizados, como los EPUB del Proyecto Gutenberg. |
| BitTorrent | Busca en tus indexadores con **Prowlarr** o **Jackett**, comprueba la edición y envía el torrent a **qBittorrent** o **Transmission**. |
| Usenet | Busca el libro con Prowlarr o Newznab y envía el archivo NZB a **SABnzbd**. |

En modo comunitario, el propietario tramita por defecto las solicitudes externas. En modo avanzado, cada administrador puede utilizar sus propios servicios una vez aprobados. Los lectores siguen sus solicitudes sin ver los indexadores privados ni las credenciales.

**Encontrar la edición correcta.** Lectivane clasifica por separado libros, audiolibros, manga y cómics. Al buscar un audiolibro se priorizan los archivos de audio. Para manga y cómics se prefiere un EPUB 3 anunciado como tal a un CBZ o CBR equivalente. Los torrents duplicados se agrupan. Si hay dudas sobre el tomo o el formato, tendrás que revisar el archivo antes de elegirlo.

**¿Usas un cliente de descargas aparte?** Indica en `INCOMING_VOLUME` la ruta de la carpeta de descargas finalizadas en el equipo que ejecuta Docker. Compose la monta en modo de solo lectura en `/incoming`. Descarga y comparte solo contenido para el que tengas autorización.

Cada biblioteca decide qué archivos comparte. El propietario y los administradores pueden simular permisos por categoría, guardar un perfil de importación y editar lectores en grupo. Las solicitudes por torrent requieren aprobación de forma predeterminada. Con permiso del propietario, el responsable puede autorizar a un lector a iniciar la descarga cuando exista una única coincidencia fiable.

## Instalación con Docker

Elige **un solo método** en una carpeta nueva. La imagen para Linux AMD64 incluye el servidor Go, la interfaz web y SQLite. Puedes empezar con tus propios libros. Los clientes de descarga son opcionales.

SQLite es la opción predeterminada. En instalaciones nuevas puedes utilizar [una base PostgreSQL externa](docs/postgresql.md). No se convierten automáticamente los datos de SQLite. Guarda una copia de la base externa junto con los volúmenes.

<details>
<summary>PostgreSQL 16+ externo con Docker o Compose</summary>

Prepara una base de datos vacía y un usuario exclusivo en tu servidor PostgreSQL. Guarda la URL completa en `/srv/lectivane/secrets/db-url` y permite que el UID 1000 lea el archivo.

**Compose** · Tras ejecutar el comando `curl` que se muestra abajo, crea `compose.override.yaml` junto a `compose.yaml` antes del primer inicio.

```yaml
services:
  lectivane:
    environment:
      LECTIVANE_DATABASE_URL_FILE: /run/secrets/lectivane-db
    volumes:
      - /srv/lectivane/secrets/db-url:/run/secrets/lectivane-db:ro
```

**Docker sin Compose** · Añade estas dos opciones antes del nombre de la imagen en el comando `docker run`.

```text
--env LECTIVANE_DATABASE_URL_FILE=/run/secrets/lectivane-db
--mount type=bind,src=/srv/lectivane/secrets/db-url,dst=/run/secrets/lectivane-db,readonly
```

Si tu plataforma ya gestiona secretos, `LECTIVANE_DATABASE_URL` admite la URL completa directamente. Define solo una variable. Si ambas están vacías, Lectivane utiliza SQLite.

</details>

Para obtener la última imagen estable, usa `docker pull ghcr.io/lectivane/lectivane:latest`. Los comandos siguientes fijan la versión para que puedas repetir la instalación.

### Compose con la imagen precompilada

El enlace descarga siempre el archivo Compose de la [última versión estable](https://github.com/Lectivane/lectivane/releases/latest). El archivo indica la versión exacta de la imagen. Necesitas Docker Compose con la opción `--wait`.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Docker sin Compose

En una terminal POSIX, conserva `.env` y los dos volúmenes con nombre. Si usas un cliente de descargas aparte, añade `--mount type=bind,src=/srv/libros/completados,dst=/incoming,readonly` antes del nombre de la imagen y adapta la ruta del equipo anfitrión.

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

### Compilar desde el código fuente

Con Git y Docker Compose puedes crear la [imagen](Dockerfile) en tu equipo.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

### Primer inicio de sesión

1. Abre [Lectivane](http://localhost:8792/) en el equipo anfitrión y crea el primer administrador local. La interfaz se inicia en francés. Puedes cambiar el idioma en tu perfil.
2. **Después de crear la cuenta**, añade `LECTIVANE_OWNER=Camille` a `.env` y sustituye `Camille` por el nombre de usuario exacto del administrador. Así el propietario podrá subir libros.
3. Con Compose, ejecuta `docker compose up -d --wait`. Con `docker run`, detén y elimina solo el contenedor mediante `docker stop lectivane && docker rm lectivane`. Repite `docker run` con los mismos volúmenes. Vuelve a iniciar sesión.
4. Añade un EPUB sin DRM que puedas compartir, revisa los datos y confirma la ficha. Abre el libro para probar el lector.

Si la página no se carga, comprueba el [estado del servidor](http://localhost:8792/health). Por defecto, solo el equipo anfitrión tiene acceso al puerto.

<details>
<summary><strong>Configurar un NAS o compartir el servidor</strong></summary>

El archivo `.env` contiene los ajustes del servidor. Para una instalación nueva con Compose, consulta [.env.example](.env.example). Este ejemplo mantiene el acceso local y selecciona el español.

```dotenv
BIND_ADDRESS=127.0.0.1
LECTIVANE_NATIVE_PORT=8792
LECTIVANE_DEFAULT_LANGUAGE=es
TZ=Europe/Madrid
LECTIVANE_COVER_CACHE_MAX_MB=256
```

- **Red local.** Crea primero el administrador en el equipo anfitrión. Si necesitas acceso remoto durante la configuración inicial, define un `SETUP_TOKEN` único y privado antes de arrancar. Para dar acceso a la red local, asigna la IP local del equipo a `BIND_ADDRESS`.
- **HTTPS.** Si usas un proxy inverso HTTPS, indica en `LECTIVANE_PUBLIC_URL` la dirección externa HTTPS sin ruta y configura `COOKIE_SECURE=true`.
- **Modo comunitario.** La cuenta conserva el rol de propietario. El propietario gestiona por defecto las descargas externas y puede autorizar a otras cuentas a subir determinados formatos.

Tras editar `.env`, vuelve a crear el contenedor como se indica más arriba. Mantén el archivo en privado. Los ajustes de red y volúmenes se aplican a Compose. Con `docker run`, cambia directamente las opciones de puerto y montaje.

</details>

## Aplicaciones compatibles

Lectivane puede alojar tus archivos de forma autónoma. Si conectas otra biblioteca, usa una cuenta dedicada. La tabla muestra las funciones disponibles tras la configuración.

| Aplicación | Acceso al catálogo | Inicio de sesión e importación de lectores | Copia desde Lectivane |
| --- | --- | --- | --- |
| **Lectivane** | Clave de uso compartido | No | No |
| **Calibre** | Servidor de contenidos por OPDS | No | No |
| **Calibre-Web** | OPDS | Sí | Carga web / carpeta de Calibre-Web Automated |
| **Kavita** | Clave de autenticación | Sí | Carpeta compartida |
| **Komga** | Clave API | Sí | Carpeta compartida |
| **Grimmory** | OPDS | Sí | API / Bookdrop |
| **BookOrbit** | OPDS | Sí | Clave API / Library Dock |
| **Jellyfin** | Biblioteca de libros | Sí | Carpeta compartida |
| **Audiobookshelf** | Clave API | Sí | Carpeta de audio compartida |
| **OPDS 1.2** | Canal de adquisición | No | No |

**Conectar dos servidores Lectivane.** En el servidor de origen, abre **Conexiones → Bibliotecas** y crea una clave para el servidor de destino. En este último, añade una biblioteca Lectivane con la dirección de origen y la clave. La clave comparte todas las fichas locales aptas, incluidas las futuras. Ambos servidores deben autorizar la descarga de archivos. Los catálogos conectados y las cuentas siguen siendo privados. Revocar la clave bloquea los accesos futuros y conserva las copias ya recibidas.

Ver una ficha no garantiza el acceso al archivo. Se aplican las reglas de uso compartido y los permisos del lector. Para copiar un libro desde Lectivane, el destino debe estar activado y autorizado. Ambas aplicaciones necesitan acceso a la carpeta compartida.

- **Acceso** con una cuenta local, OIDC o Plex. La autenticación en dos pasos admite códigos TOTP y claves de acceso. Cada administrador selecciona primero a sus lectores de Plex. Estos se identifican en Plex y vuelven a Lectivane sin elegir servidor. Plex no comparte contenido multimedia.
- **Gestión de lectores** · Cada cuenta indica su origen. Combina la búsqueda por nombre con el filtro por servidor para encontrar a los lectores de una biblioteca.
- **Notificaciones** · Los lectores eligen qué novedades de sus solicitudes recibir por correo. Cada administrador puede configurar su propio webhook. El propietario gestiona el servicio SMTP compartido. Marcar los avisos como leídos deja pendientes las aprobaciones.
- **Metadatos** · Puedes completar las fichas con Apple Books, Google Books, Open Library o la BnF.

## Lee a tu ritmo

Abre un EPUB sin DRM, un archivo TXT, un PDF sin protección o un archivo CBZ. Prueba el desplazamiento continuo, la página individual o la página doble. Si activas tu estantería personal, tu cuenta guarda el progreso y las notas.

![El lector con fondo de papel y ajustes de fuente, márgenes y paginación](docs/github/lecture-es.jpg)

**Audiolibros** · Busca títulos en el catálogo y descarga los archivos autorizados para escucharlos en tu reproductor habitual. Si el título de Audiobookshelf tiene varias pistas, abre el servidor de origen.

**Kobo** · La sincronización experimental permite enviar los EPUB seleccionados y, si lo deseas, sincronizar el progreso en ambos sentidos. El lector electrónico necesita acceso al servidor por HTTPS.

## Mantenimiento del servidor

| Volumen Docker | Ruta | Contenido |
| --- | --- | --- |
| `data` | `/data` | Base SQLite por defecto, datos locales y caché de portadas |
| `downloads` | `/downloads` | Libros locales y descargas |
| `incoming` | `/incoming` | Descargas externas finalizadas, solo lectura |

En un NAS nuevo puedes usar rutas absolutas del equipo anfitrión en `DATA_VOLUME` y `DOWNLOADS_VOLUME`. La cuenta `1000:1000` debe tener permiso de escritura. Cambiar la ruta no mueve los archivos.

| Tarea | Comando |
| --- | --- |
| Ver los últimos registros | `docker compose logs --tail=80 lectivane` |
| Comprobar el servidor | `docker compose exec -T lectivane lectivane -health` |
| Detener el servicio | `docker compose stop` |
| Volver a iniciarlo | `docker compose start --wait` |

**Actualizar una instalación con una imagen precompilada**

Haz una copia de seguridad de tus datos, `.env` y `compose.yaml` antes de actualizar. El comando `docker compose pull` usa la versión indicada en el archivo local. Ejecuta el comando `curl` anterior con `-o compose.new.yaml`, compara ambos archivos e incorpora los cambios en `compose.yaml` sin perder tus ajustes ni tus volúmenes. A continuación, ejecuta `docker compose config --quiet`, `docker compose pull` y `docker compose up -d --wait`.

Con `docker run`, usa la nueva etiqueta de la imagen y conserva los mismos volúmenes. Si vuelves a la versión anterior, restaura también la copia de datos correspondiente.

### Actualizar desde Git

Detén Lectivane con `docker compose stop`. Haz una copia de seguridad de `data`, `downloads`, el archivo `.env` si existe y las carpetas personalizadas. Conserva los volúmenes al sustituir el contenedor. Tras verificar la copia, ejecuta estos comandos desde la raíz del repositorio.

```sh
git pull --ff-only
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

## Participa en el proyecto

[Guía de contribución](CONTRIBUTING.md) · [Informar de un problema](https://github.com/Lectivane/lectivane/issues) · [Comunicar una vulnerabilidad en privado](SECURITY.md)

El software se distribuye bajo la [GNU AGPL v3 únicamente](LICENSE). Los textos originales de la documentación utilizan [CC BY-SA 4.0](LICENSES/CC-BY-SA-4.0.txt). Consulta los [créditos de terceros](THIRD_PARTY_NOTICES.md) y las [condiciones de uso de la marca y las ilustraciones](TRADEMARKS.md). La licencia del software no cubre tus libros.

<p align="center">
  <a href="README.md">English</a> · <a href="README.fr.md">Français</a> · <strong>Español</strong> · <a href="README.it.md">Italiano</a> · <a href="README.pt.md">Português</a>
</p>
