<script setup lang="ts">
import { ref, watch, onMounted } from 'vue'
import { signedFetch } from '../../api/request'
import { useToastStore } from '../../stores/toast'

interface UserInfo {
  id: number
  username: string
  email: string
  role: string
  status: number
  createdAt: string
  orderCount: number
}

const users = ref<UserInfo[]>([])
const usersPage = ref(1)
const usersTotal = ref(0)
const loading = ref(false)
const keyword = ref('')
const toast = useToastStore()

const fetchUsers = async () => {
  loading.value = true
  try {
    const res = await signedFetch(`/api/admin/users?page=${usersPage.value}&pageSize=10&keyword=${encodeURIComponent(keyword.value.trim())}`)
    if (res.ok) {
      const data = await res.json()
      users.value = data.data || []
      usersTotal.value = data.total || 0
    }
  } finally {
    loading.value = false
  }
}

const searchUsers = () => {
  usersPage.value = 1
  fetchUsers()
}

const updateUserStatus = async (user: UserInfo) => {
  const status = user.status === 1 ? 2 : 1
  const res = await signedFetch(`/api/admin/users/${user.id}/status`, {
    method: 'PUT',
    body: JSON.stringify({ status })
  })
  if (res.ok) {
    toast.show(status === 1 ? '用户已解冻' : '用户已冻结', 'success')
    fetchUsers()
  } else {
    const data = await res.json().catch(() => ({}))
    toast.show(data.message || '状态更新失败', 'error')
  }
}

watch(usersPage, fetchUsers)
onMounted(fetchUsers)
</script>

<template>
  <section class="panel">
    <h2>用户管理</h2>
    <p>系统注册用户的基本信息与历史订单数量统计。</p>

    <div class="filter-bar">
      <input v-model="keyword" type="search" placeholder="用户名 / 邮箱关键词" @keyup.enter="searchUsers" />
      <button class="primary-action" @click="searchUsers">查询</button>
    </div>

    <div v-if="loading && users.length === 0" style="text-align: center; padding: 20px; color: #888;">
      正在加载用户列表...
    </div>

    <div v-else>
      <table class="admin-table">
        <thead>
          <tr>
            <th>ID</th>
            <th>用户名</th>
            <th>电子邮箱</th>
            <th>角色</th>
            <th>状态</th>
            <th>注册时间</th>
            <th style="text-align: center;">订单总数</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="u in users" :key="u.id">
            <td>{{ u.id }}</td>
            <td><strong>{{ u.username }}</strong></td>
            <td>{{ u.email || '-' }}</td>
            <td>
              <span v-if="u.role === 'admin'" class="badge badge-completed">管理员</span>
              <span v-else-if="u.role === 'operator'" class="badge badge-shipped">运营员</span>
              <span v-else class="badge badge-cancelled">普通用户</span>
            </td>
            <td>
              <span v-if="u.status === 1" style="color: #4caf50;">正常</span>
              <span v-else-if="u.status === 2" style="color: #ff9800;">已冻结</span>
              <span v-else style="color: #f44336;">注销</span>
            </td>
            <td>{{ u.createdAt }}</td>
            <td style="text-align: center; font-weight: bold;">
              {{ u.orderCount }}
            </td>
            <td>
              <button v-if="u.status === 1 || u.status === 2" class="action-btn-gray" @click="updateUserStatus(u)">
                {{ u.status === 1 ? '冻结' : '解冻' }}
              </button>
              <span v-else>-</span>
            </td>
          </tr>
          <tr v-if="users.length === 0">
            <td colspan="8" style="text-align: center; padding: 20px; color: #888;">暂无用户数据</td>
          </tr>
        </tbody>
      </table>

      <!-- Pagination -->
      <div class="pagination" v-if="usersTotal > 10">
        <button :disabled="usersPage <= 1" @click="usersPage--">上一页</button>
        <span>第 {{ usersPage }} 页 / 共 {{ Math.ceil(usersTotal / 10) }} 页</span>
        <button :disabled="usersPage * 10 >= usersTotal" @click="usersPage++">下一页</button>
      </div>
    </div>
  </section>
</template>
