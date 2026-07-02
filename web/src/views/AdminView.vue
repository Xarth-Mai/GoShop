<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import { signedFetch } from '../api/request'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const metrics = ref({
  seckillStock: 0,
  lockStock: 0,
  ordersPaid: 0,
  revenue: '0.00'
})

const navItems = [
  { path: '/admin/dashboard', label: '总览' },
  { path: '/admin/products', label: '商品' },
  { path: '/admin/orders', label: '订单' },
  { path: '/admin/reviews', label: '评价管理' },
  { path: '/admin/finance', label: '财务对账' },
  { path: '/admin/users', label: '用户' },
  { path: '/admin/settings', label: '设置' }
]

const section = computed(() => {
  const s = route.params.section
  return s ? String(s) : 'dashboard'
})

const logout = () => {
  authStore.logout()
  router.push('/admin/login')
}

const fetchMetrics = async () => {
  const res = await signedFetch('/api/metrics')
  if (res.ok) {
    const data = await res.json()
    metrics.value = data.metrics || metrics.value
  }
}

// ==========================================
// 订单管理
// ==========================================
interface OrderItem {
  id: number
  skuId: number
  price: number
  quantity: number
}

interface OrderInfo {
  id: string
  createdAt: string
  totalAmount: number
  status: number
  receiverName?: string
  receiverPhone?: string
  receiverAddr?: string
  trackingNo?: string
  carrier?: string
  items?: OrderItem[]
}

const orders = ref<OrderInfo[]>([])
const ordersPage = ref(1)
const ordersTotal = ref(0)
const selectedStatusFilter = ref('')
const showShipDialog = ref(false)
const shippingOrderId = ref('')
const shippingCarrier = ref('顺丰速运')
const shippingTrackingNo = ref('')

const fetchOrders = async () => {
  if (section.value !== 'orders') return
  let url = `/api/admin/orders?page=${ordersPage.value}&pageSize=10`
  if (selectedStatusFilter.value !== '') {
    url += `&status=${selectedStatusFilter.value}`
  }
  const res = await signedFetch(url)
  if (res.ok) {
    const data = await res.json()
    orders.value = data.data || []
    ordersTotal.value = data.total || 0
  }
}

const openShipDialog = (orderId: string) => {
  shippingOrderId.value = orderId
  shippingCarrier.value = '顺丰速运'
  shippingTrackingNo.value = 'SF' + Math.floor(Math.random() * 9000000000 + 1000000000)
  showShipDialog.value = true
}

const executeShip = async () => {
  if (!shippingTrackingNo.value || !shippingCarrier.value) {
    alert('请输入物流公司和单号')
    return
  }
  const res = await signedFetch(`/api/admin/orders/${shippingOrderId.value}/ship`, {
    method: 'POST',
    body: JSON.stringify({
      trackingNo: shippingTrackingNo.value,
      carrier: shippingCarrier.value
    })
  })
  if (res.ok) {
    alert('发货成功')
    showShipDialog.value = false
    await fetchOrders()
    await fetchMetrics()
  } else {
    const data = await res.json()
    alert(data.message || '发货失败')
  }
}

// ==========================================
// 商品管理
// ==========================================
interface Sku {
  id: number
  spuId: number
  title: string
  specs: string
  price: number
  stock: number
}

interface Spu {
  id: number
  categoryId: number
  name: string
  subtitle?: string
  description?: string
  mainImage?: string
  images?: string
  detailHtml?: string
  status: number
  skus?: Sku[]
}

const products = ref<Spu[]>([])
const productsPage = ref(1)
const productsTotal = ref(0)
const showProductDialog = ref(false)
const showSkuDialog = ref(false)
const currentSpuId = ref(0)

const productForm = ref({
  id: 0,
  categoryId: 1,
  name: '',
  subtitle: '',
  description: '',
  mainImage: '',
  images: '[]',
  detailHtml: '',
  status: 1
})

const skuForm = ref({
  id: 0,
  title: '',
  specs: '{"规格": ""}',
  price: 0,
  stock: 100
})

const fetchProducts = async () => {
  if (section.value !== 'products') return
  const res = await signedFetch(`/api/admin/products?page=${productsPage.value}&pageSize=10`)
  if (res.ok) {
    const data = await res.json()
    products.value = data.data || []
    productsTotal.value = data.total || 0
  }
}

const openCreateProduct = () => {
  productForm.value = {
    id: 0,
    categoryId: 1,
    name: '',
    subtitle: '',
    description: '',
    mainImage: 'https://images.unsplash.com/photo-1511707171634-5f897ff02aa9?auto=format&fit=crop&w=800&q=80',
    images: '[]',
    detailHtml: '',
    status: 1
  }
  showProductDialog.value = true
}

const openEditProduct = (p: Spu) => {
  productForm.value = {
    id: p.id,
    categoryId: p.categoryId,
    name: p.name,
    subtitle: p.subtitle || '',
    description: p.description || '',
    mainImage: p.mainImage || '',
    images: p.images || '[]',
    detailHtml: p.detailHtml || '',
    status: p.status
  }
  showProductDialog.value = true
}

const saveProduct = async () => {
  if (!productForm.value.name) {
    alert('商品名称不能为空')
    return
  }
  const isEdit = productForm.value.id > 0
  const url = isEdit ? `/api/admin/products/${productForm.value.id}` : '/api/admin/products'
  const method = isEdit ? 'PUT' : 'POST'
  const res = await signedFetch(url, {
    method,
    body: JSON.stringify(productForm.value)
  })
  if (res.ok) {
    alert('保存商品成功')
    showProductDialog.value = false
    await fetchProducts()
  } else {
    alert('保存商品失败')
  }
}

const toggleProductStatus = async (p: Spu) => {
  const newStatus = p.status === 1 ? 2 : 1
  const res = await signedFetch(`/api/admin/products/${p.id}/status`, {
    method: 'PUT',
    body: JSON.stringify({ status: newStatus })
  })
  if (res.ok) {
    alert('状态更新成功')
    await fetchProducts()
  } else {
    alert('状态更新失败')
  }
}

const openCreateSku = (spuId: number) => {
  currentSpuId.value = spuId
  skuForm.value = {
    id: 0,
    title: '',
    specs: '{"规格": ""}',
    price: 0,
    stock: 100
  }
  showSkuDialog.value = true
}

const openEditSku = (spuId: number, s: Sku) => {
  currentSpuId.value = spuId
  skuForm.value = {
    id: s.id,
    title: s.title,
    specs: s.specs,
    price: s.price,
    stock: s.stock
  }
  showSkuDialog.value = true
}

const saveSku = async () => {
  if (!skuForm.value.title) {
    alert('规格名称不能为空')
    return
  }
  const isEdit = skuForm.value.id > 0
  const url = isEdit ? `/api/admin/skus/${skuForm.value.id}` : `/api/admin/products/${currentSpuId.value}/skus`
  const method = isEdit ? 'PUT' : 'POST'
  const res = await signedFetch(url, {
    method,
    body: JSON.stringify(skuForm.value)
  })
  if (res.ok) {
    alert('保存规格成功')
    showSkuDialog.value = false
    await fetchProducts()
  } else {
    alert('保存规格失败')
  }
}

const dashboardStats = ref({
  ordersCount: 0,
  todayOrdersCount: 0,
  todayRevenue: 0,
  pendingRefundCount: 0,
  topSoldProducts: [] as Array<{ name: string, count: number }>,
  recentOrders: [] as OrderInfo[],
  categorySales: [] as Array<{ name: string, value: number }>
})

const fetchDashboardStats = async () => {
  const res = await signedFetch('/api/admin/dashboard/stats')
  if (res.ok) {
    const data = await res.json()
    dashboardStats.value = data
  }
}

// ==========================================
// 评价管理
// ==========================================
interface ReviewInfo {
  id: number
  userId: number
  username: string
  spuId: number
  orderId: string
  rating: number
  comment: string
  images: string
  status: number
  createdAt: string
}

const reviews = ref<ReviewInfo[]>([])
const reviewsPage = ref(1)
const reviewsTotal = ref(0)

const fetchReviews = async () => {
  if (section.value !== 'reviews') return
  const res = await signedFetch(`/api/admin/reviews?page=${reviewsPage.value}&pageSize=10`)
  if (res.ok) {
    const data = await res.json()
    reviews.value = data.data || []
    reviewsTotal.value = data.total || 0
  }
}

const hideReview = async (reviewId: number) => {
  if (!confirm('确定要隐藏/软删除此条评价吗？')) return
  const res = await signedFetch(`/api/admin/reviews/${reviewId}`, {
    method: 'DELETE'
  })
  if (res.ok) {
    alert('操作成功')
    fetchReviews()
  } else {
    const data = await res.json()
    alert(data.message || '操作失败')
  }
}

// ==========================================
// 财务对账
// ==========================================
interface ReconRecord {
  type: string
  id: string
  orderId: string
  amount: number
  status: string
  channelTradeNo: string
  createdAt: string
}

const financeData = ref({
  records: [] as ReconRecord[],
  totalPayments: 0,
  totalRefunds: 0,
  netRevenue: 0
})

const fetchFinanceReconciliation = async () => {
  if (section.value !== 'finance') return
  const res = await signedFetch('/api/admin/finance/reconciliation')
  if (res.ok) {
    const data = await res.json()
    financeData.value = data
  }
}

const loadSectionData = () => {
  if (section.value === 'dashboard') {
    fetchMetrics()
    fetchDashboardStats()
  } else if (section.value === 'orders') {
    fetchOrders()
  } else if (section.value === 'products') {
    fetchProducts()
  } else if (section.value === 'reviews') {
    fetchReviews()
  } else if (section.value === 'finance') {
    fetchFinanceReconciliation()
  }
}

watch(section, loadSectionData)
watch(ordersPage, fetchOrders)
watch(productsPage, fetchProducts)
watch(reviewsPage, fetchReviews)
watch(selectedStatusFilter, () => {
  ordersPage.value = 1
  fetchOrders()
})

onMounted(loadSectionData)
</script>

<template>
  <div class="admin-shell">
    <aside class="admin-sidebar">
      <button class="brand" @click="router.push('/admin/dashboard')">GoShop Admin</button>
      <nav class="admin-nav">
        <router-link v-for="item in navItems" :key="item.path" :to="item.path" class="admin-link">
          {{ item.label }}
        </router-link>
      </nav>
      <button class="logout" @click="logout">退出</button>
    </aside>

    <main class="admin-main">
      <header class="admin-header">
        <div>
          <h1>后台管理</h1>
          <p>{{ authStore.user?.username }} ({{ authStore.user?.role }})</p>
        </div>
        <button class="shop-link" @click="router.push('/')">商城</button>
      </header>

      <!-- 总览 Dashboard -->
      <section v-if="section === 'dashboard'" class="panel">
        <h2>总览</h2>
        <div class="stats">
          <div><span>已支付订单</span><strong>{{ metrics.ordersPaid }}</strong></div>
          <div><span>总销售额</span><strong>¥{{ metrics.revenue }}</strong></div>
          <div><span>今日新增订单</span><strong>{{ dashboardStats.todayOrdersCount }}</strong></div>
          <div><span>今日销售额</span><strong>¥{{ (dashboardStats.todayRevenue / 100).toFixed(2) }}</strong></div>
          <div><span>待处理退款</span><strong>{{ dashboardStats.pendingRefundCount }}</strong></div>
          <div><span>秒杀库存</span><strong>{{ metrics.seckillStock }}</strong></div>
        </div>

        <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 20px; margin-top: 30px;">
          <!-- 热销排行 -->
          <div class="sub-panel" style="background: rgba(255,255,255,0.03); padding: 15px; border-radius: 8px;">
            <h3 style="margin-bottom: 10px;">🔥 热销商品排行</h3>
            <table class="data-table" style="width: 100%; border-collapse: collapse; margin-top: 10px;">
              <thead>
                <tr>
                  <th style="text-align: left; padding: 8px;">商品名称</th>
                  <th style="text-align: right; padding: 8px;">销量</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in dashboardStats.topSoldProducts" :key="item.name">
                  <td style="padding: 8px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ item.name }}</td>
                  <td style="padding: 8px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: right; font-weight: bold;">{{ item.count }}</td>
                </tr>
                <tr v-if="!dashboardStats.topSoldProducts || dashboardStats.topSoldProducts.length === 0">
                  <td colspan="2" style="text-align: center; padding: 15px; color: #888;">暂无销售数据</td>
                </tr>
              </tbody>
            </table>
          </div>

          <!-- 分类销售分布 -->
          <div class="sub-panel" style="background: rgba(255,255,255,0.03); padding: 15px; border-radius: 8px;">
            <h3 style="margin-bottom: 10px;">📊 商品分类销售构成</h3>
            <table class="data-table" style="width: 100%; border-collapse: collapse; margin-top: 10px;">
              <thead>
                <tr>
                  <th style="text-align: left; padding: 8px;">分类名称</th>
                  <th style="text-align: right; padding: 8px;">累计销售额</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in dashboardStats.categorySales" :key="item.name">
                  <td style="padding: 8px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ item.name }}</td>
                  <td style="padding: 8px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: right; font-weight: bold; color: #4caf50;">
                    ¥{{ (item.value / 100).toFixed(2) }}
                  </td>
                </tr>
                <tr v-if="!dashboardStats.categorySales || dashboardStats.categorySales.length === 0">
                  <td colspan="2" style="text-align: center; padding: 15px; color: #888;">暂无分类数据</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>

        <!-- 近期订单 -->
        <div class="sub-panel" style="background: rgba(255,255,255,0.03); padding: 15px; border-radius: 8px; margin-top: 20px;">
          <h3 style="margin-bottom: 10px;">🕒 近期订单流水</h3>
          <table class="data-table" style="width: 100%; border-collapse: collapse; margin-top: 10px;">
            <thead>
              <tr>
                <th style="text-align: left; padding: 8px;">订单号</th>
                <th style="text-align: left; padding: 8px;">下单时间</th>
                <th style="text-align: right; padding: 8px;">金额</th>
                <th style="text-align: center; padding: 8px;">状态</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="order in dashboardStats.recentOrders" :key="order.id">
                <td style="padding: 8px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ order.id }}</td>
                <td style="padding: 8px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ new Date(order.createdAt).toLocaleString() }}</td>
                <td style="padding: 8px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: right; font-weight: bold;">
                  ¥{{ (order.totalAmount / 100).toFixed(2) }}
                </td>
                <td style="padding: 8px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center;">
                  <span :class="'status-badge status-' + order.status">
                    {{ order.status === 10 ? '待支付' : order.status === 20 ? '已支付' : order.status === 30 ? '已发货' : order.status === 50 ? '已完成' : '其他' }}
                  </span>
                </td>
              </tr>
              <tr v-if="!dashboardStats.recentOrders || dashboardStats.recentOrders.length === 0">
                <td colspan="4" style="text-align: center; padding: 15px; color: #888;">暂无订单</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>

      <!-- 订单管理 Orders -->
      <section v-else-if="section === 'orders'" class="panel">
        <div class="panel-header-row">
          <h2>订单管理</h2>
          <button class="primary-action" @click="router.push('/orders')">退款审核台</button>
        </div>

        <div class="filter-bar">
          <label>状态筛选：</label>
          <select v-model="selectedStatusFilter">
            <option value="">全部</option>
            <option value="10">待支付</option>
            <option value="20">已支付</option>
            <option value="30">已发货</option>
            <option value="50">已完成</option>
            <option value="60">已取消</option>
          </select>
        </div>

        <table class="admin-table">
          <thead>
            <tr>
              <th>订单号</th>
              <th>收货信息</th>
              <th>实付金额</th>
              <th>状态</th>
              <th>物流信息</th>
              <th>下单时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="order in orders" :key="order.id">
              <td>{{ order.id }}</td>
              <td>
                <div v-if="order.receiverName">
                  {{ order.receiverName }} ({{ order.receiverPhone }})<br>
                  <small>{{ order.receiverAddr }}</small>
                </div>
              </td>
              <td>¥{{ (order.totalAmount / 100).toFixed(2) }}</td>
              <td>
                <span v-if="order.status === 10" class="badge badge-coral">待支付</span>
                <span v-else-if="order.status === 20" class="badge badge-paid">已支付</span>
                <span v-else-if="order.status === 30" class="badge badge-shipped">已发货</span>
                <span v-else-if="order.status === 50" class="badge badge-completed">已完成</span>
                <span v-else-if="order.status === 60" class="badge badge-cancelled">已取消</span>
                <span v-else class="badge">{{ order.status }}</span>
              </td>
              <td>
                <div v-if="order.trackingNo">
                  {{ order.carrier }}<br>
                  <small>{{ order.trackingNo }}</small>
                </div>
                <span v-else>-</span>
              </td>
              <td>{{ new Date(order.createdAt).toLocaleString() }}</td>
              <td>
                <button v-if="order.status === 20" @click="openShipDialog(order.id)" class="action-btn">发货</button>
                <button @click="router.push(`/orders/${order.id}`)" class="action-btn-gray">详情</button>
              </td>
            </tr>
          </tbody>
        </table>

        <!-- Orders Pagination -->
        <div class="pagination" v-if="ordersTotal > 10">
          <button :disabled="ordersPage <= 1" @click="ordersPage--">上一页</button>
          <span>第 {{ ordersPage }} 页 / 共 {{ Math.ceil(ordersTotal / 10) }} 页</span>
          <button :disabled="ordersPage * 10 >= ordersTotal" @click="ordersPage++">下一页</button>
        </div>
      </section>

      <!-- 商品管理 Products -->
      <section v-else-if="section === 'products'" class="panel">
        <div class="panel-header-row">
          <h2>商品管理</h2>
          <button class="primary-action-btn" @click="openCreateProduct">新增商品</button>
        </div>

        <table class="admin-table">
          <thead>
            <tr>
              <th>ID</th>
              <th>图片</th>
              <th>名称 / 宣传语</th>
              <th>分类</th>
              <th>状态</th>
              <th>SKU 列表 (价格 / 库存)</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="p in products" :key="p.id">
              <td>{{ p.id }}</td>
              <td><img :src="p.mainImage" alt="main" class="p-thumb" /></td>
              <td>
                <strong>{{ p.name }}</strong><br>
                <small>{{ p.subtitle }}</small>
              </td>
              <td>
                <span v-if="p.categoryId === 1">智能手机</span>
                <span v-else-if="p.categoryId === 2">笔记本</span>
                <span v-else-if="p.categoryId === 3">穿戴数码</span>
                <span v-else-if="p.categoryId === 4">智能平板</span>
                <span v-else>其它({{ p.categoryId }})</span>
              </td>
              <td>
                <span v-if="p.status === 1" class="badge badge-completed">已上架</span>
                <span v-else class="badge badge-coral">已下架</span>
              </td>
              <td>
                <div class="skus-list-col">
                  <div v-for="sku in p.skus" :key="sku.id" class="sku-item-row">
                    <span>{{ sku.title }} (¥{{ (sku.price/100).toFixed(2) }} - 库存: {{ sku.stock }})</span>
                    <button @click="openEditSku(p.id, sku)" class="small-btn">编辑</button>
                  </div>
                  <button @click="openCreateSku(p.id)" class="small-btn-add">+ 新增规格</button>
                </div>
              </td>
              <td>
                <div class="actions-col">
                  <button @click="openEditProduct(p)" class="action-btn">编辑</button>
                  <button @click="toggleProductStatus(p)" class="action-btn-gray">
                    {{ p.status === 1 ? '下架' : '上架' }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>

        <!-- Products Pagination -->
        <div class="pagination" v-if="productsTotal > 10">
          <button :disabled="productsPage <= 1" @click="productsPage--">上一页</button>
          <span>第 {{ productsPage }} 页 / 共 {{ Math.ceil(productsTotal / 10) }} 页</span>
          <button :disabled="productsPage * 10 >= productsTotal" @click="productsPage++">下一页</button>
        </div>
      </section>

      <!-- 用户/设置 -->
      <section v-else-if="section === 'users'" class="panel">
        <h2>用户管理</h2>
        <p>用户管理目前仅供只读浏览。可以在数据库查阅详情。</p>
      </section>

      <!-- 评价管理 -->
      <section v-else-if="section === 'reviews'" class="panel">
        <h2>商品评价管理</h2>
        <table class="data-table" style="width: 100%; border-collapse: collapse; margin-top: 15px;">
          <thead>
            <tr>
              <th style="text-align: left; padding: 10px;">ID</th>
              <th style="text-align: left; padding: 10px;">用户</th>
              <th style="text-align: left; padding: 10px;">商品SPU ID</th>
              <th style="text-align: left; padding: 10px;">订单号</th>
              <th style="text-align: center; padding: 10px;">评分</th>
              <th style="text-align: left; padding: 10px;">评语</th>
              <th style="text-align: center; padding: 10px;">状态</th>
              <th style="text-align: center; padding: 10px;">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="r in reviews" :key="r.id">
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.id }}</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.username }} (ID: {{ r.userId }})</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.spuId }}</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.orderId }}</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center; color: #ff9800;">{{ '★'.repeat(r.rating) }}{{ '☆'.repeat(5 - r.rating) }}</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.comment }}</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center;">
                <span v-if="r.status === 1" style="color: #4caf50;">正常显示</span>
                <span v-else style="color: #f44336;">已屏蔽</span>
              </td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center;">
                <button v-if="r.status === 1" @click="hideReview(r.id)" class="action-btn-gray" style="background: #f44336; color: #fff; padding: 4px 8px; border: none; border-radius: 4px; cursor: pointer;">屏蔽</button>
                <span v-else>-</span>
              </td>
            </tr>
            <tr v-if="reviews.length === 0">
              <td colspan="8" style="text-align: center; padding: 20px; color: #888;">暂无商品评价</td>
            </tr>
          </tbody>
        </table>
        <div class="pagination" v-if="reviewsTotal > 10" style="margin-top: 15px;">
          <button :disabled="reviewsPage <= 1" @click="reviewsPage--">上一页</button>
          <span>第 {{ reviewsPage }} 页 / 共 {{ Math.ceil(reviewsTotal / 10) }} 页</span>
          <button :disabled="reviewsPage * 10 >= reviewsTotal" @click="reviewsPage++">下一页</button>
        </div>
      </section>

      <!-- 财务对账 -->
      <section v-else-if="section === 'finance'" class="panel">
        <h2>财务对账</h2>
        <div class="stats" style="margin-top: 15px;">
          <div><span>累计支付总额</span><strong style="color: #4caf50;">¥{{ (financeData.totalPayments / 100).toFixed(2) }}</strong></div>
          <div><span>累计退款总额</span><strong style="color: #f44336;">¥{{ (financeData.totalRefunds / 100).toFixed(2) }}</strong></div>
          <div><span>净营业额</span><strong style="color: #2196f3;">¥{{ (financeData.netRevenue / 100).toFixed(2) }}</strong></div>
        </div>

        <h3 style="margin-top: 25px; margin-bottom: 10px;">📋 资金对账流水明细</h3>
        <table class="data-table" style="width: 100%; border-collapse: collapse; margin-top: 10px;">
          <thead>
            <tr>
              <th style="text-align: left; padding: 10px;">时间</th>
              <th style="text-align: left; padding: 10px;">对账单ID</th>
              <th style="text-align: left; padding: 10px;">关联订单号</th>
              <th style="text-align: center; padding: 10px;">流向类型</th>
              <th style="text-align: right; padding: 10px;">交易金额</th>
              <th style="text-align: left; padding: 10px;">通道交易单号</th>
              <th style="text-align: center; padding: 10px;">状态</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="rec in financeData.records" :key="rec.id">
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ new Date(rec.createdAt).toLocaleString() }}</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ rec.id }}</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ rec.orderId }}</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center;">
                <span v-if="rec.type === 'payment'" style="color: #4caf50; font-weight: bold;">收款(+)</span>
                <span v-else style="color: #f44336; font-weight: bold;">退款(-)</span>
              </td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: right; font-weight: bold;">
                ¥{{ (rec.amount / 100).toFixed(2) }}
              </td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ rec.channelTradeNo || 'N/A' }}</td>
              <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center;">
                <span v-if="rec.status === 'paid' || rec.status === 'success'" style="color: #4caf50;">成功</span>
                <span v-else style="color: #ff9800;">{{ rec.status }}</span>
              </td>
            </tr>
            <tr v-if="!financeData.records || financeData.records.length === 0">
              <td colspan="7" style="text-align: center; padding: 20px; color: #888;">暂无对账数据</td>
            </tr>
          </tbody>
        </table>
      </section>

      <section v-else class="panel">
        <h2>设置</h2>
        <p>当前登录角色权限：{{ authStore.user?.role }}</p>
      </section>
    </main>

    <!-- Logistics Shipping Dialog -->
    <div v-if="showShipDialog" class="dialog-mask">
      <div class="dialog-box">
        <h3>订单发货</h3>
        <div class="form-item">
          <label>物流公司</label>
          <input type="text" v-model="shippingCarrier" />
        </div>
        <div class="form-item">
          <label>快递单号</label>
          <input type="text" v-model="shippingTrackingNo" />
        </div>
        <div class="dialog-actions">
          <button @click="showShipDialog = false">取消</button>
          <button @click="executeShip" class="primary-btn">确认发货</button>
        </div>
      </div>
    </div>

    <!-- Product Create/Edit Dialog -->
    <div v-if="showProductDialog" class="dialog-mask">
      <div class="dialog-box dialog-large">
        <h3>{{ productForm.id > 0 ? '编辑商品' : '新增商品' }}</h3>
        <div class="form-item">
          <label>商品名称</label>
          <input type="text" v-model="productForm.name" />
        </div>
        <div class="form-item">
          <label>宣传短语</label>
          <input type="text" v-model="productForm.subtitle" />
        </div>
        <div class="form-item">
          <label>分类</label>
          <select v-model="productForm.categoryId">
            <option :value="1">智能手机</option>
            <option :value="2">笔记本</option>
            <option :value="3">穿戴数码</option>
            <option :value="4">智能平板</option>
          </select>
        </div>
        <div class="form-item">
          <label>描述</label>
          <textarea v-model="productForm.description"></textarea>
        </div>
        <div class="form-item">
          <label>主图图片 URL</label>
          <input type="text" v-model="productForm.mainImage" />
        </div>
        <div class="dialog-actions">
          <button @click="showProductDialog = false">取消</button>
          <button @click="saveProduct" class="primary-btn">保存</button>
        </div>
      </div>
    </div>

    <!-- Sku Create/Edit Dialog -->
    <div v-if="showSkuDialog" class="dialog-mask">
      <div class="dialog-box">
        <h3>{{ skuForm.id > 0 ? '编辑规格' : '新增规格' }}</h3>
        <div class="form-item">
          <label>规格名称 (如: Sonnet (256GB))</label>
          <input type="text" v-model="skuForm.title" />
        </div>
        <div class="form-item">
          <label>规格属性 JSON (Specs)</label>
          <input type="text" v-model="skuForm.specs" />
        </div>
        <div class="form-item">
          <label>价格 (单位：分)</label>
          <input type="number" v-model.number="skuForm.price" />
        </div>
        <div class="form-item">
          <label>初始库存</label>
          <input type="number" v-model.number="skuForm.stock" />
        </div>
        <div class="dialog-actions">
          <button @click="showSkuDialog = false">取消</button>
          <button @click="saveSku" class="primary-btn">保存</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.admin-shell {
  min-height: 100vh;
  display: grid;
  grid-template-columns: 220px 1fr;
  background: var(--colors-surface-soft);
}

.admin-sidebar {
  display: flex;
  flex-direction: column;
  gap: var(--spacing-md);
  padding: var(--spacing-lg);
  background: var(--colors-ink);
  color: var(--colors-on-dark);
}

.brand,
.logout,
.shop-link,
.primary-action,
.primary-action-btn,
.primary-btn {
  height: 40px;
  border-radius: var(--rounded-md);
  font-weight: 500;
  cursor: pointer;
}

.brand {
  background: transparent;
  color: var(--colors-on-dark);
  text-align: left;
  font-family: var(--font-serif);
  font-size: 20px;
  border: none;
}

.admin-nav {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex: 1;
}

.admin-link {
  padding: 10px 12px;
  border-radius: var(--rounded-md);
  color: var(--colors-muted-soft);
  text-decoration: none;
}

.admin-link:hover,
.admin-link.router-link-active {
  background: var(--colors-surface-dark-elevated);
  color: var(--colors-on-dark);
  text-decoration: none;
}

.logout,
.shop-link {
  background: var(--colors-canvas);
  color: var(--colors-ink);
  border: 1px solid var(--colors-hairline);
}

.admin-main {
  padding: var(--spacing-xl);
}

.admin-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: var(--spacing-lg);
}

.admin-header h1,
.panel h2 {
  font-family: var(--font-sans);
  font-size: 22px;
  font-weight: 600;
}

.admin-header p,
.panel p,
.stats span {
  color: var(--colors-muted);
  font-size: 14px;
}

.panel {
  background: var(--colors-canvas);
  border: 1px solid var(--colors-hairline);
  border-radius: var(--rounded-md);
  padding: var(--spacing-lg);
}

.panel-header-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: var(--spacing-md);
}

.stats {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--spacing-md);
  margin-top: var(--spacing-md);
}

.stats div {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: var(--spacing-md);
  background: var(--colors-surface-soft);
  border-radius: var(--rounded-md);
}

.stats strong {
  font-size: 24px;
  color: var(--colors-ink);
}

.primary-action {
  padding: 0 16px;
  background: var(--colors-primary);
  color: var(--colors-on-primary);
  border: none;
}

.primary-action-btn {
  padding: 0 16px;
  background: var(--colors-ink);
  color: var(--colors-on-dark);
  border: none;
}

.filter-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: var(--spacing-md);
}

.filter-bar select {
  height: 34px;
  border-radius: 4px;
  border: 1px solid var(--colors-hairline);
  padding: 0 8px;
}

.admin-table {
  width: 100%;
  border-collapse: collapse;
  margin-top: var(--spacing-sm);
  font-size: 14px;
}

.admin-table th,
.admin-table td {
  padding: 12px;
  text-align: left;
  border-bottom: 1px solid var(--colors-hairline);
}

.admin-table th {
  font-weight: 600;
  background: var(--colors-surface-soft);
}

.badge {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 12px;
  font-size: 12px;
  font-weight: 500;
}

.badge-coral {
  background: #fef2f2;
  color: #ef4444;
}

.badge-paid {
  background: #ecfdf5;
  color: #10b981;
}

.badge-shipped {
  background: #eff6ff;
  color: #3b82f6;
}

.badge-completed {
  background: #f0fdf4;
  color: #15803d;
}

.badge-cancelled {
  background: #f3f4f6;
  color: #6b7280;
}

.action-btn,
.action-btn-gray,
.small-btn,
.small-btn-add {
  padding: 4px 10px;
  border-radius: 4px;
  font-size: 12px;
  cursor: pointer;
  font-weight: 500;
}

.action-btn {
  background: var(--colors-ink);
  color: var(--colors-on-dark);
  border: none;
}

.action-btn-gray {
  background: var(--colors-surface-soft);
  color: var(--colors-ink);
  border: 1px solid var(--colors-hairline);
}

.small-btn {
  background: transparent;
  border: 1px solid var(--colors-hairline);
  color: var(--colors-muted);
}

.small-btn-add {
  background: transparent;
  border: 1px dashed var(--colors-hairline);
  color: var(--colors-primary);
  width: 100%;
  text-align: center;
}

.p-thumb {
  width: 50px;
  height: 50px;
  object-fit: cover;
  border-radius: 4px;
}

.skus-list-col {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.sku-item-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  background: var(--colors-surface-soft);
  padding: 4px 8px;
  border-radius: 4px;
}

.actions-col {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.pagination {
  display: flex;
  justify-content: center;
  align-items: center;
  gap: 12px;
  margin-top: var(--spacing-lg);
  font-size: 14px;
}

.pagination button {
  height: 32px;
  padding: 0 12px;
  border-radius: 4px;
  border: 1px solid var(--colors-hairline);
  background: var(--colors-canvas);
  cursor: pointer;
}

.pagination button:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

/* Dialog styling */
.dialog-mask {
  position: fixed;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background: rgba(0, 0, 0, 0.4);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
}

.dialog-box {
  background: var(--colors-canvas);
  border-radius: var(--rounded-md);
  padding: var(--spacing-lg);
  width: 400px;
  display: flex;
  flex-direction: column;
  gap: 16px;
  box-shadow: var(--shadow-lg);
}

.dialog-large {
  width: 600px;
}

.form-item {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.form-item label {
  font-size: 13px;
  font-weight: 600;
}

.form-item input,
.form-item select,
.form-item textarea {
  height: 36px;
  border-radius: 4px;
  border: 1px solid var(--colors-hairline);
  padding: 0 8px;
  font-size: 14px;
}

.form-item textarea {
  height: 80px;
  padding: 8px;
  resize: vertical;
}

.dialog-actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 8px;
}

.dialog-actions button {
  height: 36px;
  padding: 0 16px;
  border-radius: 4px;
  border: 1px solid var(--colors-hairline);
  background: transparent;
  cursor: pointer;
}

.dialog-actions .primary-btn {
  background: var(--colors-ink);
  color: var(--colors-on-dark);
  border: none;
}

@media (max-width: 760px) {
  .admin-shell {
    grid-template-columns: 1fr;
  }

  .stats {
    grid-template-columns: 1fr;
  }
}
</style>
