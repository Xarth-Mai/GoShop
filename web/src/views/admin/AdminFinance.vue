<script setup lang="ts">
import { ref, watch, onMounted } from 'vue'
import { signedFetch } from '../../api/request'

interface ReconRecord {
  type: string
  id: string
  orderId: string
  amount: number
  status: string
  channelTradeNo: string
  createdAt: string
}

const records = ref<ReconRecord[]>([])
const page = ref(1)
const total = ref(0)
const totalPayments = ref(0)
const totalRefunds = ref(0)
const netRevenue = ref(0)
const loading = ref(false)

// Filter parameters
const typeFilter = ref('')
const orderIdFilter = ref('')
const startDateFilter = ref('')
const endDateFilter = ref('')

const fetchFinanceReconciliation = async () => {
  loading.value = true
  try {
    let url = `/api/admin/finance/reconciliation?page=${page.value}&pageSize=10`
    if (typeFilter.value) {
      url += `&type=${typeFilter.value}`
    }
    if (orderIdFilter.value) {
      url += `&orderId=${encodeURIComponent(orderIdFilter.value)}`
    }
    if (startDateFilter.value) {
      url += `&startDate=${startDateFilter.value}`
    }
    if (endDateFilter.value) {
      url += `&endDate=${endDateFilter.value}`
    }

    const res = await signedFetch(url)
    if (res.ok) {
      const data = await res.json()
      records.value = data.records || []
      total.value = data.total || 0
      totalPayments.value = data.totalPayments || 0
      totalRefunds.value = data.totalRefunds || 0
      netRevenue.value = data.netRevenue || 0
    }
  } finally {
    loading.value = false
  }
}

const applyFilters = () => {
  page.value = 1
  fetchFinanceReconciliation()
}

const resetFilters = () => {
  typeFilter.value = ''
  orderIdFilter.value = ''
  startDateFilter.value = ''
  endDateFilter.value = ''
  page.value = 1
  fetchFinanceReconciliation()
}

watch(page, fetchFinanceReconciliation)
onMounted(fetchFinanceReconciliation)
</script>

<template>
  <section class="panel">
    <h2>财务对账</h2>

    <!-- Summary Stats cards -->
    <div class="stats" style="margin-top: 15px; margin-bottom: 25px;">
      <div>
        <span>筛选期收款总额</span>
        <strong style="color: #4caf50;">¥{{ (totalPayments / 100).toFixed(2) }}</strong>
      </div>
      <div>
        <span>筛选期退款总额</span>
        <strong style="color: #f44336;">¥{{ (totalRefunds / 100).toFixed(2) }}</strong>
      </div>
      <div>
        <span>筛选期净收益</span>
        <strong style="color: #2196f3;">¥{{ (netRevenue / 100).toFixed(2) }}</strong>
      </div>
    </div>

    <!-- Filters container -->
    <div class="finance-filters" style="display: flex; flex-wrap: wrap; gap: 15px; background: var(--colors-surface-soft); padding: 15px; border-radius: var(--rounded-md); margin-bottom: 20px; align-items: flex-end;">
      <div class="form-item" style="flex: 1; min-width: 120px; gap: 4px;">
        <label style="font-size: 12px; color: var(--colors-muted);">资金方向</label>
        <select v-model="typeFilter" style="height: 34px; padding: 0 8px; font-size: 13px; border-radius: var(--rounded-xs); border: 1px solid var(--colors-hairline);">
          <option value="">全部方向</option>
          <option value="payment">收款 (+)</option>
          <option value="refund">退款 (-)</option>
        </select>
      </div>
      
      <div class="form-item" style="flex: 2; min-width: 180px; gap: 4px;">
        <label style="font-size: 12px; color: var(--colors-muted);">关联订单号</label>
        <input type="text" v-model="orderIdFilter" placeholder="输入订单号搜索..." style="height: 34px; padding: 0 8px; font-size: 13px; border-radius: var(--rounded-xs); border: 1px solid var(--colors-hairline);" />
      </div>

      <div class="form-item" style="flex: 1.5; min-width: 140px; gap: 4px;">
        <label style="font-size: 12px; color: var(--colors-muted);">开始日期</label>
        <input type="date" v-model="startDateFilter" style="height: 34px; padding: 0 8px; font-size: 13px; border-radius: var(--rounded-xs); border: 1px solid var(--colors-hairline);" />
      </div>

      <div class="form-item" style="flex: 1.5; min-width: 140px; gap: 4px;">
        <label style="font-size: 12px; color: var(--colors-muted);">结束日期</label>
        <input type="date" v-model="endDateFilter" style="height: 34px; padding: 0 8px; font-size: 13px; border-radius: var(--rounded-xs); border: 1px solid var(--colors-hairline);" />
      </div>

      <div style="display: flex; gap: 10px;">
        <button @click="applyFilters" class="action-btn" style="height: 34px; padding: 0 16px;">筛选</button>
        <button @click="resetFilters" class="action-btn-gray" style="height: 34px; padding: 0 16px; background: transparent; border: 1px solid var(--colors-hairline);">重置</button>
      </div>
    </div>

    <!-- Data Table -->
    <div v-if="loading && records.length === 0" style="text-align: center; padding: 30px; color: var(--colors-muted);">
      正在查询账目流水...
    </div>
    
    <div v-else>
      <h3 style="margin-bottom: 10px;">📋 资金对账流水明细</h3>
      <table class="data-table" style="width: 100%; border-collapse: collapse; margin-top: 10px;">
        <thead>
          <tr>
            <th style="text-align: left; padding: 10px;">发生时间</th>
            <th style="text-align: left; padding: 10px;">对账单ID</th>
            <th style="text-align: left; padding: 10px;">关联订单号</th>
            <th style="text-align: center; padding: 10px;">流向类型</th>
            <th style="text-align: right; padding: 10px;">交易金额</th>
            <th style="text-align: left; padding: 10px;">渠道交易号</th>
            <th style="text-align: center; padding: 10px;">状态</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="rec in records" :key="rec.id">
            <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ new Date(rec.createdAt).toLocaleString() }}</td>
            <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ rec.id }}</td>
            <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">
              <router-link :to="`/admin/orders`" style="color: var(--colors-primary); text-decoration: none;">
                {{ rec.orderId }}
              </router-link>
            </td>
            <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center;">
              <span v-if="rec.type === 'payment'" style="color: #4caf50; font-weight: bold;">收款(+)</span>
              <span v-else style="color: #f44336; font-weight: bold;">退款(-)</span>
            </td>
            <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: right; font-weight: bold;">
              ¥{{ (rec.amount / 100).toFixed(2) }}
            </td>
            <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ rec.channelTradeNo || 'N/A' }}</td>
            <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center;">
              <span v-if="rec.status === 'paid' || rec.status === 'success'" style="color: #4caf50;">已完成</span>
              <span v-else style="color: #ff9800;">{{ rec.status }}</span>
            </td>
          </tr>
          <tr v-if="records.length === 0">
            <td colspan="7" style="text-align: center; padding: 25px; color: var(--colors-muted-soft);">暂无对账数据</td>
          </tr>
        </tbody>
      </table>

      <!-- Pagination -->
      <div class="pagination" v-if="total > 10" style="margin-top: 20px;">
        <button :disabled="page <= 1" @click="page--">上一页</button>
        <span>第 {{ page }} 页 / 共 {{ Math.ceil(total / 10) }} 页</span>
        <button :disabled="page * 10 >= total" @click="page++">下一页</button>
      </div>
    </div>
  </section>
</template>
