<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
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

onMounted(fetchMetrics)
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
          <p>{{ authStore.user?.username }}</p>
        </div>
        <button class="shop-link" @click="router.push('/')">商城</button>
      </header>

      <section v-if="section === 'dashboard'" class="panel">
        <h2>总览</h2>
        <div class="stats">
          <div><span>已支付订单</span><strong>{{ metrics.ordersPaid }}</strong></div>
          <div><span>总销售额</span><strong>¥{{ metrics.revenue }}</strong></div>
          <div><span>锁定库存</span><strong>{{ metrics.lockStock }}</strong></div>
          <div><span>秒杀库存</span><strong>{{ metrics.seckillStock }}</strong></div>
        </div>
      </section>

      <section v-else-if="section === 'orders'" class="panel">
        <h2>订单</h2>
        <button class="primary-action" @click="router.push('/orders')">退款审核台</button>
      </section>

      <section v-else-if="section === 'products'" class="panel">
        <h2>商品</h2>
        <p>商品管理接口未开放。</p>
      </section>

      <section v-else-if="section === 'users'" class="panel">
        <h2>用户</h2>
        <p>用户管理接口未开放。</p>
      </section>

      <section v-else class="panel">
        <h2>设置</h2>
        <p>当前登录权限：{{ authStore.user?.role }}</p>
      </section>
    </main>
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
.primary-action {
  height: 40px;
  border-radius: var(--rounded-md);
  font-weight: 500;
}

.brand {
  background: transparent;
  color: var(--colors-on-dark);
  text-align: left;
  font-family: var(--font-serif);
  font-size: 20px;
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
  margin-top: var(--spacing-md);
  padding: 0 16px;
  background: var(--colors-primary);
  color: var(--colors-on-primary);
}

@media (max-width: 760px) {
  .admin-shell {
    grid-template-columns: 1fr;
  }

  .admin-sidebar {
    min-height: auto;
  }

  .stats {
    grid-template-columns: 1fr;
  }
}
</style>
