<script setup lang="ts">
import { ref } from 'vue'
import { signedFetch } from '../api/request'
import { useAuthStore } from '../stores/auth'
import Button from './ui/Button.vue'

interface Recommendation {
  id: number
  name: string
  subtitle: string
  price: number
  reason: string
}

const auth = useAuthStore()
const query = ref('')
const budget = ref<number | ''>('')
const loading = ref(false)
const error = ref('')
const results = ref<Recommendation[]>([])
const searched = ref(false)
const candidateCount = ref(0)

async function recommend() {
  if (loading.value || !auth.isLoggedIn) return
  const text = query.value.trim()
  if (!text || Array.from(text).length > 500) {
    error.value = '请输入 1–500 字的购物需求'
    return
  }
  const maxBudget = budget.value === '' ? 0 : Math.round(Number(budget.value) * 100)
  if (!Number.isSafeInteger(maxBudget) || maxBudget < 0 || maxBudget > 100000000) {
    error.value = '请输入有效预算（0–100 万元）'
    return
  }
  error.value = ''
  searched.value = false
  results.value = []
  loading.value = true
  try {
    const res = await signedFetch('/api/products/recommendations', {
      method: 'POST',
      body: JSON.stringify({ query: text, maxBudget })
    }, { timeoutMs: 35000, retry: false })
    const data = await res.json()
    if (!res.ok) throw new Error(data.message || '推荐失败')
    results.value = data.recommendations || []
    candidateCount.value = data.candidateCount || 0
    searched.value = true
  } catch (err) {
    error.value = err instanceof Error ? err.message : '推荐失败，请稍后重试'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <section class="assistant-panel" aria-labelledby="assistant-heading">
    <div>
      <h2 id="assistant-heading">AI 智能购物助手</h2>
      <p>说说你的使用场景和预算，AI 从在售商品中挑选适合你的商品。</p>
      <p class="assistant-note">购物需求将发送给配置的 AI 模型服务，请勿输入个人敏感信息。价格与库存以商品详情及结算为准。</p>
    </div>
    <form v-if="auth.isLoggedIn" class="assistant-form" @submit.prevent="recommend">
      <label for="shopping-query">购物需求</label>
      <textarea id="shopping-query" v-model="query" maxlength="500" rows="3" placeholder="例如：适合通勤的轻便耳机，注重降噪和续航" required :disabled="loading"></textarea>
      <label for="shopping-budget">最高预算（元，可选）</label>
      <input id="shopping-budget" v-model.number="budget" type="number" min="0" max="1000000" step="0.01" placeholder="不限" :disabled="loading" />
      <Button type="submit" variant="primary" :disabled="loading">{{ loading ? '正在推荐…' : '获取推荐' }}</Button>
    </form>
    <router-link v-else :to="{ name: 'Login', query: { redirect: '/' } }">登录后使用购物助手</router-link>
    <p v-if="error" role="alert">{{ error }}</p>
    <div v-if="searched" aria-live="polite">
      <p class="assistant-note">本次候选商品 {{ candidateCount }} 件（最多 100 件）</p>
      <p v-if="results.length === 0">暂未找到合适商品，请尝试调整需求或预算。</p>
      <article v-for="item in results" :key="item.id" class="assistant-result">
        <router-link :to="'/product/' + item.id">{{ item.name }}</router-link>
        <span>¥{{ (item.price / 100).toFixed(2) }} 起</span>
        <p>{{ item.reason }}</p>
      </article>
    </div>
  </section>
</template>

<style scoped>
.assistant-panel {
  border: 1px solid var(--colors-hairline);
  border-radius: var(--rounded-lg);
  background: var(--colors-surface-card);
  padding: var(--spacing-xl);
  margin-bottom: var(--spacing-xl);
  display: grid;
  gap: var(--spacing-md);
}
.assistant-form { display: grid; gap: var(--spacing-sm); }
.assistant-form textarea, .assistant-form input {
  padding: 10px;
  border: 1px solid var(--colors-hairline);
  border-radius: 8px;
  color: var(--colors-ink);
  background: var(--colors-canvas);
  font: inherit;
}
.assistant-note { color: var(--colors-muted); font-size: 13px; }
.assistant-result {
  border-top: 1px solid var(--colors-hairline);
  padding: var(--spacing-md) 0;
  display: grid;
  gap: 6px;
}
.assistant-result a { color: var(--colors-primary); font-weight: 600; }
</style>
