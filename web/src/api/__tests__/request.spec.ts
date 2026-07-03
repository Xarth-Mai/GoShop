import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { signedFetch } from '../request'

vi.mock('../../router', () => ({
  default: { push: vi.fn() }
}))

function abortError() {
  return Object.assign(new Error('aborted'), { name: 'AbortError' })
}

describe('signedFetch timeout', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.resetAllMocks()
    vi.stubGlobal('localStorage', {
      getItem: vi.fn().mockReturnValue(null),
      setItem: vi.fn(),
      removeItem: vi.fn(),
      clear: vi.fn()
    })
    vi.stubGlobal('crypto', {
      randomUUID: vi.fn(() => 'nonce'),
      subtle: {
        importKey: vi.fn().mockResolvedValue({}),
        sign: vi.fn().mockResolvedValue(new Uint8Array([1]).buffer)
      }
    })
    localStorage.clear()
    setActivePinia(createPinia())
  })

  it('retries timed out GET requests once', async () => {
    const fetchMock = vi.fn((_path: string, init?: RequestInit) => {
      if (fetchMock.mock.calls.length === 1) {
        return new Promise<Response>((_resolve, reject) => {
          init?.signal?.addEventListener('abort', () => reject(abortError()))
        })
      }
      return Promise.resolve(new Response('ok'))
    })
    vi.stubGlobal('fetch', fetchMock)

    const responsePromise = signedFetch('/api/cart', {}, { timeoutMs: 1 })
    await vi.advanceTimersByTimeAsync(1)

    await expect(responsePromise).resolves.toBeInstanceOf(Response)
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('does not retry timed out POST requests', async () => {
    const fetchMock = vi.fn((path: string, init?: RequestInit) => {
      if (path === '/api/auth/sign-key') {
        return Promise.resolve(Response.json({ signKey: 'secret' }))
      }
      expect(init?.method).toBe('POST')
      return Promise.reject(abortError())
    })
    vi.stubGlobal('fetch', fetchMock)

    const responsePromise = signedFetch('/api/cart', {
      method: 'POST',
      body: JSON.stringify({ skuId: 1, quantity: 1 })
    }, { timeoutMs: 1 })
    await expect(responsePromise).rejects.toMatchObject({ name: 'AbortError' })
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})
