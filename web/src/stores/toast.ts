import { reactive, ref } from 'vue'

export interface ToastItem {
  id: number
  message: string
  type: 'success' | 'error' | 'info' | 'warning'
}

let nextId = 0

const items = ref<ToastItem[]>([])

function show(message: string, type: ToastItem['type'] = 'info') {
  const id = ++nextId
  items.value.push({ id, message, type })
  setTimeout(() => remove(id), 3000)
}

function remove(id: number) {
  items.value = items.value.filter(t => t.id !== id)
}

const toastStore = reactive({ items, show, remove })

export function useToastStore() {
  return toastStore
}
