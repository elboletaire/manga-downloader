# Política de privacidad

Fecha de entrada en vigor: 4 de diciembre de 2026

Esta política cubre las apps de manga downloader: la herramienta de línea de comandos (CLI),
la app de escritorio para Windows, macOS y Linux, y las apps para iOS y Android.

## En resumen

- Sin cuentas, sin anuncios, sin analíticas, sin seguimiento y sin informes de errores.
- Las apps piden las páginas directamente a los sitios que cargas. El proyecto no se interpone.
- Tus ajustes y tus descargas se quedan en tu dispositivo.
- La app de escritorio y la CLI buscan nuevas versiones, y puedes desactivarlo. Las apps móviles nunca lo hacen.

## Los sitios que cargas

Cargar una serie o descargar capítulos envía peticiones desde tu dispositivo directamente
al sitio que has elegido. Como en cualquier visita a una web, el sitio ve tu dirección IP.

Algunos sitios necesitan un navegador. En escritorio, la app los abre en un Chrome, Chromium,
Edge o Brave ya instalado en tu ordenador. No se envía nada al proyecto.
Las apps móviles no pueden usar estos sitios.

En el caso de MANGA Plus, la primera vez que hace falta, la app registra un dispositivo en la
API de MANGA Plus y guarda el secreto que recibe en la carpeta de configuración de tu usuario,
donde las siguientes ejecuciones lo reutilizan.

## Ajustes y descargas

- La app de escritorio guarda sus opciones y preferencias en un archivo `gui.json` en la carpeta de configuración de tu usuario.
- La CLI no guarda ajustes. Escribe los archivos que descargas y, en el modo de biblioteca, un `series.cache.json` junto a tu `series.yaml`.
- Las descargas van a la carpeta de salida que elijas. En escritorio, por defecto tu carpeta de Descargas. En iPhone y iPad, la carpeta Documents de la app, visible en la app Archivos. En Android, la carpeta `Download/Manga Downloader` del almacenamiento compartido, visible en el gestor de archivos.
- Las apps no suben tus archivos a ningún sitio.

## Comprobación de actualizaciones

La app de escritorio comprueba si hay una versión nueva al arrancar. La CLI solo lo hace cuando
ejecutas `version` o `--version`.

La comprobación envía una petición al servidor de actualizaciones, `releases.mangadownloader.cat`,
que funciona sobre Cloudflare. Contiene:

- el cliente (app de escritorio o CLI) y su versión;
- tu sistema operativo y la arquitectura de tu procesador;
- el ajuste de idioma de la app (English, Español, Català, 日本語 o sistema) y, cuando sigue el del sistema, la configuración regional de tu sistema, como `fr-FR`. La CLI envía la configuración regional del sistema cuando la conoce;
- tu dirección IP, que el servidor recibe como lo recibe cualquier servidor web.

El servidor no lee nada más de la petición.

Por cada comprobación guarda un registro con esos campos, la fecha (UTC) y un hash de tu
dirección IP. El hash se calcula con una clave aleatoria que se sustituye al inicio de cada mes
(UTC) y se borra entonces, así que la misma IP no puede relacionarse entre meses.
El servidor no guarda registros de peticiones: su código nunca escribe en un registro las
peticiones ni las direcciones IP. Un límite: la base de datos conserva copias de seguridad de
un momento concreto durante unos 30 días, así que el titular de la cuenta del proyecto podría
restaurar una clave borrada en ese plazo.

Si el servidor de actualizaciones no responde, la comprobación pregunta directamente a la API de
GitHub. GitHub entonces ve tu dirección IP, según la
[política de privacidad de GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-privacy-statement).

Los detalles completos del servidor están en su [README](../worker/README.md).

Para desactivar la comprobación:

- **App de escritorio:** abre Ajustes, ve a Actualizaciones y desactiva *Buscar actualizaciones al abrir la app*. Viene activada por defecto.
- **CLI:** define la variable de entorno `MANGA_DOWNLOADER_NO_UPDATE_CHECK=1`.

Cuando decides instalar una actualización desde la app de escritorio, se descarga desde GitHub el
paquete de la versión y su archivo de sumas de comprobación. Nada se descarga sin esa decisión.

Las apps móviles no comprueban actualizaciones ni envían peticiones al servidor de actualizaciones.
La tienda de aplicaciones las actualiza.

## Web

La web mangadownloader.cat es independiente de las apps. Usa PostHog para analíticas sin cookies.

## Contacto

Para preguntas o problemas, abre una incidencia en
[GitHub](https://github.com/elboletaire/manga-downloader/issues).

## Cambios

Si esta política cambia, también cambia su fecha de entrada en vigor. Las versiones anteriores
están en el historial del repositorio del proyecto.
