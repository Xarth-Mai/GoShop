<script setup lang="ts">
import { useToastStore } from '../../stores/toast'

const store = useToastStore()

const iconMap: Record<string, string> = {
  success: '✓',
  error: '✕',
  warning: '⚠',
  info: 'ℹ'
}
</script>

<template>
  <Teleport to="body">
    <div class="toast-container" aria-live="polite">
      <TransitionGroup name="toast">
        <div
          v-for="item in store.items"
          :key="item.id"
          :class="['toast-item', `toast-${item.type}`]"
          @click="store.remove(item.id)"
        >
          <span class="toast-icon">{{ iconMap[item.type] }}</span>
          <span class="toast-msg">{{ item.message }}</span>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<style scoped>
.toast-container {
  position: fixed;
  top: 20px;
  right: 20px;
  z-index: 10000;
  display: flex;
  flex-direction: column;
  gap: 8px;
  pointer-events: none;
}

.toast-item {
  pointer-events: auto;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 12px 20px;
  border-radius: var(--rounded-md);
  font-family: var(--font-sans);
  font-size: 14px;
  line-height: 1.4;
  cursor: pointer;
  box-shadow: 0 4px 16px rgba(0, 0, 0, 0.15);
  min-width: 260px;
  max-width: 420px;
}

.toast-icon {
  flex-shrink: 0;
  width: 20px;
  height: 20px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: var(--rounded-full);
  font-size: 12px;
  font-weight: 700;
}

.toast-success {
  background: #e8f5e9;
  color: #2e7d32;
  border-left: 3px solid #4caf50;
}
.toast-success .toast-icon { background: #4caf50; color: #fff; }

.toast-error {
  background: #fbe9e7;
  color: #c62828;
  border-left: 3px solid var(--colors-error);
}
.toast-error .toast-icon { background: var(--colors-error); color: #fff; }

.toast-warning {
  background: #fff8e1;
  color: #e65100;
  border-left: 3px solid var(--colors-warning);
}
.toast-warning .toast-icon { background: var(--colors-warning); color: #fff; }

.toast-info {
  background: #e3f2fd;
  color: #1565c0;
  border-left: 3px solid #42a5f5;
}
.toast-info .toast-icon { background: #42a5f5; color: #fff; }

/* Transition */
.toast-enter-active {
  transition: all 0.3s cubic-bezier(0.16, 1, 0.3, 1);
}
.toast-leave-active {
  transition: all 0.25s ease-in;
}
.toast-enter-from {
  opacity: 0;
  transform: translateX(60px);
}
.toast-leave-to {
  opacity: 0;
  transform: translateX(60px);
}
</style>
