<script setup lang="ts">
import { useAuthStore } from '../../stores/auth'

const authStore = useAuthStore()
</script>

<template>
  <section class="panel">
    <h2>设置</h2>
    <p>当前登录角色权限：{{ authStore.user?.role }}</p>
  </section>
</template>
