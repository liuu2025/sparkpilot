import { computed, readonly, ref } from 'vue'

export type ThemePreference = 'system' | 'light' | 'dark'
export type ResolvedTheme = 'light' | 'dark'

const storageKey = 'sparkpilot-theme'
const preferences: ThemePreference[] = ['system', 'light', 'dark']
const labels: Record<ThemePreference, string> = {
  system: '跟随系统',
  light: '浅色模式',
  dark: '深色模式',
}

const media = window.matchMedia('(prefers-color-scheme: dark)')
const initialPreference = document.documentElement.dataset.themePreference
const preference = ref<ThemePreference>(
  preferences.includes(initialPreference as ThemePreference)
    ? (initialPreference as ThemePreference)
    : 'system',
)
const systemDark = ref(media.matches)
const announcement = ref('')
let announcementTimer = 0

const resolved = computed<ResolvedTheme>(() =>
  preference.value === 'system' ? (systemDark.value ? 'dark' : 'light') : preference.value,
)

function applyTheme() {
  const root = document.documentElement
  root.dataset.themePreference = preference.value
  root.dataset.theme = resolved.value
  const browserScheme = resolved.value === 'light' ? 'only light' : 'dark'
  root.style.colorScheme = browserScheme
  document.querySelector('meta[name="color-scheme"]')?.setAttribute('content', browserScheme)
  document
    .querySelector('meta[name="supported-color-schemes"]')
    ?.setAttribute('content', browserScheme)
  document
    .querySelector('meta[name="theme-color"]')
    ?.setAttribute('content', resolved.value === 'dark' ? '#111522' : '#f6f8fb')
}

function setPreference(next: ThemePreference, announce = true) {
  preference.value = next
  try {
    localStorage.setItem(storageKey, next)
  } catch {
    // Private browsing modes may reject storage; the current page can still switch themes.
  }
  const root = document.documentElement
  root.classList.add('theme-changing')
  applyTheme()
  window.setTimeout(() => root.classList.remove('theme-changing'), 260)
  if (announce) {
    announcement.value = `已切换为${labels[next]}`
    window.clearTimeout(announcementTimer)
    announcementTimer = window.setTimeout(() => (announcement.value = ''), 1600)
  }
}

function cycleTheme() {
  const index = preferences.indexOf(preference.value)
  setPreference(preferences[(index + 1) % preferences.length])
}

const handleSystemTheme = (event: MediaQueryListEvent) => {
  systemDark.value = event.matches
  if (preference.value === 'system') applyTheme()
}
const legacyMedia = media as unknown as {
  addListener: (listener: (event: MediaQueryListEvent) => void) => void
}
if (typeof media.addEventListener === 'function')
  media.addEventListener('change', handleSystemTheme)
else legacyMedia.addListener(handleSystemTheme)
applyTheme()

export function useTheme() {
  return {
    preference: readonly(preference),
    resolved: readonly(resolved),
    announcement: readonly(announcement),
    label: computed(() => labels[preference.value]),
    cycleTheme,
    setPreference,
  }
}
