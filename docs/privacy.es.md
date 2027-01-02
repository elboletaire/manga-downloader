# Política de privacidad

Fecha de entrada en vigor: 30 de diciembre de 2026

Esta política cubre las apps de manga downloader: la herramienta de línea de comandos (CLI),
la app de escritorio para Windows, macOS y Linux, y las apps para iOS y Android. La web
mangadownloader.cat tiene su propia sección.

## En resumen

- Las apps no tienen cuentas, anuncios ni informes de errores, y no comunican al proyecto lo que cargas o descargas.
- Las apps piden las páginas directamente a los sitios que cargas. El proyecto no se interpone.
- Tus ajustes y tus descargas se quedan en tu dispositivo.
- La app de escritorio, la CLI y, desde la versión 30.1.0, las apps móviles buscan nuevas versiones, y esas comprobaciones se cuentan para saber cuánta gente usa cada versión. Puedes desactivar la comprobación. Las apps móviles anteriores a la versión 30.1.0 nunca lo hacen.
- El botón *Informar de este problema* de la app abre un formulario de GitHub en tu navegador, y solo cuando lo pulsas. Su sección dice qué recibe GitHub.
- La web usa analíticas sin cookies. Su sección dice qué registra.

## Responsable

El responsable del tratamiento es Òscar Casajuana Alonso, el mantenedor del proyecto. Para
preguntas privadas, escribe a [hello@mangadownloader.cat](mailto:hello@mangadownloader.cat). Los problemas y las preguntas públicas
van a las incidencias de GitHub, como se explica en Contacto.

## Los sitios que cargas

Cargar una serie o descargar capítulos envía peticiones desde tu dispositivo directamente
al sitio que has elegido. Como en cualquier visita a una web, el sitio ve tu dirección IP.

Algunos sitios necesitan un navegador. En escritorio, la CLI y la app los abren en un Chrome,
Chromium, Edge o Brave ya instalado en tu ordenador, con un perfil temporal que se borra al
cerrarse el navegador. Siguen aplicándose la configuración de privacidad del navegador y sus
conexiones con su fabricante. No se envía nada al proyecto. Las apps móviles no pueden usar
estos sitios.

En el caso de MANGA Plus, la primera vez que hace falta, la app registra un dispositivo en la
API de MANGA Plus. El identificador del dispositivo es un valor aleatorio generado en tu dispositivo, que no está ligado a su hardware. MANGA Plus devuelve
un secreto para ese dispositivo, que la app guarda en la carpeta de configuración de tu usuario, donde las
siguientes ejecuciones lo reutilizan.

## Ajustes y descargas

- La app de escritorio guarda sus opciones y preferencias en un archivo `gui.json` en la carpeta de configuración de tu usuario.
- Desde la versión 30, las apps de escritorio y móviles también guardan las últimas 100 series que has cargado (título, enlace y fecha) en `history.json`, junto a `gui.json` (en el móvil, en el almacenamiento privado de la app), para la lista de la caja del enlace. En esa lista puedes quitar una, o todas con *Borrar el historial*.
- Los archivos de biblioteca, `series.yaml` y `series.cache.json`, los usan el modo de biblioteca de la CLI y la pestaña Biblioteca de la app de escritorio. Por defecto, `series.yaml` está en la carpeta de configuración de tu usuario, y `series.cache.json` junto a él.
- La CLI no guarda otros ajustes.
- Las descargas van a la carpeta de salida que elijas. Por defecto, en la app de escritorio es tu carpeta de Descargas y en la CLI, la carpeta desde la que la ejecutas. En iPhone y iPad, la carpeta Documents de la app, visible en la app Archivos. En Android, la carpeta `Download/Manga Downloader` del almacenamiento compartido, visible en el gestor de archivos.
- En móviles, los ajustes de la app se quedan en su almacenamiento privado. La copia de seguridad de Android está desactivada para la app. En iPhone y iPad, las copias de seguridad del dispositivo y de iCloud pueden incluir los datos de la app, sus ajustes y tus descargas, salvo que lo desactives para la app en los ajustes del sistema.
- Las apps no suben tus archivos a ningún sitio.

## Comprobación de actualizaciones

La app de escritorio comprueba si hay una versión nueva al arrancar, y de nuevo cuando vuelves
a activar la comprobación. Desde la versión 30.1.0, las apps de iOS y Android hacen lo mismo, y una
vez más cuando vuelves a la app y ha pasado más de un día desde la última comprobación. La CLI
solo lo hace cuando ejecutas `version` o `--version`. Las versiones de desarrollo nunca lo
hacen, y las apps móviles anteriores a la versión 30.1.0 no comprueban nada ni envían peticiones al
servidor de actualizaciones.

La comprobación envía una petición al servidor de actualizaciones, `releases.mangadownloader.cat`,
que funciona sobre Cloudflare. Contiene:

- el cliente (app o CLI) y su versión;
- tu sistema operativo (Windows, macOS, Linux, iOS o Android) y la arquitectura de tu procesador;
- el ajuste de idioma de la app (English, Español, Català, 日本語 o sistema) y, cuando sigue el del sistema, la configuración regional de tu sistema, como `fr-FR`. La CLI envía la configuración regional del sistema cuando la conoce;
- tu dirección IP, que el servidor recibe como la recibe cualquier servidor web.

El servidor no lee nada más de la petición.

Por cada comprobación, el servidor registra un punto de datos en Workers Analytics Engine de
Cloudflare. Contiene los campos anteriores, la fecha (UTC) y un hash de tu dirección IP. No se
guarda la dirección IP. El hash se calcula con una clave aleatoria que se sustituye al inicio
de cada mes (UTC) y se borra entonces, así que los hashes de meses distintos no pueden
relacionarse. Cuando desaparece la clave de un mes, sus hashes no pueden vincularse a una
persona ni a un dispositivo, así que no hay nada que encontrar, borrar ni entregar. Con una salvedad:
las copias de seguridad de la clave duran unos 30 días más. Analytics Engine conserva los puntos de datos durante tres meses, y
después Cloudflare los borra.

Una vez al día, una tarea del repositorio del proyecto lee esos puntos de datos y publica
totales en la rama pública [`stats-data`](https://github.com/elboletaire/manga-downloader/tree/stats-data). Para cada
día dan el número de comprobaciones y de hashes distintos, en total y por cliente, versión,
sistema operativo, arquitectura del procesador, idioma de la app y configuración regional del
sistema. Un total puede ser de una sola comprobación. Los totales publicados no contienen
hashes ni direcciones IP, y se conservan indefinidamente.

El código del servidor no escribe registros de peticiones, y los registros de Workers están
desactivados. Cloudflare, que aloja el servidor, gestiona la petición como cualquier servidor
web, según la [política de privacidad de Cloudflare](https://www.cloudflare.com/privacypolicy/).

Si el servidor de actualizaciones no responde, la comprobación pregunta directamente a la API de
GitHub. GitHub entonces ve tu dirección IP, según la
[política de privacidad de GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-privacy-statement).

Los detalles completos del servidor están en su [README](https://github.com/elboletaire/manga-downloader/blob/master/worker/README.md).

Para desactivar la comprobación:

- **Apps de escritorio y móviles:** abre Ajustes, ve a Actualizaciones y desactiva *Buscar actualizaciones al abrir la app*. Viene activada por defecto.
- **CLI:** define la variable de entorno `MANGA_DOWNLOADER_NO_UPDATE_CHECK=1`.

Cuando decides instalar una actualización desde la app de escritorio, se descarga desde GitHub el
paquete de la versión y su archivo de sumas de comprobación. No se descarga nada sin esa decisión.

Las apps móviles nunca descargan ni instalan una actualización por su cuenta. En Android, el
aviso enlaza al APK de la versión, que abres para instalarlo (Obtainium también puede hacerlo).
En iPhone y iPad te dice que la actualices en AltStore o SideStore. Una copia instalada desde
AltStore PAL solo recibe el aviso de una versión cuando AltStore PAL ya la tiene.

## Informar de un problema

Las apps de escritorio y móviles tienen un botón *Informar de este problema*, que aparece
cuando una serie no carga o falla un capítulo, e *Informar de un problema* en Ajustes. Nada
de lo que sigue ocurre si no pulsas uno de ellos.

Cuando la app ya sabe que hay una versión nueva, el botón muestra antes el aviso de
actualización. Mostrarlo no hace ninguna petición ni copia nada: lo que sigue ocurre cuando
pulsas *Informar igualmente* en él.

El botón abre en tu navegador el formulario de errores del proyecto en GitHub. El texto que
rellena el formulario va en la dirección de la página: un título con el dominio de la serie y el último error (cuando lo hay), el enlace de la serie (ninguno desde la Biblioteca), la versión de
la app con tu sistema operativo y la arquitectura de tu procesador, y líneas del registro de
la app, que pueden nombrar las series que has cargado y las carpetas donde se guardaron tus
archivos. Por eso GitHub recibe ese texto al abrirse la página, antes de que envíes nada,
junto con tu dirección IP, según la
[política de privacidad de GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-privacy-statement).
En ese texto tu carpeta personal aparece como `~`, y se omiten el usuario y la contraseña que
pueda llevar el enlace.

Cuando la app ha leído la página y ningún sitio compatible coincide con ella, el botón abre
en su lugar el formulario *New site request* del proyecto. Su dirección lleva un título y un
nombre de sitio, ambos el dominio del enlace de la serie, ese enlace sin usuario ni
contraseña, y la versión de la app con tu sistema operativo y la arquitectura de tu
procesador. GitHub recibe ese texto de la misma manera. Este formulario no recibe el
registro, y no se copia nada al portapapeles.

Con el formulario de errores, el botón también copia el registro entero al portapapeles, para pegarlo si el formulario se
abre vacío. Esa copia es el registro tal cual, con la ruta real de tu carpeta personal. No
sale de tu dispositivo si no la pegas.

No se publica nada hasta que envías el formulario, para lo que hace falta una cuenta de
GitHub. Una vez enviada, la incidencia es pública. El botón en sí no envía nada al proyecto.

La CLI no tiene este botón.

## Web

La web mangadownloader.cat es independiente de las apps:

- Está alojada en GitHub Pages y se sirve a través de Cloudflare. Ambos reciben tu dirección IP y los datos de la petición como cualquier servidor web, según la política de privacidad de Cloudflare y la de GitHub.
- AltStore y SideStore, si los usas para instalar la app de iOS, descargan de mangadownloader.cat el archivo de fuente de la app (`altstore.json`, o `altstore-pal.json` en AltStore PAL), y la app en sí de las versiones del proyecto en GitHub. GitHub Pages, Cloudflare y GitHub reciben tu dirección IP en esas peticiones, y esas apps tienen sus propias políticas de privacidad.
- Una instalación con AltStore PAL pasa además por los servidores de AltStore y por Apple, que revisa esa versión y permite que tu dispositivo la instale. Lo que registran depende de sus propias políticas de privacidad. No cambia nada en lo que envía la app.
- Su código pide a la API de GitHub la última versión, así que GitHub recibe también tu dirección IP en esa petición. La respuesta se guarda un rato en el almacenamiento de sesión de tu navegador.
- Guarda tu tema elegido en el almacenamiento local de tu navegador, y el idioma que eliges en la cabecera en una cookie, `md_lang`, que dura un año. Solo sirven para que el sitio los recuerde. No usa ninguna otra cookie.
- Usa PostHog para analíticas sin cookies. PostHog trata los datos para el proyecto. Registra las vistas de página y las salidas de página, con la dirección de la página, la página desde la que llegas y los datos del navegador y del dispositivo. La captura automática, las grabaciones de sesiones y las encuestas están desactivadas, y no se crean perfiles de persona. Los eventos se guardan en la UE. PostHog ve tu dirección IP y puede deducir de ella una ubicación aproximada. Conserva los eventos durante el plazo de retención fijado en la cuenta de PostHog del proyecto. No hay banner de consentimiento, porque las analíticas no guardan nada en tu dispositivo.
- Las páginas del manual y de la política de privacidad no cargan PostHog.

## Base jurídica y transferencias

Los recuentos de la comprobación de actualizaciones y las analíticas de la web se basan en el
interés legítimo del proyecto en saber cuánta gente usa cada versión, en qué sistemas, y cómo
se usa la web (artículo 6.1.f del RGPD). Esto vale para todas las apps que hacen la
comprobación. Viene activada por defecto, y al desactivarla se detienen tanto la comprobación
como sus recuentos.

Cloudflare y GitHub pueden tratar los datos descritos aquí en Estados Unidos y en otros
países. Ambos están certificados en el Marco de Privacidad de Datos UE-EE. UU. y recurren
además a cláusulas contractuales tipo, como explican sus políticas. PostHog guarda las
analíticas de la web en la UE.

## Tus derechos

Puedes pedir acceso a los datos que se guardan sobre ti, y su rectificación, supresión o
limitación. Puedes oponerte a los recuentos de la comprobación de actualizaciones y a las
analíticas de la web; desactivar la comprobación también detiene sus recuentos. También puedes presentar
una reclamación ante la autoridad de control de protección de datos de tu país. Como el servidor
de actualizaciones solo guarda los hashes con sal descritos arriba, normalmente no hay nada
identificable que encontrar. Envía las solicitudes al contacto de abajo.

## Menores

Las apps no recogen datos de nadie a sabiendas, incluidos los menores. No piden datos personales.

## Contacto

Para preguntas privadas, escribe a [hello@mangadownloader.cat](mailto:hello@mangadownloader.cat). Para problemas y preguntas públicas,
abre una incidencia en [GitHub](https://github.com/elboletaire/manga-downloader/issues).

## Cambios

Si esta política cambia, también cambia su fecha de entrada en vigor. Las versiones anteriores
están en el historial del repositorio del proyecto.
