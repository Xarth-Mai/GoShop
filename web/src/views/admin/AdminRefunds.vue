<script setup lang="ts">
import { onMounted, ref, watch } from 'vue'
import { signedFetch } from '../../api/request'
import { useToastStore } from '../../stores/toast'

const toast = useToastStore()

interface RefundItem {
  id: number
  skuId: number
  quantity: number
  applyAmount: number
}

interface RefundOrder {
  id: string
  orderId: string
  userId: number
  username?: string
  status: number
  reason: string
  applyAmount: number
  approvedAmount: number
  createdAt: string
  items?: RefundItem[]
}

const refunds = ref<RefundOrder[]>([])
const refundsPage = ref(1)
const refundsTotal = ref(0)
const selectedStatus = ref('applying')
const auditingId = ref('')

const money = (value?: number) => `¥${((value || 0) / 100).toFixed(2)}`
const statusText = (status: number) => status === 10 ? '待审核' : status === 70 ? '已退款' : status === 30 ? '已拒绝' : String(status)

const responseMessage = async (res: Response, fallback: string) => {
  const data = await res.json().catch(() => ({}))
  return data.message || fallback
}

const fetchRefunds = async () => {
  const res = await signedFetch(`/api/admin/refunds?status=${selectedStatus.value}&page=${refundsPage.value}&pageSize=10`)
  if (res.ok) {
    const data = await res.json()
    refunds.value = data.data || []
    refundsTotal.value = data.total || 0
  } else {
    toast.show(await responseMessage(res, '获取退款单失败'), 'error')
  }
}

const auditRefund = async (refund: RefundOrder, action: 'approve' | 'reject') => {
  auditingId.value = refund.id
  const res = await signedFetch(`/api/admin/orders/${refund.orderId}/refund/audit`, {
    method: 'POST',
    body: JSON.stringify({ action })
  })
  auditingId.value = ''
  if (res.ok) {
    toast.show(action === 'approve' ? '退款审核通过' : '退款审核已拒绝', 'success')
    await fetchRefunds()
  } else {
    toast.show(await responseMessage(res, '退款审核失败'), 'error')
  }
}

watch(refundsPage, fetchRefunds)
watch(selectedStatus, () => {
  refundsPage.value = 1
  fetchRefunds()
})
onMounted(fetchRefunds)
</script>

<template>
  <section class="panel">
    <div class="panel-header-row">
      <h2>退款审核台</h2>
    </div>

    <div class="filter-bar">
      <label>状态筛选：</label>
      <select v-model="selectedStatus">
        <option value="applying">待审核</option>
        <option value="refunded">已退款</option>
        <option value="rejected">已拒绝</option>
        <option value="all">全部</option>
      </select>
    </div>

    <table class="admin-table">
      <thead>
        <tr>
          <th>售后单</th>
          <th>订单号</th>
          <th>用户</th>
          <th>金额</th>
          <th>原因</th>
          <th>明细</th>
          <th>状态</th>
          <th>申请时间</th>
          <th>操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="refund in refunds" :key="refund.id">
          <td>{{ refund.id }}</td>
          <td>{{ refund.orderId }}</td>
          <td>{{ refund.username || refund.userId }}</td>
          <td>{{ money(refund.applyAmount) }}</td>
          <td>{{ refund.reason }}</td>
          <td>
            <div v-for="item in refund.items || []" :key="item.id">
              SKU {{ item.skuId }} x {{ item.quantity }} / {{ money(item.applyAmount) }}
            </div>
          </td>
          <td>
            <span v-if="refund.status === 10" class="badge badge-coral">{{ statusText(refund.status) }}</span>
            <span v-else-if="refund.status === 70" class="badge badge-completed">{{ statusText(refund.status) }}</span>
            <span v-else class="badge">{{ statusText(refund.status) }}</span>
          </td>
          <td>{{ new Date(refund.createdAt).toLocaleString() }}</td>
          <td>
            <div v-if="refund.status === 10" class="actions-col">
              <button class="action-btn" :disabled="auditingId === refund.id" @click="auditRefund(refund, 'approve')">通过</button>
              <button class="action-btn-gray" :disabled="auditingId === refund.id" @click="auditRefund(refund, 'reject')">拒绝</button>
            </div>
            <span v-else>-</span>
          </td>
        </tr>
        <tr v-if="refunds.length === 0">
          <td colspan="9" style="text-align: center; color: #888;">暂无退款单</td>
        </tr>
      </tbody>
    </table>

    <div class="pagination" v-if="refundsTotal > 10">
      <button :disabled="refundsPage <= 1" @click="refundsPage--">上一页</button>
      <span>第 {{ refundsPage }} 页 / 共 {{ Math.ceil(refundsTotal / 10) }} 页</span>
      <button :disabled="refundsPage * 10 >= refundsTotal" @click="refundsPage++">下一页</button>
    </div>
  </section>
</template>
