// The store-safe mock series: every name here is invented, so the app-store screenshots
// (tools/store-shots) show no real site, title, character or group (App Store guideline
// 5.2.3, Google Play's IP policy; see packaging/store/README.md). Keep it that way: never
// add a real series, publisher, site or scanlation group to this file.
import type { Chapter, Platform } from './types';
import type { Lang } from './i18n';

export const STORE_SCENARIOS = ['store-start', 'store-loaded', 'store-running', 'store-done'] as const;

export type StoreScenario = (typeof STORE_SCENARIOS)[number];

/** The scenario each store scenario plays, with the store series in place of the default one */
export const STORE_BASE = {
  'store-start': 'empty',
  'store-loaded': 'loaded',
  'store-running': 'running',
  'store-done': 'done',
} as const satisfies Record<StoreScenario, string>;

export function isStoreScenario(scenario: string): scenario is StoreScenario {
  return (STORE_SCENARIOS as readonly string[]).includes(scenario);
}

export const STORE_URL = 'https://example.com/series/the-cat-of-the-lantern-archive';

/** The series' two invented groups: the first releases every chapter */
export const STORE_GROUPS = ['Mint Leaf', 'Paper Ears'];

const CHAPTERS_PER_VOLUME = 8;

export const STORE_SERIES: Record<Lang, string> = {
  en: 'The Cat of the Lantern Archive',
  es: 'El gato del Archivo de los Faroles',
  ca: "El gat de l'Arxiu dels Fanals",
  ja: 'ランタン書庫の猫',
};

/** Chapters 1-24, in order: three volumes of eight */
export const STORE_TITLES: Record<Lang, string[]> = {
  en: [
    'The Cat Behind the Counter',
    'A Lantern for Every Shelf',
    'The Book That Purred',
    'Ink on the Whiskers',
    'Closing Time Visitors',
    'The Borrowed Umbrella',
    'Tea Among the Atlases',
    'A Map with No North',
    'The Girl Who Returned a Star',
    'Footnotes in the Dark',
    'The Violet Bookmark',
    'Rain on the Reading Room',
    "The Apprentice's First Key",
    'Letters Never Shelved',
    'A Door Between Pages',
    'The Mint Garden Upstairs',
    'Overdue by a Hundred Years',
    'The Paper Boat Festival',
    'Whispers in the Catalogue',
    "The Lamplighter's Promise",
    'A Shelf for Lost Things',
    'The Last Unwritten Page',
    'Moonlight Inventory',
    'The Archive Opens at Dusk',
  ],
  es: [
    'El gato tras el mostrador',
    'Un farol para cada estante',
    'El libro que ronroneaba',
    'Tinta en los bigotes',
    'Visitas a la hora de cerrar',
    'El paraguas prestado',
    'Té entre los atlas',
    'Un mapa sin norte',
    'La niña que devolvió una estrella',
    'Notas al pie en la oscuridad',
    'El marcapáginas violeta',
    'Lluvia sobre la sala de lectura',
    'La primera llave de la aprendiz',
    'Cartas nunca archivadas',
    'Una puerta entre páginas',
    'El jardín de menta del piso de arriba',
    'Cien años de retraso',
    'El festival de los barcos de papel',
    'Susurros en el catálogo',
    'La promesa del farolero',
    'Un estante para las cosas perdidas',
    'La última página sin escribir',
    'Inventario a la luz de la luna',
    'El archivo abre al anochecer',
  ],
  ca: [
    'El gat de darrere el taulell',
    'Un fanal per a cada prestatge',
    'El llibre que roncava',
    'Tinta als bigotis',
    "Visites a l'hora de tancar",
    'El paraigua deixat',
    'Te entre els atles',
    'Un mapa sense nord',
    'La nena que va tornar una estrella',
    'Notes al peu a les fosques',
    'El punt de llibre violeta',
    'Pluja sobre la sala de lectura',
    "La primera clau de l'aprenenta",
    'Cartes mai arxivades',
    'Una porta entre pàgines',
    'El jardí de menta del pis de dalt',
    'Cent anys de retard',
    'El festival dels vaixells de paper',
    'Xiuxiueigs al catàleg',
    'La promesa del fanaler',
    'Un prestatge per a les coses perdudes',
    "L'última pàgina per escriure",
    'Inventari a la llum de la lluna',
    "L'arxiu obre al capvespre",
  ],
  ja: [
    'カウンターの奥の猫',
    'すべての棚にランタンを',
    '喉を鳴らす本',
    'ひげについたインク',
    '閉館間際の客',
    '借りた傘',
    '地図帳に囲まれたお茶',
    '北のない地図',
    '星を返しにきた少女',
    '暗がりの脚注',
    'すみれ色のしおり',
    '閲覧室に降る雨',
    '見習いの最初の鍵',
    '棚に並ばなかった手紙',
    'ページの間の扉',
    '二階のミントの庭',
    '百年の延滞',
    '紙の舟まつり',
    '目録のささやき',
    '点灯夫の約束',
    '失くしものの棚',
    '最後の白いページ',
    '月明かりの棚卸し',
    '書庫は夕暮れに開く',
  ],
};

/** The store series' listing in a language: every chapter by the first group, once */
export function storeChapters(lang: Lang): Chapter[] {
  return STORE_TITLES[lang].map((title, index) => ({
    index,
    number: index + 1,
    title,
    language: '',
    group: STORE_GROUPS[0],
    volume: Math.floor(index / CHAPTERS_PER_VOLUME) + 1,
    locked: false,
  }));
}

/** The folder each phone saves to by default, as store.go's mobileOutputDir gives it on a device */
export function storeOutputDir(platform: Platform): string | undefined {
  if (platform === 'android') return '/storage/emulated/0/Download/Manga Downloader';
  if (platform === 'ios') return '/var/mobile/Containers/Data/Application/6F2C41D8-93AB-4E07-B1D5-0A7E5C3F9B24/Documents';
  return undefined;
}
