<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { signedFetch } from '../../api/request'

interface Faults {
  productDelay: boolean
  productError: boolean
  checkoutAmount: boolean
}

const empty = (): Faults => ({ productDelay: false, productError: false, checkoutAmount: false })
const faults = ref<Faults>(empty())
const enabled = ref(false)
const loading = ref(false)
const message = ref('')
const loaded = ref(false)

async function request(method: 'GET' | 'PUT', body?: Faults) {
  loading.value = true
  message.value = ''
  try {
    const res = await signedFetch('/api/admin/engine/test-faults', {
      method,
      ...(body ? { body: JSON.stringify(body) } : {})
    })
    const data = await res.json()
    if (!res.ok) throw new Error(data.message || '操作失败')
    loaded.value = true
    enabled.value = data.enabled
    faults.value = data.faults || empty()
    if (method === 'PUT') message.value = '已保存故障配置'
  } catch (err) {
    message.value = err instanceof Error ? err.message : '操作失败'
  } finally {
    loading.value = false
  }
}

onMounted(() => request('GET'))
</script>

<template>
  <section class="fault-panel" aria-labelledby="fault-heading">
    <div class="panel-header-row">
      <h3 id="fault-heading">测试实验 · Bug 开关</h3>
      <button type="button" class="primary-action" :disabled="loading" @click="request('GET')">刷新状态</button>
    </div>
    <p v-if="!loaded">尚未读取故障状态，请刷新。</p>
    <p v-else-if="!enabled">当前环境未启用测试故障。仅在隔离测试环境启用。</p>
    <template v-else>
      <p>开关对当前隔离环境生效，15 分钟后自动清除。金额错误仅影响结算试算，不修改订单及支付数据。</p>
      <fieldset :disabled="loading" class="fault-options">
        <label><input v-model="faults.productDelay" type="checkbox" /> 商品列表响应延迟（2 秒）</label>
        <label><input v-model="faults.productError" type="checkbox" /> 商品列表 HTTP 500</label>
        <label><input v-model="faults.checkoutAmount" type="checkbox" /> 结算试算金额错误（多 1 元）</label>
      </fieldset>
      <div class="fault-actions">
        <button type="button" class="primary-action" :disabled="loading" @click="request('PUT', faults)">保存开关</button>
        <button type="button" :disabled="loading" @click="request('PUT', empty())">全部关闭</button>
      </div>
    </template>
    <p v-if="message" role="status">{{ message }}</p>
  </section>
</template>

<style scoped>
.fault-panel {
  border-top: 1px solid var(--colors-hairline);
  margin-top: var(--spacing-xl);
  padding-top: var(--spacing-lg);
  display: grid;
  gap: var(--spacing-md);
}
.fault-options { border: 0; padding: 0; display: grid; gap: 12px; }
.fault-options label { display: flex; align-items: center; gap: 8px; }
.fault-actions { display: flex; gap: 12px; flex-wrap: wrap; }
</style>
