<script setup lang="ts">
import { ref, watch, onMounted } from 'vue'
import { signedFetch } from '../../api/request'
import { useToastStore } from '../../stores/toast'

const toast = useToastStore()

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
  isSeckill: boolean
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
  status: 1,
  isSeckill: false
})

const skuForm = ref({
  id: 0,
  title: '',
  specs: '{"规格": ""}',
  price: 0,
  stock: 100
})

const initialSkuForm = ref({
  title: '默认规格',
  specs: '{"规格": "默认"}',
  price: 0,
  stock: 100
})

const responseMessage = async (res: Response, fallback: string) => {
  const data = await res.json().catch(() => ({}))
  return data.message || fallback
}

const fetchProducts = async () => {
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
    status: 1,
    isSeckill: false
  }
  initialSkuForm.value = {
    title: '默认规格',
    specs: '{"规格": "默认"}',
    price: 0,
    stock: 100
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
    status: p.status,
    isSeckill: !!p.isSeckill
  }
  showProductDialog.value = true
}

const saveProduct = async () => {
  if (!productForm.value.name) {
    toast.show('商品名称不能为空', 'warning')
    return
  }
  if (productForm.value.id === 0 && !initialSkuForm.value.title) {
    toast.show('初始规格名称不能为空', 'warning')
    return
  }
  if (productForm.value.id === 0 && initialSkuForm.value.price <= 0) {
    toast.show('初始规格价格必须大于 0', 'warning')
    return
  }
  if (productForm.value.id === 0 && initialSkuForm.value.stock < 0) {
    toast.show('初始规格库存不能小于 0', 'warning')
    return
  }
  const isEdit = productForm.value.id > 0
  const url = isEdit ? `/api/admin/products/${productForm.value.id}` : '/api/admin/products'
  const method = isEdit ? 'PUT' : 'POST'
  const payload = isEdit ? productForm.value : {
    ...productForm.value,
    skus: [initialSkuForm.value]
  }
  const res = await signedFetch(url, {
    method,
    body: JSON.stringify(payload)
  })
  if (res.ok) {
    await res.json().catch(() => ({}))
    toast.show('保存商品成功', 'success')
    showProductDialog.value = false
    await fetchProducts()
  } else {
    toast.show(await responseMessage(res, '保存商品失败'), 'error')
  }
}

const toggleProductStatus = async (p: Spu) => {
  const newStatus = p.status === 1 ? 2 : 1
  const res = await signedFetch(`/api/admin/products/${p.id}/status`, {
    method: 'PUT',
    body: JSON.stringify({ status: newStatus })
  })
  if (res.ok) {
    toast.show('状态更新成功', 'success')
    await fetchProducts()
  } else {
    toast.show('状态更新失败', 'error')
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
    toast.show('规格名称不能为空', 'warning')
    return
  }
  if (skuForm.value.price <= 0) {
    toast.show('规格价格必须大于 0', 'warning')
    return
  }
  if (skuForm.value.stock < 0) {
    toast.show('规格库存不能小于 0', 'warning')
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
    toast.show('保存规格成功', 'success')
    showSkuDialog.value = false
    await fetchProducts()
  } else {
    toast.show(await responseMessage(res, '保存规格失败'), 'error')
  }
}

watch(productsPage, fetchProducts)
onMounted(fetchProducts)
</script>

<template>
  <section class="panel">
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
            <span v-if="p.isSeckill" class="badge badge-coral">秒杀</span>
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
      <div class="form-item checkbox-item">
        <label><input type="checkbox" v-model="productForm.isSeckill" /> 秒杀商品</label>
      </div>
      <div class="form-item">
        <label>描述</label>
        <textarea v-model="productForm.description"></textarea>
      </div>
      <div class="form-item">
        <label>主图图片 URL</label>
        <input type="text" v-model="productForm.mainImage" />
      </div>
      <div v-if="productForm.id === 0" class="sku-inline-box">
        <h4>初始 SKU</h4>
        <div class="form-item">
          <label>规格名称</label>
          <input type="text" v-model="initialSkuForm.title" />
        </div>
        <div class="form-item">
          <label>规格属性 JSON</label>
          <input type="text" v-model="initialSkuForm.specs" />
        </div>
        <div class="form-item">
          <label>价格 (单位：分)</label>
          <input type="number" v-model.number="initialSkuForm.price" />
        </div>
        <div class="form-item">
          <label>初始库存</label>
          <input type="number" v-model.number="initialSkuForm.stock" />
        </div>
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
</template>
