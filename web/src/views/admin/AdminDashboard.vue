<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { signedFetch } from '../../api/request'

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

const metrics = ref({
  seckillStock: 0,
  lockStock: 0,
  ordersPaid: 0,
  revenue: '0.00'
})

const dashboardStats = ref({
  ordersCount: 0,
  todayOrdersCount: 0,
  todayRevenue: 0,
  pendingRefundCount: 0,
  topSoldProducts: [] as Array<{ name: string; count: number }>,
  recentOrders: [] as OrderInfo[],
  categorySales: [] as Array<{ name: string; value: number }>
})

const fetchMetrics = async () => {
  const res = await signedFetch('/api/metrics')
  if (res.ok) {
    const data = await res.json()
    metrics.value = data.metrics || metrics.value
  }
}

const fetchDashboardStats = async () => {
  const res = await signedFetch('/api/admin/dashboard/stats')
  if (res.ok) {
    const data = await res.json()
    dashboardStats.value = data
  }
}

onMounted(() => {
  fetchMetrics()
  fetchDashboardStats()
})
</script>

<template>
  <section class="panel">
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
</template>
