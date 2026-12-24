# Política de privacitat

Data d'entrada en vigor: 23 de desembre de 2026

Aquesta política cobreix les apps de manga downloader: l'eina de línia d'ordres (CLI),
l'app d'escriptori per a Windows, macOS i Linux, i les apps per a iOS i Android. El web
mangadownloader.cat té la seva pròpia secció.

## En resum

- Les apps no tenen comptes, anuncis ni informes d'errors, i no comuniquen al projecte què carregues o descarregues.
- Les apps demanen les pàgines directament als llocs que carregues. El projecte no s'interposa.
- La teva configuració i les teves descàrregues es queden al teu dispositiu.
- L'app d'escriptori i la CLI busquen versions noves, i aquestes comprovacions es compten per saber quanta gent fa servir cada versió. Pots desactivar la comprovació. Les apps mòbils no ho fan mai, així que no tenen cap analítica.
- El web fa servir analítiques sense cookies. La seva secció diu què registra.

## Responsable

El responsable del tractament és Òscar Casajuana Alonso, el mantenidor del projecte. Per a
preguntes privades, escriu a [hello@mangadownloader.cat](mailto:hello@mangadownloader.cat). Els problemes i les preguntes públiques
van a les incidències de GitHub, tal com s'explica a Contacte.

## Els llocs que carregues

Carregar una sèrie o descarregar capítols envia peticions des del teu dispositiu directament
al lloc que has triat. Com en qualsevol visita a un web, el lloc veu la teva adreça IP.

Alguns llocs necessiten un navegador. A escriptori, la CLI i l'app els obren en un Chrome,
Chromium, Edge o Brave ja instal·lat al teu ordinador, amb un perfil temporal que s'esborra en
tancar el navegador. Continuen aplicant-se la configuració de privacitat del navegador i les
seves connexions amb el fabricant. No s'envia res al projecte. Les apps mòbils no poden
fer servir aquests llocs.

En el cas de MANGA Plus, la primera vegada que cal, l'app registra un dispositiu a l'API de
MANGA Plus. L'identificador del dispositiu és un valor aleatori generat al teu dispositiu, que no està lligat al seu maquinari. MANGA Plus retorna un secret
per a aquest dispositiu, que l'app desa a la carpeta de configuració del teu usuari, on les execucions
següents el reutilitzen.

## Configuració i descàrregues

- L'app d'escriptori desa les seves opcions i preferències en un fitxer `gui.json` a la carpeta de configuració del teu usuari.
- Des de la versió 30, les apps d'escriptori i de mòbil també desen les últimes 100 sèries que has carregat (títol, enllaç i data) a `history.json`, al costat de `gui.json` (al mòbil, a l'emmagatzematge privat de l'app), per a la llista de la caixa de l'enllaç. En aquesta llista en pots treure una, o totes amb *Esborra l'historial*.
- Els fitxers de biblioteca, `series.yaml` i `series.cache.json`, els fan servir el mode de biblioteca de la CLI i la pestanya Biblioteca de l'app d'escriptori. Per defecte, `series.yaml` és a la carpeta de configuració del teu usuari, i `series.cache.json` és al costat.
- La CLI no desa cap altra configuració.
- Les descàrregues van a la carpeta de sortida que triis. Per defecte, a l'app d'escriptori és la teva carpeta de Descàrregues i a la CLI, la carpeta des d'on l'executes. A l'iPhone i a l'iPad, la carpeta Documents de l'app, visible a l'app Fitxers. A Android, la carpeta `Download/Manga Downloader` de l'emmagatzematge compartit, visible al gestor de fitxers.
- Als mòbils, la configuració de l'app es queda al seu emmagatzematge privat. La còpia de seguretat d'Android està desactivada per a l'app. A l'iPhone i a l'iPad, les còpies de seguretat del dispositiu i d'iCloud poden incloure les dades de l'app, la seva configuració i les teves descàrregues, tret que ho desactivis per a l'app a la configuració del sistema.
- Les apps no pugen els teus fitxers enlloc.

## Comprovació d'actualitzacions

L'app d'escriptori comprova si hi ha una versió nova en arrencar, i de nou quan tornes a activar
la comprovació. La CLI només ho fa quan executes `version` o `--version`. Les versions de
desenvolupament no comproven mai.

La comprovació envia una petició al servidor d'actualitzacions, `releases.mangadownloader.cat`,
que funciona sobre Cloudflare. Conté:

- el client (app d'escriptori o CLI) i la seva versió;
- el teu sistema operatiu i l'arquitectura del processador;
- l'idioma configurat a l'app (English, Español, Català, 日本語 o sistema) i, quan segueix el del sistema, la configuració regional del sistema, com `fr-FR`. La CLI envia la configuració regional del sistema quan la coneix;
- la teva adreça IP, que el servidor rep com la rep qualsevol servidor web.

El servidor no llegeix res més de la petició.

Per cada comprovació, el servidor registra un punt de dades a Workers Analytics Engine de
Cloudflare. Conté els camps anteriors, la data (UTC) i un hash de la teva adreça IP. No
s'emmagatzema l'adreça IP. El hash es calcula amb una clau aleatòria que se substitueix a
l'inici de cada mes (UTC) i s'esborra llavors, de manera que els hashes de mesos diferents no
es poden relacionar. Quan desapareix la clau d'un mes, els seus hashes no es poden vincular a
una persona ni a un dispositiu, així que no hi ha res a trobar, esborrar ni lliurar. Amb una excepció:
les còpies de seguretat de la clau duren uns 30 dies més. Analytics Engine conserva els punts de dades durant tres mesos, i després
Cloudflare els esborra.

Un cop al dia, una tasca del repositori del projecte llegeix aquests punts de dades i publica
totals a la branca pública [`stats-data`](https://github.com/elboletaire/manga-downloader/tree/stats-data). Per a
cada dia donen el nombre de comprovacions i de hashes diferents, en total i per client, versió,
sistema operatiu, arquitectura del processador, idioma de l'app i configuració regional del
sistema. Un total pot ser d'una sola comprovació. Els totals publicats no contenen hashes ni
adreces IP, i es conserven indefinidament.

El codi del servidor no escriu registres de peticions, i els registres de Workers estan
desactivats. Cloudflare, que allotja el servidor, gestiona la petició com qualsevol servidor
web, segons la [política de privacitat de Cloudflare](https://www.cloudflare.com/privacypolicy/).

Si el servidor d'actualitzacions no respon, la comprovació pregunta directament a l'API de
GitHub. GitHub aleshores veu la teva adreça IP, segons la
[política de privacitat de GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-privacy-statement).

Els detalls complets del servidor són al seu [README](https://github.com/elboletaire/manga-downloader/blob/master/worker/README.md).

Per desactivar la comprovació:

- **App d'escriptori:** obre Configuració, ves a Actualitzacions i desactiva *Cerca actualitzacions en obrir l'app*. Ve activada per defecte.
- **CLI:** defineix la variable d'entorn `MANGA_DOWNLOADER_NO_UPDATE_CHECK=1`.
- **Instal·lador del Windows (en anglès):** en una instal·lació nova, desmarca *Check for new versions when the app starts (you can change this later in Settings)* a la seva pàgina Privacy, o executa'l amb `/NOUPDATECHECK` (afegeix-hi `/S` per a una instal·lació silenciosa). L'instal·lador executa llavors l'app amb `--disable-update-check`, que desa la configuració i surt.

Quan decideixes instal·lar una actualització des de l'app d'escriptori, es descarrega de GitHub
el paquet de la versió i el seu fitxer de sumes de verificació. No es descarrega res sense
aquesta decisió.

Al Windows, l'instal·lador descarrega de Microsoft l'entorn d'execució WebView2 si el teu sistema no el té, i l'app també si n'acceptes l'oferta en obrir-la per primera vegada, d'acord amb la [declaració de privacitat de Microsoft](https://privacy.microsoft.com/privacystatement).

Les apps mòbils no comproven actualitzacions ni envien peticions al servidor d'actualitzacions.
Instal·les un APK més nou des de la pàgina de versions (o amb Obtainium), o
actualitzes l'app d'iOS amb AltStore o SideStore.

## Web

El web mangadownloader.cat és independent de les apps:

- Està allotjat a GitHub Pages i se serveix a través de Cloudflare. Tots dos reben la teva adreça IP i les dades de la petició com qualsevol servidor web, segons la política de privacitat de Cloudflare i la de GitHub.
- AltStore i SideStore, si les fas servir per instal·lar l'app d'iOS, descarreguen de mangadownloader.cat el fitxer de font de l'app (`altstore.json`, o `altstore-pal.json` a AltStore PAL), i l'app mateixa de les versions del projecte a GitHub. GitHub Pages, Cloudflare i GitHub reben la teva adreça IP en aquestes peticions, i aquestes apps tenen les seves pròpies polítiques de privacitat.
- Una instal·lació amb AltStore PAL passa també pels servidors d'AltStore i per Apple, que revisa aquella versió i permet que el teu dispositiu la instal·li. El que registren depèn de les seves pròpies polítiques de privacitat. No canvia res del que envia l'app.
- El seu codi demana a l'API de GitHub la darrera versió, així que GitHub rep també la teva adreça IP en aquesta petició. La resposta es guarda una estona a l'emmagatzematge de sessió del teu navegador.
- Guarda el teu tema triat a l'emmagatzematge local del navegador, i l'idioma que tries a la capçalera en una cookie, `md_lang`, que dura un any. Només serveixen perquè el lloc els recordi. No fa servir cap altra cookie.
- Fa servir PostHog per a analítiques sense cookies. PostHog tracta les dades per al projecte. Registra les visualitzacions de pàgina i les sortides de pàgina, amb l'adreça de la pàgina, la pàgina des d'on arribes i les dades del navegador i del dispositiu. La captura automàtica, les gravacions de sessions i les enquestes estan desactivades, i no es creen perfils de persona. Els esdeveniments es guarden a la UE. PostHog veu la teva adreça IP i pot deduir-ne una ubicació aproximada. Conserva els esdeveniments durant el termini de retenció fixat al compte de PostHog del projecte. No hi ha cap avís de consentiment, perquè les analítiques no emmagatzemen res al teu dispositiu.
- Les pàgines del manual i de la política de privacitat no carreguen PostHog.

## Base jurídica i transferències

Els recomptes de la comprovació d'actualitzacions i les analítiques del web es basen en
l'interès legítim del projecte a saber quanta gent fa servir cada versió i com es fa servir el
web (article 6.1.f de l'RGPD).

Cloudflare i GitHub poden tractar les dades descrites aquí als Estats Units i en altres
països. Tots dos estan certificats en el Marc de Privacitat de Dades UE-EUA i, a més, recorren
a clàusules contractuals tipus, com expliquen les seves polítiques. PostHog guarda les
analítiques del web a la UE.

## Els teus drets

Pots demanar accés a les dades que es guarden sobre tu, i la seva rectificació, supressió o
limitació. Pots oposar-te als recomptes de la comprovació d'actualitzacions i a les analítiques
del web; desactivar la comprovació també n'atura els recomptes. També pots presentar
una reclamació davant l'autoritat de control de protecció de dades del teu país. Com que el
servidor d'actualitzacions només guarda els hashes amb sal descrits més amunt, normalment no hi
ha res identificable a trobar. Envia les sol·licituds al contacte de sota.

## Menors

Les apps no recullen intencionadament dades de ningú, tampoc de menors. No demanen dades personals.

## Contacte

Per a preguntes privades, escriu a [hello@mangadownloader.cat](mailto:hello@mangadownloader.cat).  Per a problemes i preguntes públiques,
obre una incidència a [GitHub](https://github.com/elboletaire/manga-downloader/issues).

## Canvis

Si aquesta política canvia, també canvia la seva data d'entrada en vigor. Les versions
anteriors són a l'historial del repositori del projecte.
