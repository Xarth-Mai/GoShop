import { computed, reactive, ref } from 'vue'

export interface User {
  username: string
  token: string
  role: string
}

const user = ref<User | null>(null)

const getStorage = () => typeof localStorage === 'undefined' ? null : localStorage

// Initialize from localStorage
const storedUser = getStorage()?.getItem('goshop_user')
if (storedUser) {
  try {
    const parsed = JSON.parse(storedUser)
    user.value = {
      username: parsed.username,
      token: parsed.token,
      role: parsed.role || 'user'
    }
  } catch {
    getStorage()?.removeItem('goshop_user')
  }
}

const isLoggedIn = computed(() => user.value !== null)
const token = computed(() => user.value?.token || '')
const isAdmin = computed(() => user.value?.role === 'admin')

function login(username: string, tokenVal: string, role = 'user') {
  user.value = { username, token: tokenVal, role }
  getStorage()?.setItem('goshop_user', JSON.stringify(user.value))
}

function logout() {
  user.value = null
  getStorage()?.removeItem('goshop_user')
}

const authStore = reactive({
  user,
  isLoggedIn,
  isAdmin,
  token,
  login,
  logout
})

export function useAuthStore() {
  return authStore
}
