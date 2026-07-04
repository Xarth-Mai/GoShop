<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useAuthStore } from '../stores/auth'
import AdminDashboard from './admin/AdminDashboard.vue'
import AdminProducts from './admin/AdminProducts.vue'
import AdminOrders from './admin/AdminOrders.vue'
import AdminReviews from './admin/AdminReviews.vue'
import AdminFinance from './admin/AdminFinance.vue'
import AdminUsers from './admin/AdminUsers.vue'
import AdminSettings from './admin/AdminSettings.vue'
import AdminEngine from './admin/AdminEngine.vue'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const navItems = [
  { path: '/admin/dashboard', label: '总览' },
  { path: '/admin/products', label: '商品' },
  { path: '/admin/orders', label: '订单' },
  { path: '/admin/engine', label: '技术引擎' },
  { path: '/admin/reviews', label: '评价管理' },
  { path: '/admin/finance', label: '财务对账' },
  { path: '/admin/users', label: '用户' },
  { path: '/admin/settings', label: '设置' }
]

const section = computed(() => {
  const s = route.params.section
  return s ? String(s) : 'dashboard'
})

const activeComponent = computed(() => {
  switch (section.value) {
    case 'dashboard': return AdminDashboard
    case 'products': return AdminProducts
    case 'orders': return AdminOrders
    case 'engine': return AdminEngine
    case 'reviews': return AdminReviews
    case 'finance': return AdminFinance
    case 'users': return AdminUsers
    case 'settings': return AdminSettings
    default: return AdminDashboard
  }
})

const logout = () => {
  authStore.logout()
  router.push('/admin/login')
}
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

      <component :is="activeComponent" />
    </main>
  </div>
</template>

<style>
/* Admin Shared Styles (Scoped within .admin-shell) */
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
  color: var(--colors-on-dark-soft);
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

.shop-link {
  min-width: 64px;
  padding: 0 16px;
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
  grid-template-columns: repeat(6, minmax(0, 1fr));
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

.filter-bar select,
.filter-bar input {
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

.order-detail-dialog {
  width: min(900px, calc(100vw - 32px));
  max-height: calc(100vh - 48px);
  overflow: auto;
}

.detail-sections {
  display: flex;
  flex-direction: column;
  gap: var(--spacing-md);
}

.detail-sections section,
.sku-inline-box {
  border: 1px solid var(--colors-hairline);
  border-radius: var(--rounded-md);
  padding: var(--spacing-md);
}

.detail-sections pre {
  margin: 0;
  padding: var(--spacing-sm);
  background: var(--colors-surface-soft);
  border-radius: 4px;
  white-space: pre-wrap;
  word-break: break-word;
}

.sku-inline-box {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: var(--spacing-sm);
}

.sku-inline-box h4 {
  grid-column: 1 / -1;
  margin: 0;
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

/* Data Table (shared) */
.data-table {
  width: 100%;
  border-collapse: collapse;
}
.data-table th {
  text-align: left;
  padding: 10px;
  background: var(--colors-surface-soft);
  font-weight: 600;
  font-size: 14px;
}
.data-table td {
  padding: 10px;
  border-bottom: 1px solid var(--colors-hairline);
  font-size: 14px;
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
