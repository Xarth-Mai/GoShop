import { useAuthStore } from '../stores/auth'
import router from '../router'
import { useToastStore } from '../stores/toast'

let cachedSignKey = ''

async function getSignKey(): Promise<string> {
  if (cachedSignKey) {
    return cachedSignKey
  }

  const response = await fetch('/api/auth/sign-key')
  if (!response.ok) {
    throw new Error('Failed to fetch request signing key')
  }

  const data = await response.json()
  if (!data.signKey) {
    throw new Error('Missing request signing key')
  }

  cachedSignKey = data.signKey
  return cachedSignKey
}

function generateNonce(): string {
  return crypto.randomUUID()
}

// Calculate HMAC-SHA256 signature using browser native Web Crypto API
async function calculateHMAC(secret: string, message: string): Promise<string> {
  const encoder = new TextEncoder()
  const keyData = encoder.encode(secret)
  const messageData = encoder.encode(message)

  try {
    const cryptoKey = await window.crypto.subtle.importKey(
      'raw',
      keyData,
      { name: 'HMAC', hash: { name: 'SHA-256' } },
      false,
      ['sign']
    )

    const signature = await window.crypto.subtle.sign(
      'HMAC',
      cryptoKey,
      messageData
    )

    return Array.from(new Uint8Array(signature))
      .map(b => b.toString(16).padStart(2, '0'))
      .join('')
  } catch (err) {
    console.error('Front-end signature calculation error:', err)
    return ''
  }
}

/** Paths that should bypass global error interception (bootstrap requests). */
const BYPASS_INTERCEPT = ['/api/auth/sign-key']

function interceptResponseStatus(res: Response, path: string) {
  if (BYPASS_INTERCEPT.includes(path)) {
    return
  }

  if (res.status === 401) {
    const authStore = useAuthStore()
    if (authStore.isLoggedIn) {
      authStore.logout()
      useToastStore().show('登录已过期，请重新登录', 'warning')
      router.push({ name: window.location.pathname.startsWith('/admin') ? 'AdminLogin' : 'Login', query: { redirect: window.location.pathname } })
    }
    return
  }

  if (res.status === 403) {
    useToastStore().show('没有权限执行此操作', 'error')
    return
  }

  if (res.status >= 500) {
    useToastStore().show('服务异常，请稍后重试', 'error')
  }
}

type SignedFetchConfig = {
  timeoutMs?: number
  retry?: boolean
}

// SignedFetch: Native fetch wrapper implementing authorization, rate limiting, sign authentication and replay protection
export async function signedFetch(path: string, options: RequestInit = {}, config: SignedFetchConfig = {}): Promise<Response> {
  const method = (options.method || 'GET').toUpperCase()
  return signedFetchWithTimeout(path, options, config.timeoutMs ?? 10000, config.retry ?? method === 'GET')
}

async function signedFetchWithTimeout(
  path: string,
  options: RequestInit,
  timeoutMs: number,
  shouldRetry: boolean,
  attempt = 1
): Promise<Response> {
  const controller = new AbortController()
  const timer = setTimeout(() => controller.abort(), timeoutMs)
  const abort = () => controller.abort()
  options.signal?.addEventListener('abort', abort, { once: true })

  try {
    const authStore = useAuthStore()

    // Clone options and headers to avoid mutations
    const headers = new Headers(options.headers || {})
    const method = (options.method || 'GET').toUpperCase()

    // 1. JWT Authorization Header
    if (authStore.isLoggedIn && authStore.token) {
      headers.set('Authorization', `Bearer ${authStore.token}`)
    }

    if (options.body && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json')
    }

    // 2. Sign and Nonce Headers for POST, PUT, DELETE write operations
    if (method === 'POST' || method === 'PUT' || method === 'DELETE') {
      const timestamp = Date.now().toString()
      const nonce = generateNonce()
      const bodyStr = options.body ? (typeof options.body === 'string' ? options.body : JSON.stringify(options.body)) : ''

      // Sign message format: timestamp + nonce + path + body
      const message = timestamp + nonce + path + bodyStr
      const signKey = await getSignKey()
      const sign = await calculateHMAC(signKey, message)

      headers.set('X-Timestamp', timestamp)
      headers.set('X-Nonce', nonce)
      headers.set('X-Sign', sign)
    }

    const response = await fetch(path, {
      ...options,
      headers,
      signal: controller.signal
    })
    interceptResponseStatus(response, path)
    return response
  } catch (err) {
    if ((err as { name?: string }).name === 'AbortError' && shouldRetry && attempt < 2) {
      return signedFetchWithTimeout(path, options, timeoutMs, false, attempt + 1)
    }
    throw err
  } finally {
    clearTimeout(timer)
    options.signal?.removeEventListener('abort', abort)
  }
}

// --- Convenience helpers with global error interception ---
// These wrap signedFetch and handle JSON parsing + error codes.
// signedFetch keeps returning Response for backward compatibility.

async function handleResponse<T = any>(res: Response, path: string): Promise<{ ok: boolean; data: T; status: number }> {
  // Don't intercept bootstrap requests
  if (BYPASS_INTERCEPT.includes(path)) {
    const data = res.ok ? await res.json() : null
    return { ok: res.ok, data, status: res.status }
  }

  if (res.status === 401) {
    return { ok: false, data: null as T, status: 401 }
  }

  if (res.status === 403) {
    return { ok: false, data: null as T, status: 403 }
  }

  if (res.status >= 500) {
    return { ok: false, data: null as T, status: res.status }
  }

  const data = await res.json().catch(() => null)
  if (!res.ok && data?.message) {
    const toast = useToastStore()
    toast.show(data.message, 'error')
  }
  return { ok: res.ok, data, status: res.status }
}

export async function apiGet<T = any>(path: string) {
  const res = await signedFetch(path)
  return handleResponse<T>(res, path)
}

export async function apiPost<T = any>(path: string, body?: unknown) {
  const res = await signedFetch(path, {
    method: 'POST',
    body: body != null ? JSON.stringify(body) : undefined
  })
  return handleResponse<T>(res, path)
}

export async function apiPut<T = any>(path: string, body?: unknown) {
  const res = await signedFetch(path, {
    method: 'PUT',
    body: body != null ? JSON.stringify(body) : undefined
  })
  return handleResponse<T>(res, path)
}

export async function apiDelete<T = any>(path: string) {
  const res = await signedFetch(path, { method: 'DELETE' })
  return handleResponse<T>(res, path)
}
