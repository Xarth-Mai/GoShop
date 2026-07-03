import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useAuthStore } from '../auth'
import { useCartStore, type CartItem } from '../cart'
import { signedFetch } from '../../api/request'

vi.mock('../../api/request', () => ({
  signedFetch: vi.fn()
}))

const localItem: CartItem = {
  skuId: 1,
  spuId: 1,
  spuName: '本地商品',
  skuName: '本地 SKU',
  price: 100,
  quantity: 1,
  image: 'local.jpg'
}

const cloudItem: CartItem = {
  skuId: 2,
  spuId: 2,
  spuName: '云端商品',
  skuName: '云端 SKU',
  price: 200,
  quantity: 2,
  image: 'cloud.jpg'
}

describe('cart store cloud merge', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.stubGlobal('localStorage', {
      getItem: vi.fn().mockReturnValue(null),
      setItem: vi.fn(),
      removeItem: vi.fn(),
      clear: vi.fn()
    })
    localStorage.clear()
    setActivePinia(createPinia())
    useAuthStore().login('u', 'token')
  })

  afterEach(() => {
    vi.useRealTimers()
  })

  it('keeps local-only items when cloud cart is fetched', async () => {
    vi.mocked(signedFetch).mockResolvedValue({
      ok: true,
      json: () => Promise.resolve([cloudItem])
    } as Response)

    const cart = useCartStore()
    cart.items.push(localItem)
    cart.selectedSkuIDs.push(localItem.skuId)

    await cart.fetchCloudCart()

    expect(cart.items.map(item => item.skuId)).toEqual([2, 1])
    expect(cart.selectedSkuIDs).toEqual([2, 1])
  })

  it('does not clear local items on failed cloud response', async () => {
    vi.mocked(signedFetch).mockResolvedValue({ ok: false } as Response)

    const cart = useCartStore()
    cart.items.push(localItem)

    await cart.fetchCloudCart()

    expect(cart.items).toEqual([localItem])
  })

  it('debounces cloud quantity updates', async () => {
    vi.useFakeTimers()
    vi.mocked(signedFetch).mockResolvedValue({ ok: true } as Response)

    const cart = useCartStore()
    cart.items.push({ ...localItem })

    await cart.updateQuantity(1, 2)
    await cart.updateQuantity(1, 3)

    expect(cart.items[0].quantity).toBe(3)
    expect(signedFetch).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(350)

    expect(signedFetch).toHaveBeenCalledTimes(1)
    expect(signedFetch).toHaveBeenCalledWith('/api/cart', {
      method: 'POST',
      body: JSON.stringify({ skuId: 1, quantity: 3 })
    })
  })
})
