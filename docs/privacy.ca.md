# Política de privacitat

Data d'entrada en vigor: 4 de desembre de 2026

Aquesta política cobreix les apps de manga downloader: l'eina de línia d'ordres (CLI),
l'app d'escriptori per a Windows, macOS i Linux, i les apps per a iOS i Android.

## En resum

- Sense comptes, sense anuncis, sense analítiques, sense seguiment i sense informes d'errors.
- Les apps demanden les pàgines directament als llocs que carregues. El projecte no s'interposa.
- La teva configuració i les teves descàrregues es queden al teu dispositiu.
- L'app d'escriptori i la CLI busquen versions noves, i ho pots desactivar. Les apps mòbils mai ho fan.

## Els llocs que carregues

Carregar una sèrie o descarregar capítols envia peticions des del teu dispositiu directament
al lloc que has triat. Com en qualsevol visita a una web, el lloc veu la teva adreça IP.

Alguns llocs necessiten un navegador. A escriptori, l'app els obre en un Chrome, Chromium,
Edge o Brave ja instal·lat al teu ordinador. No s'envia res al projecte.
Les apps mòbils no poden executar aquests llocs.

En el cas de MANGA Plus, la primera vegada que cal, l'app registra un dispositiu a l'API de
MANGA Plus i desa el secret que rep a la carpeta de configuració del teu usuari, on les
execucions següents el reutilitzen.

## Configuració i descàrregues

- L'app d'escriptori desa les seves opcions i preferències en un fitxer `gui.json` a la carpeta de configuració del teu usuari.
- La CLI no desa configuració. Escriu els fitxers que descarregues i, en el mode de biblioteca, un `series.cache.json` al costat del teu `series.yaml`.
- Les descàrregues van a la carpeta de sortida que triis. A escriptori, per defecte la teva carpeta de Descàrregues. A l'iPhone i a l'iPad, la carpeta Documents de l'app, visible a l'app Fitxers. A Android, la carpeta `Download/Manga Downloader` de l'emmagatzematge compartit, visible al gestor de fitxers.
- Les apps no pugen els teus fitxers a cap lloc.

## Comprovació d'actualitzacions

L'app d'escriptori comprova si hi ha una versió nova en arrencar. La CLI només ho fa quan
executes `version` o `--version`.

La comprovació envia una petició al servidor d'actualitzacions, `releases.mangadownloader.cat`,
que funciona sobre Cloudflare. Conté:

- el client (app d'escriptori o CLI) i la seva versió;
- el teu sistema operatiu i l'arquitectura del processador;
- el ajust d'idioma de l'app (English, Español, Català, 日本語 o sistema) i, quan segueix el del sistema, la configuració regional del sistema, com `fr-FR`. La CLI envia la configuració regional del sistema quan la coneix;
- la teva adreça IP, que el servidor rep com la rep qualsevol servidor web.

El servidor no llegeix res més de la petició.

Per cada comprovació guarda un registre amb aquests camps, la data (UTC) i un hash de la teva
adreça IP. El hash es calcula amb una clau aleatòria que es substitueix a l'inici de cada mes
(UTC) i s'esborra llavors, de manera que la mateixa IP no es pot relacionar entre mesos.
El servidor no guarda registres de peticions: el seu codi mai escriu peticions ni adreces IP
en un registre. Un límit: la base de dades conserva còpies de seguretat d'un moment concret
durant uns 30 dies, així que el titular del compte del projecte podria restaurar una clau
esborrada en aquest termini.

Si el servidor d'actualitzacions no respon, la comprovació pregunta directament a l'API de
GitHub. GitHub aleshores veu la teva adreça IP, segons la
[política de privacitat de GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-privacy-statement).

Els detalls complets del servidor són al seu [README](../worker/README.md).

Per desactivar la comprovació:

- **App d'escriptori:** obre Configuració, ves a Actualitzacions i desactiva *Cerca actualitzacions en obrir l'app*. Ve activada per defecte.
- **CLI:** defineix la variable d'entorn `MANGA_DOWNLOADER_NO_UPDATE_CHECK=1`.

Quan decideixes instal·lar una actualització des de l'app d'escriptori, es descarrega de GitHub
el paquet de la versió i el seu fitxer de sumes de verificació. No es descarrega res sense
aquesta decisió.

Les apps mòbils no comproven actualitzacions ni envien peticions al servidor d'actualitzacions.
La botiga d'aplicacions les actualitza.

## Web

El web mangadownloader.cat és independent de les apps. Fa servir PostHog per a analítiques sense cookies.

## Contacte

Per a preguntes o problemes, obre una incidència a
[GitHub](https://github.com/elboletaire/manga-downloader/issues).

## Canvis

Si aquesta política canvia, també canvia la seva data d'entrada en vigor. Les versions
anteriors són a l'historial del repositori del projecte.
