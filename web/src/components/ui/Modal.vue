<script setup lang="ts">
import { ref } from 'vue'

const props = withDefaults(
  defineProps<{
    title?: string
    confirmText?: string
    cancelText?: string
    danger?: boolean
  }>(),
  {
    title: '确认操作',
    confirmText: '确认',
    cancelText: '取消',
    danger: false
  }
)

const emit = defineEmits<{
  confirm: []
  cancel: []
}>()

const confirming = ref(false)

const handleConfirm = async () => {
  confirming.value = true
  emit('confirm')
}

const handleCancel = () => {
  if (confirming.value) return
  emit('cancel')
}

defineExpose({ resetConfirming: () => { confirming.value = false } })
</script>

<template>
  <Teleport to="body">
    <div class="modal-overlay" @click.self="handleCancel">
      <div class="modal-panel">
        <h3 class="modal-title">{{ title }}</h3>
        <div class="modal-body">
          <slot></slot>
        </div>
        <div class="modal-actions">
          <button class="modal-btn modal-btn-cancel" :disabled="confirming" @click="handleCancel">
            {{ cancelText }}
          </button>
          <button
            :class="['modal-btn', danger ? 'modal-btn-danger' : 'modal-btn-confirm']"
            :disabled="confirming"
            @click="handleConfirm"
          >
            <svg v-if="confirming" class="spinner" viewBox="0 0 50 50">
              <circle class="path" cx="25" cy="25" r="20" fill="none" stroke-width="5"></circle>
            </svg>
            <span v-else>{{ confirmText }}</span>
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.45);
  z-index: 9999;
  display: flex;
  align-items: center;
  justify-content: center;
  animation: fadeIn 0.15s ease;
}

.modal-panel {
  background: var(--colors-canvas);
  border-radius: var(--rounded-lg);
  padding: 24px;
  min-width: 360px;
  max-width: 480px;
  box-shadow: 0 16px 48px rgba(0, 0, 0, 0.2);
  animation: slideUp 0.2s cubic-bezier(0.16, 1, 0.3, 1);
}

.modal-title {
  font-family: var(--font-sans);
  font-size: 18px;
  font-weight: 600;
  color: var(--colors-ink);
  margin: 0 0 12px;
}

.modal-body {
  font-family: var(--font-sans);
  font-size: 14px;
  color: var(--colors-body);
  line-height: 1.6;
  margin-bottom: 24px;
}

.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
}

.modal-btn {
  padding: 8px 20px;
  border-radius: var(--rounded-sm);
  font-family: var(--font-sans);
  font-size: 14px;
  font-weight: 500;
  border: none;
  cursor: pointer;
  transition: background 0.15s ease, opacity 0.15s ease;
  display: flex;
  align-items: center;
  justify-content: center;
  min-width: 72px;
  min-height: 36px;
}

.modal-btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.modal-btn-cancel {
  background: var(--colors-surface-soft);
  color: var(--colors-body);
}
.modal-btn-cancel:hover:not(:disabled) {
  background: var(--colors-surface-cream-strong);
}

.modal-btn-confirm {
  background: var(--colors-primary);
  color: var(--colors-on-primary);
}
.modal-btn-confirm:hover:not(:disabled) {
  background: var(--colors-primary-active);
}

.modal-btn-danger {
  background: var(--colors-error);
  color: #fff;
}
.modal-btn-danger:hover:not(:disabled) {
  background: #a83232;
}

.spinner {
  animation: rotate 2s linear infinite;
  width: 16px;
  height: 16px;
}
.spinner .path {
  stroke: currentColor;
  stroke-linecap: round;
  animation: dash 1.5s ease-in-out infinite;
}

@keyframes fadeIn {
  from { opacity: 0; }
  to { opacity: 1; }
}
@keyframes slideUp {
  from { opacity: 0; transform: translateY(12px) scale(0.97); }
  to { opacity: 1; transform: translateY(0) scale(1); }
}
@keyframes rotate {
  100% { transform: rotate(360deg); }
}
@keyframes dash {
  0% { stroke-dasharray: 1, 150; stroke-dashoffset: 0; }
  50% { stroke-dasharray: 90, 150; stroke-dashoffset: -35; }
  100% { stroke-dasharray: 90, 150; stroke-dashoffset: -124; }
}
</style>
