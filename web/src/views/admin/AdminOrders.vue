<script setup lang="ts">
import { ref, watch, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { signedFetch } from '../../api/request'
import { useToastStore } from '../../stores/toast'

const toast = useToastStore()

const router = useRouter()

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
    toast.show('请输入物流公司和单号', 'warning')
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
    toast.show('发货成功', 'success')
    showShipDialog.value = false
    await fetchOrders()
  } else {
    const data = await res.json().catch(() => ({}))
    toast.show(data.message || '发货失败', 'error')
  }
}

watch(ordersPage, fetchOrders)
watch(selectedStatusFilter, () => {
  ordersPage.value = 1
  fetchOrders()
})

onMounted(fetchOrders)
</script>

<template>
  <section class="panel">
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
</template>
