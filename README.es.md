<p align="center">
  <a href="https://lectivane.org/"><img src="lectivane-native/public/assets/mark.svg" width="82" height="76" alt="Lectivane"></a>
</p>

<h1 align="center">Lectivane</h1>

<p align="center">
  <strong>Encuentra y descarga libros en EPUB en tu propio servidor.</strong><br>
  Reúne tus bibliotecas y amplía tu colección con torrents, Usenet o enlaces directos.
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
  <a href="#de-la-búsqueda-a-la-descarga">Descargas</a> ·
  <a href="#instalación-con-docker">Instalación</a> ·
  <a href="#variables-de-docker">Variables de Docker</a> ·
  <a href="#aplicaciones-compatibles">Compatibilidad</a> ·
  <a href="#lee-a-tu-ritmo">Lectura</a> ·
  <a href="#mantenimiento-del-servidor">Mantenimiento</a> ·
  <a href="https://lectivane.org/es/documentation.html">Guía ilustrada</a>
</p>

<a name="descargar-un-libro"></a>

## De la búsqueda a la descarga

¿Buscas **El conde de Montecristo en EPUB**? Abre la ficha del libro y elige un ejemplar disponible. Si falta la edición que quieres, solicítala y sigue el progreso de la descarga.

Lectivane también admite **cómics y manga** (CBZ, CBR, PDF, EPUB 3) y **audiolibros** (M4B, MP3).

| Fuente | Dónde buscar | Cómo obtener el archivo |
| --- | --- | --- |
| **Torrent** | Prowlarr o Jackett | Envía el torrent a **qBittorrent** o **Transmission**. |
| **Usenet** | Prowlarr o Newznab | Envía el archivo NZB a **SABnzbd**. |
| **Enlace directo** | Proyecto Gutenberg o LibriVox | Descarga un EPUB o un ZIP con los MP3 del audiolibro. |
| **Biblioteca** | Catálogo local o conectado | Elige un ejemplar y pulsa **Descargar**. |

Cada biblioteca decide qué archivos comparte. **Por defecto, las solicitudes de torrent de los lectores requieren aprobación.**

Para sus propios libros, el propietario puede pulsar **Buscar el archivo** en la ficha. **Elegir más tarde** guarda el título en **Solicitudes → Archivo por elegir** sin iniciar la descarga.

<details>
<summary>Selección de la edición, permisos y carpeta de descargas</summary>

**¿Cómo se elige la edición?** Lectivane clasifica los resultados por categoría y agrupa los torrents duplicados. Para manga y cómics, un archivo identificado como EPUB 3 tiene prioridad sobre un CBZ o CBR equivalente. Si hay dudas sobre el tomo o el formato, revisa el archivo antes de elegirlo.

El propietario también puede activar **Soulseek** a través de slskd y **Webshare.cz**. Los paquetes **IRC/XDCC** se eligen manualmente.

En modo comunitario, el propietario tramita por defecto las solicitudes externas. En modo avanzado, cada administrador puede utilizar sus propios servicios una vez aprobados. Los lectores siguen sus solicitudes sin ver los indexadores privados ni las credenciales.

**¿Quién puede iniciar una descarga por torrent?** Con permiso del propietario, el responsable puede permitir que determinados lectores inicien descargas automáticas con los servicios que ha configurado. Solo se permite si hay una única coincidencia fiable. El propietario y los administradores pueden simular permisos por categoría, guardar un perfil de importación y editar lectores en grupo.

**¿Usas un cliente de descargas aparte?** Indica en `INCOMING_VOLUME` la ruta de la carpeta de descargas finalizadas en el equipo que ejecuta Docker. Compose la monta en modo de solo lectura en `/incoming`. Descarga y comparte solo contenido para el que tengas autorización.

</details>

![La página Descubrir con Orgullo y prejuicio, libros y audiolibros](docs/github/decouvrir-es.jpg)

**[Novedades de 1.9.0-go.1](RELEASE.md)** · Desliza el dedo para pasar de página, consulta un pasaje sin perder tu posición y conserva el zoom al pasar de página en PDF y CBZ. [Ver la guía de instalación ilustrada](https://lectivane.org/es/documentation.html#installer)

> **Docker** · Si ya usas Docker, añade `-v lectivane_config:/config` o incorpora el nuevo archivo Compose antes de actualizar. Conserva `/data` y `/downloads` sin cambios.

## Una búsqueda en todas tus bibliotecas

Tienes novelas en Calibre, un amigo comparte manga desde Kavita y guardas tus cómics en una carpeta. Sube los cómics a Lectivane y conecta las dos bibliotecas. Una sola búsqueda te permite comparar los ejemplares disponibles y elegir la edición que prefieras. Cada responsable conserva el control de sus archivos y permisos.

| Para quienes leen | Para quienes gestionan bibliotecas |
| --- | --- |
| Encuentra libros, audiolibros, manga y cómics por título, autor o ISBN. | Sube varios archivos, comprueba los duplicados y revisa las fichas antes de publicarlas. |
| Lee en el navegador, añade un marcador y continúa en otro dispositivo. | Decide quién puede ver las fichas, pedir un ejemplar o descargarlo directamente. |
| Solicita la edición que te falta y sigue el estado de la solicitud. | Atiende las solicitudes y elige qué libros copiar a tu biblioteca conectada. |

## Cómo conecta Lectivane tus bibliotecas

Lectivane funciona de forma autónoma. Conecta una biblioteca para buscar en su catálogo sin copiar todos sus archivos. Por ejemplo, al importar un EPUB de Calibre-Web a Kavita, Lectivane comprueba los permisos, el formato y los posibles duplicados. El original se queda en Calibre-Web.

[![Diez fuentes opcionales alimentan el catálogo de Lectivane. Siete destinos pueden recibir copias. Las flechas discontinuas indican la sincronización del catálogo y las naranjas la transferencia de archivos. En una instalación nueva puedes elegir SQLite por defecto o un servidor externo PostgreSQL 16+. Ambas opciones usan /config, /data y /downloads. Puedes copiar un EPUB de Calibre-Web a Kavita sin perder el original. Para un torrent, Prowlarr o Jackett encuentra el archivo, qBittorrent o Transmission lo descarga y Lectivane lo verifica antes de copiarlo a las bibliotecas elegidas.](docs/github/architecture-es.svg)](docs/github/architecture-es.svg)

## Instalación con Docker

### Instalar la última versión estable en Linux AMD64

Ejecuta estos comandos en una carpeta vacía. **No necesitas cuenta de GitHub, archivo `.env` ni base de datos externa.** Compose descarga la imagen pública y crea el volumen privado `/config`, además de `/data` y `/downloads`.

<details>
<summary>Carpetas y puertos en un NAS o Unraid</summary>

El archivo Compose oficial prepara los volúmenes con nombre. Si montas carpetas del NAS, usa tres rutas distintas, persistentes y con permiso de escritura. El contenedor se ejecuta como `1000:1000`. Solo `/config` exige el propietario UID 1000 y el modo `0700`. Mantén `/data` en privado y conserva el acceso de otras aplicaciones a `/downloads`.

Solo para instalaciones nuevas. Abre Bash como administrador en el NAS y ajusta la ruta antes de crear tres carpetas privadas.

```bash
install -d -o 1000 -g 1000 -m 0700 /mnt/user/appdata/lectivane/{config,data,downloads}
```

Si Lectivane solicita un volumen privado /config, comprueba las rutas y los permisos. Sustituye el nombre del contenedor y las rutas por los de tu instalación.

```bash
docker inspect lectivane --format '{{range .Mounts}}{{println .Source "->" .Destination}}{{end}}'
stat -c '%u:%g %a %n' /mnt/user/appdata/lectivane/{config,data,downloads}
```

Haz una copia de seguridad. Corrige solo la carpeta privada indicada si coincide exactamente con el montaje y la ruta no incluye enlaces simbólicos. Evita los cambios recursivos y el modo 777.

```bash
docker stop lectivane &&
chown 1000:1000 /mnt/user/appdata/lectivane/config &&
chmod 0700 /mnt/user/appdata/lectivane/config &&
docker start lectivane
```

**Puerto ocupado**

Comprueba los puertos del NAS a la izquierda de las flechas. Nunca uses las mismas carpetas para dos instancias.

```bash
docker ps --format 'table {{.Names}}\t{{.Ports}}'
ss -ltnp | grep -E ':(8792|8793)[[:space:]]'
```

Si el puerto 8793 está libre, usa `LECTIVANE_NATIVE_PORT=8793` con el Compose oficial o `LECTIVANE_PORT=8793` si tu plantilla de Unraid lee esa variable. Para un puerto fijo, usa `8793:8792`. Mantén el puerto interno 8792. Vuelve a desplegar los servicios y ajusta el proxy HTTPS.

```bash
docker compose config --quiet &&
docker compose up -d --wait &&
docker compose port lectivane 8792
```

</details>

El enlace descarga siempre el archivo Compose de la [última versión estable](https://github.com/Lectivane/lectivane/releases/latest). El archivo indica la versión exacta de la imagen. Necesitas Docker Compose con la opción `--wait`.

```sh
curl -fL https://github.com/Lectivane/lectivane/releases/latest/download/compose.ghcr.yaml -o compose.yaml
docker compose config --quiet
docker compose pull
docker compose up -d --wait
docker compose ps
```

### Terminar la instalación en el navegador

1. En el servidor, ejecuta `docker compose exec lectivane cat /config/setup-code`. Guarda el código en privado. Si has definido `SETUP_TOKEN`, utiliza ese valor.
2. Abre [Lectivane](http://localhost:8792/) en el equipo que ejecuta Docker. Desde otro dispositivo, utiliza la dirección HTTPS que hayas configurado. A partir de la versión 1.8, el asistente también acepta la IP privada y el puerto HTTP publicado en una red de confianza con `COOKIE_SECURE=false`. HTTP envía el código y las contraseñas sin cifrar. Usa HTTPS en redes compartidas.
3. Deja **SQLite** seleccionado para usar la base integrada. Para **PostgreSQL 16+**, introduce el servidor, el puerto, el nombre de la base vacía, el usuario y la contraseña. En una red privada de confianza, el nuevo asistente se conecta por defecto a la base de datos local sin cifrado. Marca **Exigir TLS también en la red local** para verificar el certificado. TLS sigue siendo obligatorio para los servidores remotos.
4. Introduce el código, pulsa **Comprobar y continuar** y vuelve a usarlo para crear la primera cuenta.

<p align="center">
  <a href="https://lectivane.org/es/documentation.html#installer"><img src="docs/github/installation-es.png" width="430" alt="Asistente de Lectivane con SQLite seleccionado y PostgreSQL como alternativa"></a><br>
  <a href="https://lectivane.org/es/documentation.html#installer"><strong>Ver la guía de instalación ilustrada</strong></a>
</p>

> ¿Ya tienes una instalación? Conserva tus volúmenes y tu base. Añade `/config` antes de actualizar desde la versión 1.6. El asistente solo se abre en instalaciones nuevas. No convierte las bases existentes.

### Otras formas de instalación

<details>
<summary>Instalación automática y PostgreSQL externo</summary>

Para omitir el asistente, configura `LECTIVANE_DATABASE_ENGINE=sqlite` o indica una URL de conexión a PostgreSQL. Consulta la [guía de bases de datos y actualización](docs/postgresql.md).

Prepara una base de datos vacía y un usuario exclusivo en tu servidor PostgreSQL. Guarda la URL completa en `/srv/lectivane/secrets/db-url` y permite que el UID 1000 lea el archivo.

**Compose** · Tras ejecutar el comando `curl` anterior, crea `compose.override.yaml` junto a `compose.yaml` antes del primer inicio.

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

Si tu plataforma ya gestiona secretos, `LECTIVANE_DATABASE_URL` admite la URL completa directamente.

</details>

<details>
<summary>Docker sin Compose</summary>

Usa `docker pull ghcr.io/lectivane/lectivane:latest` para obtener la imagen estable actual. El ejemplo siguiente fija una versión concreta. Para el asistente, lee el código con `docker exec lectivane cat /config/setup-code`.

En una terminal POSIX, conserva `.env` y los tres volúmenes con nombre. Si usas un cliente de descargas aparte, añade `--mount type=bind,src=/srv/libros/completados,dst=/incoming,readonly` antes del nombre de la imagen y adapta la ruta del equipo anfitrión.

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
<summary>Instalación sin conexión desde GitHub</summary>

Descarga los seis archivos de la misma [versión](https://github.com/Lectivane/lectivane/releases/tag/v1.9.0-go.1) en una carpeta nueva. Tras comprobar las sumas de verificación, cambia el nombre de `compose.ghcr.yaml` a `compose.yaml` y sigue los pasos del navegador indicados arriba.

1. `sha256sum --check SHA256SUMS`
2. `docker load -i lectivane-1.9.0-go.1-linux-amd64.tar.gz`
3. `docker compose up -d --pull never --wait`

</details>

<details>
<summary>Compilar desde el código fuente</summary>

Con Git y Docker Compose puedes crear la [imagen](Dockerfile) en tu equipo.

```sh
git clone https://github.com/Lectivane/lectivane.git
cd lectivane
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
```

</details>

### Tu primer libro como propietario

La interfaz se inicia en francés. Puedes cambiar el idioma en tu perfil.

**Instalación nueva.** Crea la primera cuenta en el navegador. Será la propietaria del servidor de inmediato, tanto con SQLite como con PostgreSQL. Deja `LECTIVANE_OWNER` vacío.

Añade un EPUB sin DRM que puedas compartir, revisa los datos y confirma la ficha. Abre el libro para probar el lector.

**Servidor existente sin propietario.** Para designar uno, añade `LECTIVANE_OWNER=Camille` al entorno del servicio con el nombre de usuario exacto de un administrador local activo. Vuelve a crear el contenedor con sus volúmenes actuales. Los demás administradores pasan a ser administradores delegados y deben volver a iniciar sesión.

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

- **Red local.** Crea la primera cuenta en el servidor o por HTTPS. El asistente genera el código. En una instalación directa sin asistente ni cuenta preconfigurada, define un `SETUP_TOKEN` privado antes de permitir el acceso por red. Asigna a `BIND_ADDRESS` la IP local del servidor.
- **HTTPS.** Si usas un proxy inverso HTTPS, indica en `LECTIVANE_PUBLIC_URL` la dirección externa HTTPS sin ruta y configura `COOKIE_SECURE=true`.
- **Modo comunitario.** La cuenta conserva el rol de propietario. El propietario gestiona por defecto las descargas externas y puede autorizar a otras cuentas a subir determinados formatos.

Tras editar `.env`, vuelve a crear el contenedor como se indica más arriba. Mantén el archivo en privado. Los ajustes de red y volúmenes se aplican a Compose. Con `docker run`, cambia directamente las opciones de puerto y montaje.

</details>

## Variables de Docker

Compose lee `.env` junto a `compose.yaml` en el host. Un guion indica un valor vacío. Protege los secretos. Con `docker run` define los puertos y montajes directamente.

| Variable | Por defecto | Uso |
| --- | --- | --- |
| `BIND_ADDRESS` | `127.0.0.1` | Dirección del host. `0.0.0.0` escucha en todas las interfaces IPv4. |
| `LECTIVANE_NATIVE_PORT` | `8792` | Puerto publicado en el host. |
| `LECTIVANE_DATABASE_ENGINE` | — | En blanco abre el asistente en instalaciones nuevas. `sqlite` inicia directamente. `postgresql` exige una conexión. |
| `LECTIVANE_DATABASE_URL` | — | URL completa de PostgreSQL 16+. Basta para seleccionar PostgreSQL. Visible para administradores de Docker. |
| `LECTIVANE_DATABASE_URL_FILE` | — | Archivo con la URL montado en modo de solo lectura en el contenedor. Deja vacía la URL directa. |
| `SETUP_TOKEN` | — | Opcional con el asistente. Si se omite, consulta `/config/setup-code`. |
| `LECTIVANE_OWNER` | — | Opcional. Designa a un administrador local en un servidor sin propietario o preconfigura al propietario con un archivo de contraseña. |
| `LECTIVANE_OWNER_PASSWORD_FILE` | — | Archivo montado de la contraseña inicial del propietario. Requiere una base vacía y `LECTIVANE_OWNER`. |
| `TZ` | `Europe/Paris` | Zona horaria IANA para tareas. |
| `LECTIVANE_DEFAULT_LANGUAGE` | `fr` | Idioma inicial de la interfaz. `fr` `en` `es` `it` `pt` |
| `LECTIVANE_PUBLIC_URL` | — | URL HTTPS para enlaces y Kobo, sin ruta. |
| `COOKIE_SECURE` | `false` | Usa `true` tras un proxy HTTPS. |
| `LECTIVANE_LOG_LEVEL` | `info` | Registro del servidor. Elige `debug`, `info`, `warn`, `error` u `off`. |
| `LECTIVANE_LOG_FILE` | `false` | Con `true` y una carpeta privada en `/logs`, guarda registros JSON en un máximo de tres archivos de 10 MiB. |
| `LECTIVANE_COLOR` | `auto` | Colores del título en el terminal. Elige `auto`, `always` o `never`. |

<details>
<summary><strong>Almacenamiento e importación</strong></summary>

El archivo Compose oficial prepara los volúmenes con nombre. Para montar una carpeta del host, usa su ruta absoluta y conserva la ruta del contenedor que figura en la tabla. Monta las descargas terminadas en modo de solo lectura.

**Carpeta privada en Linux y Unraid.** Como `root` en el host, ejecuta `cd /mnt/user/appdata/lectivane` para entrar en la carpeta que contiene `config/`. Ajusta la ruta y comprueba que `config/` sea una carpeta exclusiva de Lectivane sin enlaces simbólicos.

```bash
chown 1000:1000 config/
chmod 700 config/
```

Comprueba con `stat -c '%u:%g %a %n' config/` que el resultado sea `1000:1000 700 config/`. Mantén `/data` en privado y conserva los permisos de uso compartido de `/downloads`. `1000:1000` debe poder escribir en ambas carpetas.

| Compose | Por defecto | En el contenedor | Docker |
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
<summary><strong>Transferencias, correo, caché y red</strong></summary>

| Variable | Por defecto | Uso |
| --- | --- | --- |
| `LECTIVANE_SYNC_MINUTES` | `60` | Intervalo inicial en minutos. 0 para actualización manual o 5–10080. |
| `LECTIVANE_PARALLEL_DOWNLOADS` | `2` | Transferencias simultáneas, 1–8. |
| `LECTIVANE_COVER_CACHE_MAX_MB` | `256` | Caché de portadas, 1–8192 MiB. |
| `LECTIVANE_MAIL_MAX_MB` | `20` | Límite inicial de adjuntos SMTP, 1–100 MiB. |
| `MAX_FILE_MB` | `4096` | Límite por archivo en MiB. |
| `WEB_HOSTS` | — | Hosts web privados permitidos, separados por comas. |
| `USER_AGENT` | `Lectivane/1.0` | Identificador del cliente HTTP. |
| `PROXY_AUTH_SECRET` | — | Solo proxy de confianza. Mínimo 32 bytes. |
| `LECTIVANE_SOURCE_URL` | `ZIP` | Archivo exacto del código en la página de licencia. Vacío en compilaciones locales. |

</details>

<details>
<summary><strong>Servicio opcional · <code>--profile assistant</code></strong></summary>

| Variable | Por defecto | Uso |
| --- | --- | --- |
| `LECTIVANE_MCP_TOKEN` | — | Token de Lectivane para propuestas. |
| `LECTIVANE_AI_URL` | — | URL completa del servicio de chat. |
| `LECTIVANE_AI_MODEL` | — | Nombre del modelo. |
| `LECTIVANE_AI_KEY` | — | Clave API opcional del modelo, distinta del token MCP. |

</details>

<details>
<summary><strong>Variables avanzadas que se pasan explícitamente al contenedor</strong></summary>

| Variable | Por defecto | Uso |
| --- | --- | --- |
| `HOST` | `0.0.0.0` | Dirección de escucha interna. |
| `PORT` | `8792` | Puerto HTTP interno. |
| `LECTIVANE_MANAGER_8_INCOMING_DIR` | — | Ejemplo del responsable 8. Cambia el ID y añade un montaje de solo lectura. |
| `LECTIVANE_MCP_URL` | `http://127.0.0.1:8792/mcp` | Dirección MCP del enlace. |
| `FFMPEG` | `ffmpeg` | Ejecutable FFmpeg. |
| `LECTIVANE_OFFLINE` | — | `1` para pruebas aisladas. La red sigue accesible. |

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
| `config` | `/config` | Configuración privada asociada al volumen de datos |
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

Detén Lectivane con `docker compose stop`. Haz una copia de seguridad de `config`, `data`, `downloads`, el archivo `.env` si existe y las carpetas personalizadas. Conserva los volúmenes al sustituir el contenedor. Tras verificar la copia, ejecuta estos comandos desde la raíz del repositorio.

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
