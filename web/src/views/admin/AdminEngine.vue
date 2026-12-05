<script setup lang="ts">
import { ref, onMounted } from 'vue'
import { signedFetch } from '../../api/request'
import TestFaultPanel from '../../components/admin/TestFaultPanel.vue'

interface LogItem {
  time: string
  type: string
  msg: string
}

interface PendingOrder {
  id?: string
  orderId?: string
  status?: number
}

const metrics = ref({
  seckillStock: 0,
  lockStock: 0
})
const logs = ref<LogItem[]>([])
const pendingOrders = ref<PendingOrder[]>([])

const fetchEngineMetrics = async () => {
  const res = await signedFetch('/api/admin/engine/metrics')
  if (res.ok) {
    const data = await res.json()
    metrics.value = { ...metrics.value, ...(data.metrics || {}) }
    logs.value = data.logs || []
    pendingOrders.value = data.pendingOrders || []
  }
}

onMounted(fetchEngineMetrics)
</script>

<template>
  <section class="panel">
    <div class="panel-header-row">
      <h2>技术引擎</h2>
      <button class="primary-action" @click="fetchEngineMetrics">刷新</button>
    </div>

    <div class="stats">
      <div><span>秒杀库存</span><strong>{{ metrics.seckillStock }}</strong></div>
      <div><span>锁库存</span><strong>{{ metrics.lockStock }}</strong></div>
    </div>

    <div class="engine-grid">
      <div>
        <h3>秒杀日志</h3>
        <table class="admin-table">
          <thead>
            <tr>
              <th>时间</th>
              <th>类型</th>
              <th>内容</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(log, index) in logs" :key="index">
              <td>{{ log.time }}</td>
              <td>{{ log.type }}</td>
              <td>{{ log.msg }}</td>
            </tr>
            <tr v-if="logs.length === 0">
              <td colspan="3" style="text-align: center; color: #888;">暂无日志</td>
            </tr>
          </tbody>
        </table>
      </div>

      <div>
        <h3>待支付锁单列表</h3>
        <table class="admin-table">
          <thead>
            <tr>
              <th>订单号</th>
              <th>状态</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(order, index) in pendingOrders" :key="order.id || order.orderId || index">
              <td>{{ order.id || order.orderId || '-' }}</td>
              <td>{{ order.status || '-' }}</td>
            </tr>
            <tr v-if="pendingOrders.length === 0">
              <td colspan="2" style="text-align: center; color: #888;">暂无锁单</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    <TestFaultPanel />
  </section>
</template>

<style scoped>
.engine-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--spacing-lg);
  margin-top: var(--spacing-lg);
}

@media (max-width: 900px) {
  .engine-grid {
    grid-template-columns: 1fr;
  }
}
</style>
