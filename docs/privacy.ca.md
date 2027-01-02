# Política de privacitat

Data d'entrada en vigor: 30 de desembre de 2026

Aquesta política cobreix les apps de manga downloader: l'eina de línia d'ordres (CLI),
l'app d'escriptori per a Windows, macOS i Linux, i les apps per a iOS i Android. El web
mangadownloader.cat té la seva pròpia secció.

## En resum

- Les apps no tenen comptes, anuncis ni informes d'errors, i no comuniquen al projecte què carregues o descarregues.
- Les apps demanen les pàgines directament als llocs que carregues. El projecte no s'interposa.
- La teva configuració i les teves descàrregues es queden al teu dispositiu.
- L'app d'escriptori, la CLI i, des de la versió 30.1.0, les apps mòbils busquen versions noves, i aquestes comprovacions es compten per saber quanta gent fa servir cada versió. Pots desactivar la comprovació. Les apps mòbils anteriors a la versió 30.1.0 no ho fan mai.
- El botó *Informa d'aquest problema* de l'app obre un formulari de GitHub al teu navegador, i només quan el prems. La seva secció diu què rep GitHub.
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
la comprovació. Des de la versió 30.1.0, les apps d'iOS i Android fan el mateix, i un cop més quan
tornes a l'app i fa més d'un dia de l'última comprovació. La CLI només ho fa quan executes
`version` o `--version`. Les versions de desenvolupament no comproven mai, i les apps mòbils
anteriors a la versió 30.1.0 no comproven res ni envien cap petició al servidor d'actualitzacions.

La comprovació envia una petició al servidor d'actualitzacions, `releases.mangadownloader.cat`,
que funciona sobre Cloudflare. Conté:

- el client (app o CLI) i la seva versió;
- el teu sistema operatiu (Windows, macOS, Linux, iOS o Android) i l'arquitectura del processador;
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

- **Apps d'escriptori i mòbils:** obre Configuració, ves a Actualitzacions i desactiva *Cerca actualitzacions en obrir l'app*. Ve activada per defecte.
- **CLI:** defineix la variable d'entorn `MANGA_DOWNLOADER_NO_UPDATE_CHECK=1`.

Quan decideixes instal·lar una actualització des de l'app d'escriptori, es descarrega de GitHub
el paquet de la versió i el seu fitxer de sumes de verificació. No es descarrega res sense
aquesta decisió.

Les apps mòbils no descarreguen ni instal·len mai cap actualització pel seu compte. A Android,
l'avís enllaça a l'APK de la versió, que obres per instal·lar-lo (Obtainium també ho pot fer).
A l'iPhone i a l'iPad et diu que l'actualitzis a AltStore o SideStore. Una còpia instal·lada
des d'AltStore PAL només rep l'avís d'una versió quan AltStore PAL ja la té.

## Informar d'un problema

Les apps d'escriptori i mòbils tenen un botó *Informa d'aquest problema*, que apareix quan
una sèrie no es carrega o falla un capítol, i *Informa d'un problema* a Configuració. Si no en
prems cap, no passa res del que segueix.

Quan l'app ja sap que hi ha una versió nova, el botó mostra abans l'avís d'actualització.
Mostrar-lo no fa cap petició ni copia res: el que segueix passa quan hi prems
*Informa'n igualment*.

El botó obre al teu navegador el formulari d'errors del projecte a GitHub. El text que omple
el formulari va a l'adreça de la pàgina: un títol amb el domini de la sèrie i l'últim error (quan n'hi ha), l'enllaç de la sèrie (cap des de la Biblioteca), la versió de l'app amb el teu
sistema operatiu i l'arquitectura del processador, i línies del registre de l'app, que poden
anomenar les sèries que has carregat i les carpetes on s'han desat els teus fitxers. Per
això GitHub rep aquest text quan s'obre la pàgina, abans que enviïs res, juntament amb la
teva adreça IP, segons la
[política de privacitat de GitHub](https://docs.github.com/en/site-policy/privacy-policies/github-privacy-statement).
En aquest text la teva carpeta personal hi surt com a `~`, i s'hi ometen l'usuari i la
contrasenya que pugui portar l'enllaç.

Quan l'app ha llegit la pàgina i cap lloc compatible hi coincideix, el botó obre en lloc
seu el formulari *New site request* del projecte. La seva adreça porta un títol i un nom de
lloc, tots dos el domini de l'enllaç de la sèrie, aquest enllaç sense usuari ni contrasenya,
i la versió de l'app amb el teu sistema operatiu i l'arquitectura del processador. GitHub
rep aquest text de la mateixa manera. Aquest formulari no rep el registre, i no es copia res
al porta-retalls.

Amb el formulari d'errors, el botó també copia el registre sencer al porta-retalls, per enganxar-lo si el formulari
s'obre buit. Aquesta còpia és el registre tal com és, amb el camí real de la teva carpeta
personal. No surt del teu dispositiu si no l'enganxes.

No es publica res fins que envies el formulari, i per fer-ho cal un compte de GitHub. Un cop
enviada, la incidència és pública. El botó mateix no envia res al projecte.

La CLI no té aquest botó.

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
l'interès legítim del projecte a saber quanta gent fa servir cada versió, en quins sistemes, i
com es fa servir el web (article 6.1.f de l'RGPD). Això val per a totes les apps que fan la
comprovació. Ve activada per defecte, i en desactivar-la s'aturen tant la comprovació com els
seus recomptes.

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
