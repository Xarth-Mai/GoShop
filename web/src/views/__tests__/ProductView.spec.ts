import { vi, describe, it, expect, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ProductView from '../ProductView.vue'
import { signedFetch } from '../../api/request'

const mockPush = vi.fn()
vi.mock('vue-router', () => ({
  useRouter: () => ({
    push: mockPush,
    currentRoute: { value: { fullPath: '/product/42' } }
  })
}))

vi.mock('../../api/request', () => ({
  signedFetch: vi.fn()
}))

describe('ProductView.vue', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    vi.stubGlobal('localStorage', {
      getItem: vi.fn().mockReturnValue(null),
      setItem: vi.fn(),
      removeItem: vi.fn(),
      clear: vi.fn(),
    })
    ;(window as any).productCache = {}
    setActivePinia(createPinia())
  })

  it('uses selected seckill SKU stock instead of aggregate metrics stock', async () => {
    vi.mocked(signedFetch).mockImplementation((url) => {
      const path = String(url)
      if (path === '/api/categories' || path === '/api/coupons') {
        return Promise.resolve({ ok: true, json: () => Promise.resolve([]) } as any)
      }
      if (path.startsWith('/api/products/42/reviews')) {
        return Promise.resolve({ ok: true, json: () => Promise.resolve({ data: [], total: 0 }) } as any)
      }
      if (path === '/api/products/42') {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({
            id: 42,
            categoryId: 1,
            name: '秒杀手机',
            subtitle: '',
            description: '',
            mainImage: '/phone.png',
            images: '',
            detailHtml: '',
            status: 1,
            skus: [
              { id: 2, spuId: 42, title: '128G', specs: '', price: 19900, stock: 999, salesVolume: 0 },
              { id: 3, spuId: 42, title: '256G', specs: '', price: 29900, stock: 999, salesVolume: 0 },
            ]
          })
        } as any)
      }
      if (path === '/api/metrics?skuId=2') {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({ metrics: { seckillStock: 253, seckillSkuStock: 81 } })
        } as any)
      }
      if (path === '/api/metrics?skuId=3') {
        return Promise.resolve({
          ok: true,
          json: () => Promise.resolve({ metrics: { seckillStock: 253, seckillSkuStock: 7 } })
        } as any)
      }
      return Promise.reject(new Error(`Unknown url: ${path}`))
    })

    const wrapper = mount(ProductView, { props: { id: '42' } })
    await flushPromises()
    await wrapper.vm.$nextTick()

    expect(signedFetch).toHaveBeenCalledWith('/api/metrics?skuId=2')
    expect(wrapper.text()).toContain('Valkey 缓存余量: 81 件')
    expect(wrapper.text()).not.toContain('Valkey 缓存余量: 253 件')

    const sku256 = wrapper.findAll('button').find(btn => btn.text() === '256G')
    expect(sku256).toBeDefined()
    await sku256!.trigger('click')
    await flushPromises()
    await wrapper.vm.$nextTick()

    expect(signedFetch).toHaveBeenCalledWith('/api/metrics?skuId=3')
    expect(wrapper.text()).toContain('Valkey 缓存余量: 7 件')

    wrapper.unmount()
  })
})
