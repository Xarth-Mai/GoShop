<script setup lang="ts">
withDefaults(
  defineProps<{
    title: string
  }>(),
  {}
)

const emit = defineEmits<{
  close: []
}>()
</script>

<template>
  <div class="form-modal-overlay" @click.self="emit('close')">
    <div class="form-modal-card" role="dialog" aria-modal="true" :aria-label="title">
      <div class="form-modal-header">
        <h3>{{ title }}</h3>
        <button class="form-modal-close" type="button" aria-label="关闭" @click="emit('close')">&times;</button>
      </div>
      <div class="form-modal-body">
        <slot></slot>
      </div>
    </div>
  </div>
</template>

<style scoped>
.form-modal-overlay {
  position: fixed;
  inset: 0;
  background-color: rgba(24, 23, 21, 0.4);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 9999;
  padding: var(--spacing-md);
}

.form-modal-card {
  background-color: var(--colors-canvas);
  border-radius: var(--rounded-lg);
  border: 1px solid var(--colors-hairline);
  box-shadow: 0 10px 40px rgba(0, 0, 0, 0.15);
  width: min(90vw, 480px);
  overflow: hidden;
}

.form-modal-header {
  padding: var(--spacing-md) var(--spacing-xl);
  border-bottom: 1px solid var(--colors-hairline-soft);
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: var(--spacing-md);
}

.form-modal-header h3 {
  margin: 0;
  font-family: var(--font-serif);
  font-size: 18px;
  color: var(--colors-ink);
}

.form-modal-close {
  background: none;
  border: none;
  font-size: 24px;
  line-height: 1;
  color: var(--colors-muted);
  cursor: pointer;
}

.form-modal-body {
  padding: var(--spacing-xl);
}
</style>
