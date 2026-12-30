import { reactive, watch } from 'vue'

const queryTheme = new URLSearchParams(location.search).get('theme')
const saved = queryTheme || localStorage.getItem('panel-color-scheme') || 'dark'
const state = reactive({
  dark: saved === 'dark' || (saved === 'auto' && matchMedia('(prefers-color-scheme: dark)').matches),
  taskCount: 0,
  user: { nickname: '管理员', username: 'admin' },
  collapsed: false
})

watch(() => state.dark, (v) => {
  document.documentElement.classList.toggle('dark', v)
  localStorage.setItem('panel-color-scheme', v ? 'dark' : 'light')
}, { immediate: true })

export function useAppStore() {
  return {
    state,
    toggleDark() {
      state.dark = !state.dark
    },
    setDark(v) {
      state.dark = !!v
    },
    setTaskCount(n) {
      state.taskCount = n
    }
  }
}
