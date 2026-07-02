<script setup lang="ts">
import { ref, watch, onMounted } from 'vue'
import { signedFetch } from '../../api/request'
import { useToastStore } from '../../stores/toast'
import Modal from '../../components/ui/Modal.vue'

interface ReviewInfo {
  id: number
  userId: number
  username: string
  spuId: number
  orderId: string
  rating: number
  comment: string
  images: string
  status: number
  createdAt: string
}

const reviews = ref<ReviewInfo[]>([])
const reviewsPage = ref(1)
const reviewsTotal = ref(0)
const toast = useToastStore()

const showConfirmModal = ref(false)
const targetReviewId = ref<number | null>(null)
const modalRef = ref<any>(null)

const fetchReviews = async () => {
  const res = await signedFetch(`/api/admin/reviews?page=${reviewsPage.value}&pageSize=10`)
  if (res.ok) {
    const data = await res.json()
    reviews.value = data.data || []
    reviewsTotal.value = data.total || 0
  }
}

const hideReview = (reviewId: number) => {
  targetReviewId.value = reviewId
  showConfirmModal.value = true
}

const executeHideReview = async () => {
  if (targetReviewId.value === null) return
  const res = await signedFetch(`/api/admin/reviews/${targetReviewId.value}`, {
    method: 'DELETE'
  })
  if (res.ok) {
    toast.show('操作成功', 'success')
    showConfirmModal.value = false
    fetchReviews()
  } else {
    const data = await res.json().catch(() => ({}))
    toast.show(data.message || '操作失败', 'error')
  }
  if (modalRef.value) {
    modalRef.value.resetConfirming()
  }
}

watch(reviewsPage, fetchReviews)
onMounted(fetchReviews)
</script>

<template>
  <section class="panel">
    <h2>商品评价管理</h2>
    <table class="data-table" style="width: 100%; border-collapse: collapse; margin-top: 15px;">
      <thead>
        <tr>
          <th style="text-align: left; padding: 10px;">ID</th>
          <th style="text-align: left; padding: 10px;">用户</th>
          <th style="text-align: left; padding: 10px;">商品SPU ID</th>
          <th style="text-align: left; padding: 10px;">订单号</th>
          <th style="text-align: center; padding: 10px;">评分</th>
          <th style="text-align: left; padding: 10px;">评语</th>
          <th style="text-align: center; padding: 10px;">状态</th>
          <th style="text-align: center; padding: 10px;">操作</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="r in reviews" :key="r.id">
          <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.id }}</td>
          <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.username }} (ID: {{ r.userId }})</td>
          <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.spuId }}</td>
          <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.orderId }}</td>
          <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center; color: #ff9800;">{{ '★'.repeat(r.rating) }}{{ '☆'.repeat(5 - r.rating) }}</td>
          <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05);">{{ r.comment }}</td>
          <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center;">
            <span v-if="r.status === 1" style="color: #4caf50;">正常显示</span>
            <span v-else style="color: #f44336;">已屏蔽</span>
          </td>
          <td style="padding: 10px; border-bottom: 1px solid rgba(255,255,255,0.05); text-align: center;">
            <button v-if="r.status === 1" @click="hideReview(r.id)" class="action-btn-gray" style="background: #f44336; color: #fff; padding: 4px 8px; border: none; border-radius: 4px; cursor: pointer;">屏蔽</button>
            <span v-else>-</span>
          </td>
        </tr>
        <tr v-if="reviews.length === 0">
          <td colspan="8" style="text-align: center; padding: 20px; color: #888;">暂无商品评价</td>
        </tr>
      </tbody>
    </table>
    <div class="pagination" v-if="reviewsTotal > 10" style="margin-top: 15px;">
      <button :disabled="reviewsPage <= 1" @click="reviewsPage--">上一页</button>
      <span>第 {{ reviewsPage }} 页 / 共 {{ Math.ceil(reviewsTotal / 10) }} 页</span>
      <button :disabled="reviewsPage * 10 >= reviewsTotal" @click="reviewsPage++">下一页</button>
    </div>
  </section>

  <Modal
    v-if="showConfirmModal"
    ref="modalRef"
    title="屏蔽评价"
    danger
    confirmText="屏蔽"
    @confirm="executeHideReview"
    @cancel="showConfirmModal = false"
  >
    确定要隐藏/软删除此条评价吗？
  </Modal>
</template>
