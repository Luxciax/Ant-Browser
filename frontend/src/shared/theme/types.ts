// 方案 B+ 8 套暖冷配色主题定义
export type ThemeType =
  | 'apricot'
  | 'latte'
  | 'sandstone'
  | 'espresso'
  | 'nordic'
  | 'mint'
  | 'iris'
  | 'cobalt'

export type ThemeFamily = 'warm' | 'cool'
export type ThemeMode = 'light' | 'dark'

export interface ThemeConfig {
  id: ThemeType
  name: string
  enName: string
  family: ThemeFamily
  mode: ThemeMode
  description: string
  swatches: [string, string, string, string] // [bg, surface, accent, sage]
}

export const themeConfigs: ThemeConfig[] = [
  {
    id: 'apricot',
    name: '杏橙暖纸',
    enName: 'Fish Apricot',
    family: 'warm',
    mode: 'light',
    description: '温暖米白底纸配柔杏橙点缀，贴近 Fish Audio 原生纸感',
    swatches: ['#fbfaf8', '#ffffff', '#dd7938', '#428d68'],
  },
  {
    id: 'latte',
    name: '焦糖奶咖',
    enName: 'Cream Latte',
    family: 'warm',
    mode: 'light',
    description: '温润燕麦奶油底色配焦糖琥珀，长时间盯屏柔和护眼',
    swatches: ['#f6f1e7', '#fffdf9', '#b86830', '#4b8668'],
  },
  {
    id: 'sandstone',
    name: '暖砂陶玫',
    enName: 'Rose Sandstone',
    family: 'warm',
    mode: 'light',
    description: '淡砂白底与柔陶玫瑰主色，轻量精致的工作台层次',
    swatches: ['#faf6f4', '#ffffff', '#c75b64', '#468c74'],
  },
  {
    id: 'espresso',
    name: '暖炭余烬',
    enName: 'Espresso Ember',
    family: 'warm',
    mode: 'dark',
    description: '暖调深焙炭黑与琥珀高光，夜间工作不发冷不刺眼',
    swatches: ['#141312', '#1c1a18', '#ef9b62', '#69bd93'],
  },
  {
    id: 'nordic',
    name: '极简冰雾',
    enName: 'Nordic Mist',
    family: 'cool',
    mode: 'light',
    description: '清透冷白冰雾配钴蓝强调，利落干净的工具感',
    swatches: ['#f4f7fb', '#ffffff', '#356fd8', '#298c72'],
  },
  {
    id: 'mint',
    name: '青瓷薄荷',
    enName: 'Sage Mint',
    family: 'cool',
    mode: 'light',
    description: '淡雅青瓷薄荷底色配松绿主色，清爽安静不疲劳',
    swatches: ['#f3f8f6', '#ffffff', '#26856c', '#2f8e68'],
  },
  {
    id: 'iris',
    name: '暮色星黛',
    enName: 'Iris Slate',
    family: 'cool',
    mode: 'light',
    description: '柔和雾灰紫底配鸢尾靛蓝，现代理性的 studio 气质',
    swatches: ['#f5f5fa', '#ffffff', '#6156cb', '#2d8b78'],
  },
  {
    id: 'cobalt',
    name: '深海曜石',
    enName: 'Midnight Cobalt',
    family: 'cool',
    mode: 'dark',
    description: '深邃曜石蓝黑配电光钴蓝与翡翠绿，冷调暗黑极客风',
    swatches: ['#0e1117', '#151a23', '#679ef8', '#50c49a'],
  },
]

export const DEFAULT_THEME: ThemeType = 'apricot'

const VALID_THEME_SET = new Set<string>(themeConfigs.map((item) => item.id))

export function normalizeThemeId(raw: string | null | undefined): ThemeType {
  if (!raw) return DEFAULT_THEME
  const value = raw.trim().toLowerCase()
  if (VALID_THEME_SET.has(value)) return value as ThemeType
  switch (value) {
    case 'light':
      return 'apricot'
    case 'dark':
      return 'espresso'
    case 'cream':
      return 'latte'
    case 'ocean':
      return 'nordic'
    case 'system':
      if (typeof window !== 'undefined' && window.matchMedia?.('(prefers-color-scheme: dark)').matches) {
        return 'espresso'
      }
      return 'apricot'
    default:
      return DEFAULT_THEME
  }
}

export function getThemeConfig(id: ThemeType): ThemeConfig {
  return themeConfigs.find((item) => item.id === id) || themeConfigs[0]
}
