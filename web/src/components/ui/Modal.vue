<script setup lang="ts">
import { computed, getCurrentInstance, ref, useSlots } from 'vue'

const props = withDefaults(
  defineProps<{
    title?: string
    confirmText?: string
    cancelText?: string
    danger?: boolean
    loading?: boolean
    closable?: boolean
    actions?: boolean
  }>(),
  {
    danger: false,
    loading: false,
    closable: true
  }
)

const emit = defineEmits<{
  confirm: []
  cancel: []
  close: []
}>()

const slots = useSlots()
const vnodeProps = getCurrentInstance()?.vnode.props as Record<string, unknown> | null
const confirming = ref(false)
const busy = computed(() => props.loading || confirming.value)
const showActions = computed(() =>
  props.actions ?? Boolean(slots.actions || props.confirmText !== undefined || props.cancelText !== undefined || vnodeProps?.onConfirm || vnodeProps?.onCancel)
)
const titleText = computed(() => props.title || '确认操作')
const confirmLabel = computed(() => props.confirmText || '确认')
const cancelLabel = computed(() => props.cancelText || '取消')

const handleConfirm = async () => {
  if (busy.value) return
  confirming.value = true
  emit('confirm')
}

const handleClose = () => {
  if (busy.value) return
  emit('cancel')
  emit('close')
}

defineExpose({ resetConfirming: () => { confirming.value = false } })
</script>

<template>
  <div class="modal-overlay" @click.self="handleClose">
    <div class="modal-card" role="dialog" aria-modal="true" :aria-label="titleText">
      <div class="modal-header">
        <h3>{{ titleText }}</h3>
        <button v-if="closable" class="modal-close" type="button" aria-label="关闭" @click="handleClose">&times;</button>
      </div>
      <div class="modal-body">
        <slot></slot>
      </div>
      <div v-if="showActions" class="modal-actions">
        <slot name="actions" :close="handleClose" :confirm="handleConfirm" :loading="busy">
          <button class="modal-btn modal-btn-cancel" type="button" :disabled="busy" @click="handleClose">
            {{ cancelLabel }}
          </button>
          <button
            :class="['modal-btn', danger ? 'modal-btn-danger' : 'modal-btn-confirm']"
            type="button"
            :disabled="busy"
            @click="handleConfirm"
          >
            <svg v-if="busy" class="spinner" viewBox="0 0 50 50">
              <circle class="path" cx="25" cy="25" r="20" fill="none" stroke-width="5"></circle>
            </svg>
            <span v-else>{{ confirmLabel }}</span>
          </button>
        </slot>
      </div>
    </div>
  </div>
</template>

<style scoped>
.modal-overlay {
  position: fixed;
  inset: 0;
  background-color: rgba(24, 23, 21, 0.4);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 9999;
  padding: var(--spacing-md);
}

.modal-card {
  background-color: var(--colors-canvas);
  border-radius: var(--rounded-lg);
  border: 1px solid var(--colors-hairline);
  box-shadow: 0 10px 40px rgba(0, 0, 0, 0.15);
  width: min(90vw, 480px);
  overflow: hidden;
}

.modal-header {
  padding: var(--spacing-md) var(--spacing-xl);
  border-bottom: 1px solid var(--colors-hairline-soft);
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: var(--spacing-md);
}

.modal-header h3 {
  margin: 0;
  font-family: var(--font-serif);
  font-size: 18px;
  color: var(--colors-ink);
}

.modal-close {
  background: none;
  border: none;
  font-size: 24px;
  line-height: 1;
  color: var(--colors-muted);
  cursor: pointer;
}

.modal-body {
  padding: var(--spacing-xl);
}

.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  padding: 0 var(--spacing-xl) var(--spacing-xl);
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

@keyframes rotate {
  100% { transform: rotate(360deg); }
}
@keyframes dash {
  0% { stroke-dasharray: 1, 150; stroke-dashoffset: 0; }
  50% { stroke-dasharray: 90, 150; stroke-dashoffset: -35; }
  100% { stroke-dasharray: 90, 150; stroke-dashoffset: -124; }
}
</style>
