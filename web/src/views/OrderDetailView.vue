<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Card from '../components/ui/Card.vue'
import Button from '../components/ui/Button.vue'
import Badge from '../components/ui/Badge.vue'
import { signedFetch } from '../api/request'
import { useToastStore } from '../stores/toast'
import Modal from '../components/ui/Modal.vue'

const route = useRoute()
const router = useRouter()
const toast = useToastStore()

const showConfirmModal = ref(false)
const confirmModalRef = ref<any>(null)
const isConfirming = ref(false)
const isSubmittingRefund = ref(false)
const isSubmittingReview = ref(false)

const detail = ref<any | null>(null)
const loading = ref(true)

type PaymentState = 'idle' | 'creating' | 'paying' | 'confirming' | 'success' | 'failed_retryable'
const paymentState = ref<PaymentState>('idle')
const payHint = ref('')
const nowTime = ref(Date.now())
let clockTimer: any = null
let confirmTimer: any = null

const orderId = computed(() => String(route.params.id || ''))
const order = computed(() => detail.value?.order)
const paymentOrder = computed(() => detail.value?.paymentOrder)
const stateLogs = computed(() => detail.value?.stateLogs || [])
const afterSales = computed(() => detail.value?.afterSales || [])
const refundOrders = computed(() => detail.value?.refundOrders || [])
const reservations = computed(() => detail.value?.reservations || [])

const statusText = computed(() => {
  switch (order.value?.status) {
    case 10: return '待支付'
    case 20: return '已支付'
    case 30: return '已发货'
    case 50: return '已完成'
    case 60: return '已取消'
    case 110: return '退款申请中'
    case 120: return '已退款'
    case 130: return '退款已拒绝'
    default: return '未知状态'
  }
})

const remainingSeconds = computed(() => {
  if (!order.value?.payExpireAt) return 0
  return Math.max(0, Math.ceil((new Date(order.value.payExpireAt).getTime() - nowTime.value) / 1000))
})

const money = (value?: number) => `¥${(((value || 0) / 100).toFixed(2))}`

const fetchDetail = async (silent = false) => {
  if (!orderId.value) return
  if (!silent) loading.value = true
  try {
    const res = await signedFetch(`/api/orders/${orderId.value}`)
    if (res.ok) {
      detail.value = await res.json()
      if (order.value?.status !== 10) {
        // Payment confirmed by server - transition to success and stop polling
        if (paymentState.value === 'confirming' || paymentState.value === 'paying') {
          paymentState.value = 'success'
        }
        payHint.value = ''
        if (confirmTimer) clearInterval(confirmTimer)
        confirmTimer = null
      }
    }
  } finally {
    if (!silent) loading.value = false
  }
}

const startPaymentConfirming = () => {
  paymentState.value = 'confirming'
  payHint.value = '正在确认支付状态，请勿重复提交'
  if (!confirmTimer) {
    confirmTimer = setInterval(() => fetchDetail(true), 2500)
  }
}

const payButtonDisabled = computed(() =>
  paymentState.value !== 'idle' && paymentState.value !== 'failed_retryable'
)

const handlePay = async () => {
  if (!order.value || payButtonDisabled.value) return
  paymentState.value = 'creating'
  payHint.value = '正在创建支付单...'
  try {
    const paymentRes = await signedFetch('/api/payments', {
      method: 'POST',
      body: JSON.stringify({ orderId: order.value.id })
    })
    if (!paymentRes.ok) {
      paymentState.value = 'failed_retryable'
      payHint.value = '支付单创建失败，请重试'
      await fetchDetail(true)
      return
    }
    paymentState.value = 'paying'
    payHint.value = '正在支付...'
    const res = await signedFetch('/api/pay', {
      method: 'POST',
      body: JSON.stringify({ orderId: order.value.id })
    })
    if (res.ok) {
      startPaymentConfirming()
      await fetchDetail(true)
    } else {
      // Payment request failed but payment order exists - poll to confirm
      startPaymentConfirming()
    }
  } catch {
    if (paymentState.value === 'paying') {
      // Network error after payment order created - must poll
      startPaymentConfirming()
    } else {
      paymentState.value = 'failed_retryable'
      payHint.value = '网络异常，请重试'
    }
  }
}

const handleConfirmReceiveClick = () => {
  showConfirmModal.value = true
}

const executeConfirmReceive = async () => {
  if (isConfirming.value) return
  isConfirming.value = true
  try {
    const res = await signedFetch(`/api/orders/${orderId.value}/confirm-receive`, {
      method: 'POST'
    })
    if (res.ok) {
      toast.show('确认收货成功', 'success')
      showConfirmModal.value = false
      await fetchDetail()
    } else {
      const data = await res.json().catch(() => ({}))
      toast.show(data.message || '确认收货失败', 'error')
    }
  } catch (err) {
    console.error('确认收货错误:', err)
    toast.show('请求错误', 'error')
  } finally {
    isConfirming.value = false
    if (confirmModalRef.value) {
      confirmModalRef.value.resetConfirming()
    }
  }
}

const showRefundDialog = ref(false)
const refundReason = ref('商品不想要了/买错了')
const refundProof = ref('https://images.unsplash.com/photo-1557200134-90327ee9fafa?auto=format&fit=crop&w=150&q=80')
const showReviewDialog = ref(false)
const isViewingReview = ref(false)
const reviewForm = ref({
  skuId: 0,
  skuTitle: '',
  rating: 5,
  comment: '',
  images: '[]'
})

const getItemReview = (skuId: number) => {
  return detail.value?.reviews?.find((r: any) => r.skuId === skuId)
}

const openReviewModal = (item: any) => {
  const existingReview = getItemReview(item.skuId)
  if (existingReview) {
    reviewForm.value = {
      skuId: item.skuId,
      skuTitle: item.spuName ? `${item.spuName} - ${item.skuTitle || item.sku?.title || `SKU ${item.skuId}`}` : item.skuTitle || item.sku?.title || `SKU ${item.skuId}`,
      rating: existingReview.rating,
      comment: existingReview.comment,
      images: existingReview.images || '[]'
    }
    isViewingReview.value = true
  } else {
    reviewForm.value = {
      skuId: item.skuId,
      skuTitle: item.spuName ? `${item.spuName} - ${item.skuTitle || item.sku?.title || `SKU ${item.skuId}`}` : item.skuTitle || item.sku?.title || `SKU ${item.skuId}`,
      rating: 5,
      comment: '',
      images: '[]'
    }
    isViewingReview.value = false
  }
  showReviewDialog.value = true
}

const openRefund = () => {
  refundReason.value = '商品不想要了/买错了'
  showRefundDialog.value = true
}

const submitRefund = async () => {
  if (isSubmittingRefund.value) return
  isSubmittingRefund.value = true
  try {
    const res = await signedFetch(`/api/orders/${orderId.value}/refund`, {
      method: 'POST',
      body: JSON.stringify({
        refundReason: refundReason.value,
        refundProof: refundProof.value
      })
    })
    if (res.ok) {
      toast.show('退款申请已成功提交，等待商家审核！', 'success')
      showRefundDialog.value = false
      await fetchDetail()
    } else {
      const data = await res.json().catch(() => ({}))
      toast.show(data.message || '提交退款失败', 'error')
    }
  } catch {
    toast.show('请求错误，提交退款失败', 'error')
  } finally {
    isSubmittingRefund.value = false
  }
}

const submitReview = async () => {
  if (isSubmittingReview.value) return
  if (!reviewForm.value.comment) {
    toast.show('请输入评价内容', 'warning')
    return
  }
  isSubmittingReview.value = true
  try {
    const res = await signedFetch('/api/reviews', {
      method: 'POST',
      body: JSON.stringify({
        orderId: orderId.value,
        skuId: reviewForm.value.skuId,
        rating: reviewForm.value.rating,
        comment: reviewForm.value.comment,
        images: reviewForm.value.images
      })
    })
    if (res.ok) {
      toast.show('发表评价成功！', 'success')
      showReviewDialog.value = false
      await fetchDetail()
    } else {
      const data = await res.json().catch(() => ({}))
      toast.show(data.message || '评价提交失败', 'error')
    }
  } catch {
    toast.show('请求错误，评价提交失败', 'error')
  } finally {
    isSubmittingReview.value = false
  }
}

onMounted(() => {
  fetchDetail()
  clockTimer = setInterval(() => {
    nowTime.value = Date.now()
  }, 1000)
})

onUnmounted(() => {
  if (clockTimer) clearInterval(clockTimer)
  if (confirmTimer) clearInterval(confirmTimer)
})
</script>

<template>
  <div class="detail-container">
    <div class="top-row">
      <Button variant="secondary" @click="router.push('/orders')">返回订单</Button>
      <h1 class="typography-display-sm">订单详情</h1>
    </div>

    <div v-if="loading" class="detail-grid skeleton-grid" aria-label="订单详情加载中">
      <section class="main-column">
        <Card variant="cream" class="detail-card skeleton-order-card">
          <div class="skeleton-row skeleton-row-head">
            <div class="skeleton skeleton-line skeleton-line-sm"></div>
            <div class="skeleton skeleton-badge"></div>
          </div>
          <div class="skeleton skeleton-address"></div>
          <div class="skeleton skeleton-line"></div>
          <div class="skeleton skeleton-line skeleton-line-wide"></div>
        </Card>

        <Card variant="cream" class="detail-card skeleton-timeline-card">
          <div class="skeleton skeleton-line skeleton-line-sm"></div>
          <div v-for="n in 3" :key="n" class="skeleton-timeline-row">
            <span class="skeleton skeleton-dot"></span>
            <span class="skeleton skeleton-line"></span>
          </div>
        </Card>
      </section>

      <aside class="side-column">
        <Card variant="cream" class="detail-card skeleton-summary-card">
          <div class="skeleton skeleton-line skeleton-line-sm"></div>
          <div v-for="n in 5" :key="n" class="skeleton-row">
            <span class="skeleton skeleton-line"></span>
            <span class="skeleton skeleton-line skeleton-line-xs"></span>
          </div>
          <div class="skeleton skeleton-button"></div>
        </Card>

        <Card variant="cream" class="detail-card skeleton-payment-card">
          <div class="skeleton skeleton-line skeleton-line-sm"></div>
          <div v-for="n in 4" :key="n" class="skeleton-row">
            <span class="skeleton skeleton-line"></span>
            <span class="skeleton skeleton-line skeleton-line-xs"></span>
          </div>
        </Card>

        <Card variant="cream" class="detail-card skeleton-aftersale-card">
          <div class="skeleton skeleton-line skeleton-line-sm"></div>
          <div v-for="n in 2" :key="n" class="skeleton-row">
            <span class="skeleton skeleton-line"></span>
            <span class="skeleton skeleton-line skeleton-line-xs"></span>
          </div>
        </Card>
      </aside>
    </div>
    <div v-else-if="!order" class="empty-state">订单不存在或无权访问</div>

    <div v-else class="detail-grid">
      <section class="main-column">
        <Card variant="cream" class="detail-card">
          <div class="card-title-row">
            <div>
              <div class="muted-label">订单号</div>
              <div class="order-id">{{ order.id }}</div>
            </div>
            <Badge variant="coral" v-if="order.status === 10">{{ statusText }}</Badge>
            <Badge variant="pill" v-else>{{ statusText }}</Badge>
          </div>

          <div class="address-box" v-if="order.receiverName">
            <span>{{ order.receiverName }} {{ order.receiverPhone }}</span>
            <span>{{ order.receiverAddr }}</span>
          </div>

          <div class="address-box" v-if="order.trackingNo" style="margin-top: 8px;">
            <span><strong>物流信息</strong></span>
            <span>快递公司：{{ order.carrier }}</span>
            <span>快递单号：{{ order.trackingNo }}</span>
          </div>

          <div class="items-list">
            <div v-for="item in order.items" :key="item.id" class="line-item">
              <div>
                <div class="item-name">{{ item.spuName ? `${item.spuName} - ` : '' }}{{ item.skuTitle || item.sku?.title || `SKU ${item.skuId}` }}</div>
                <div class="muted-label">数量 {{ item.quantity }}</div>
              </div>
              <div style="display: flex; align-items: center; gap: 15px;">
                <button v-if="order.status === 50" @click="openReviewModal(item)" class="review-btn" :style="getItemReview(item.skuId) ? 'background: #2ecc71; color: white; border: none; border-radius: 4px; padding: 4px 8px; cursor: pointer; font-size: 13px;' : 'background: #e67e22; color: white; border: none; border-radius: 4px; padding: 4px 8px; cursor: pointer; font-size: 13px;'">{{ getItemReview(item.skuId) ? '查看评价' : '评价' }}</button>
                <div class="item-money">
                  <span>{{ money(item.originAmount || item.price * item.quantity) }}</span>
                  <span v-if="item.itemDiscountAmount > 0" class="discount">-{{ money(item.itemDiscountAmount) }}</span>
                </div>
              </div>
            </div>
          </div>
        </Card>

        <Card variant="cream" class="detail-card">
          <h3 class="section-title">状态时间线</h3>
          <div v-if="stateLogs.length === 0" class="empty-inline">暂无状态日志</div>
          <div v-else class="timeline">
            <div v-for="log in stateLogs" :key="log.id" class="timeline-row">
              <span class="dot"></span>
              <div>
                <div class="event-name">{{ log.event }}</div>
                <div class="muted-label">{{ log.remark || '状态已更新' }}</div>
                <div class="muted-label">{{ new Date(log.createdAt).toLocaleString() }}</div>
              </div>
            </div>
          </div>
        </Card>
      </section>

      <aside class="side-column">
        <Card variant="cream" class="detail-card">
          <h3 class="section-title">金额快照</h3>
          <div class="summary-row"><span>商品原价</span><span>{{ money(order.goodsOriginAmount) }}</span></div>
          <div class="summary-row"><span>商品优惠</span><span>-{{ money(order.goodsDiscountAmount) }}</span></div>
          <div class="summary-row"><span>运费</span><span>{{ money(order.shippingFee) }}</span></div>
          <div class="summary-row"><span>税费</span><span>{{ money(order.taxFee) }}</span></div>
          <div class="summary-total"><span>应付</span><strong>{{ money(order.totalAmount) }}</strong></div>

          <div v-if="order.status === 10" class="pay-box">
            <span>剩余 {{ remainingSeconds }} 秒</span>
            <Button :loading="paymentState === 'creating' || paymentState === 'paying' || paymentState === 'confirming'" :disabled="remainingSeconds <= 0 || payButtonDisabled" @click="handlePay" variant="primary">
              {{ paymentState === 'creating' ? '创建支付单...' : paymentState === 'paying' ? '支付中...' : paymentState === 'confirming' ? '确认中...' : '模拟支付' }}
            </Button>
          </div>
          <div v-if="order.status === 20 || order.status === 30" class="pay-box" style="margin-top: 10px; display: flex; justify-content: flex-end;">
            <Button v-if="order.status === 30" @click="handleConfirmReceiveClick" :loading="isConfirming" :disabled="isConfirming" variant="primary">确认收货</Button>
            <Button v-if="order.status === 20" @click="openRefund" :loading="isSubmittingRefund" :disabled="isSubmittingRefund" variant="secondary">申请退款</Button>
          </div>
          <div v-if="payHint" class="pay-hint">{{ payHint }}</div>
        </Card>

        <Card variant="cream" class="detail-card">
          <h3 class="section-title">支付与库存</h3>
          <div class="summary-row"><span>支付单</span><span>{{ paymentOrder?.id || '未创建' }}</span></div>
          <div class="summary-row"><span>支付状态</span><span>{{ paymentOrder?.status || '-' }}</span></div>
          <div class="summary-row"><span>渠道流水</span><span>{{ paymentOrder?.channelTradeNo || '-' }}</span></div>
          <div class="summary-row"><span>库存预占</span><span>{{ reservations.length }} 条</span></div>
        </Card>

        <Card variant="cream" class="detail-card">
          <h3 class="section-title">售后</h3>
          <div class="summary-row"><span>售后单</span><span>{{ afterSales.length }} 条</span></div>
          <div class="summary-row"><span>退款单</span><span>{{ refundOrders.length }} 条</span></div>
        </Card>
      </aside>
    </div>
    <!-- 商品评价弹窗 -->
    <div v-if="showReviewDialog" class="dialog-mask" style="position: fixed; top: 0; left: 0; width: 100vw; height: 100vh; background: rgba(0,0,0,0.5); display: flex; align-items: center; justify-content: center; z-index: 9999;">
      <div class="dialog-box" style="background: #1e1e24; border: 1px solid rgba(255,255,255,0.1); padding: 20px; border-radius: 8px; width: 450px; color: #fff;">
        <h3 class="review-dialog-title">{{ isViewingReview ? '查看商品评价' : '发表商品评价' }}</h3>
        <p class="review-sku-title">评价商品：{{ reviewForm.skuTitle }}</p>
        
        <div class="review-field">
          <label class="review-label">评分 (1-5 星)</label>
          <select v-model="reviewForm.rating" class="review-input" :disabled="isViewingReview">
            <option :value="5">★★★★★ 5 星 (非常好)</option>
            <option :value="4">★★★★☆ 4 星 (好)</option>
            <option :value="3">★★★☆☆ 3 星 (一般)</option>
            <option :value="2">★★☆☆☆ 2 星 (差)</option>
            <option :value="1">★☆☆☆☆ 1 星 (非常差)</option>
          </select>
        </div>

        <div class="review-field">
          <label class="review-label">评价内容</label>
          <textarea v-model="reviewForm.comment" rows="4" class="review-input review-textarea" :placeholder="isViewingReview ? '' : '分享您的使用体验...'" :disabled="isViewingReview"></textarea>
        </div>

        <div class="review-actions">
          <button @click="showReviewDialog = false" :disabled="isSubmittingReview" class="review-button review-button-muted">{{ isViewingReview ? '关闭' : '取消' }}</button>
          <button v-if="!isViewingReview" @click="submitReview" :disabled="isSubmittingReview" class="review-button review-button-primary">{{ isSubmittingReview ? '提交中...' : '提交评价' }}</button>
        </div>
      </div>
    </div>

    <!-- 退款申请弹窗 -->
    <div v-if="showRefundDialog" class="dialog-mask" style="position: fixed; top: 0; left: 0; width: 100vw; height: 100vh; background: rgba(0,0,0,0.5); display: flex; align-items: center; justify-content: center; z-index: 9999;">
      <div class="dialog-box" style="background: #1e1e24; border: 1px solid rgba(255,255,255,0.1); padding: 20px; border-radius: 8px; width: 450px; color: #fff;">
        <h3 style="margin-bottom: 15px; font-size: 18px; color: #fff;">申请退款售后</h3>
        <div style="margin-bottom: 15px;">
          <label style="display: block; margin-bottom: 5px; font-size: 14px; color: #ccc;">退款原因</label>
          <select v-model="refundReason" style="width: 100%; padding: 8px; border-radius: 4px; background: #2c2c35; color: #fff; border: 1px solid rgba(255,255,255,0.2);">
            <option value="商品不想要了/买错了">商品不想要了/买错了</option>
            <option value="商品有破损/质量问题">商品有破损/质量问题</option>
            <option value="快递迟迟未送达">快递迟迟未送达</option>
            <option value="商家缺货协商退款">商家缺货协商退款</option>
          </select>
        </div>
        <div style="margin-bottom: 15px;">
          <label style="display: block; margin-bottom: 5px; font-size: 14px; color: #ccc;">退款凭证</label>
          <input v-model="refundProof" style="width: 100%; padding: 8px; border-radius: 4px; background: #2c2c35; color: #fff; border: 1px solid rgba(255,255,255,0.2);" />
        </div>
        <div style="display: flex; justify-content: flex-end; gap: 10px;">
          <button @click="showRefundDialog = false" :disabled="isSubmittingRefund" style="padding: 6px 12px; background: #7f8c8d; border: none; border-radius: 4px; color: white; cursor: pointer;">取消</button>
          <button @click="submitRefund" :disabled="isSubmittingRefund" style="padding: 6px 12px; background: #e67e22; border: none; border-radius: 4px; color: white; cursor: pointer;">{{ isSubmittingRefund ? '提交中...' : '提交退款申请' }}</button>
        </div>
      </div>
    </div>

    <!-- Confirm Receive Modal -->
    <Modal
      v-if="showConfirmModal"
      ref="confirmModalRef"
      title="确认收货"
      confirmText="确认收货"
      @confirm="executeConfirmReceive"
      @cancel="showConfirmModal = false"
    >
      您确定已收到商品并确认收货吗？
    </Modal>
  </div>
</template>

<style scoped>
.detail-container {
  max-width: 1200px;
  margin: 0 auto;
  padding: var(--spacing-section) var(--spacing-lg);
}

.top-row {
  display: flex;
  align-items: center;
  gap: var(--spacing-md);
  margin-bottom: var(--spacing-lg);
}

.detail-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 340px;
  gap: var(--spacing-lg);
}

.main-column,
.side-column {
  display: flex;
  flex-direction: column;
  gap: var(--spacing-md);
}

.detail-card {
  padding: var(--spacing-md) !important;
}

.card-title-row,
.line-item,
.summary-row,
.summary-total,
.pay-box {
  display: flex;
  justify-content: space-between;
  gap: var(--spacing-sm);
  align-items: center;
}

.order-id,
.item-name,
.event-name {
  font-weight: 600;
  color: var(--colors-ink);
}

.muted-label,
.empty-inline {
  font-size: 13px;
  color: var(--colors-muted);
}

.address-box,
.items-list,
.timeline {
  margin-top: var(--spacing-md);
}

.address-box {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: var(--spacing-sm);
  background: var(--colors-surface-soft);
  border-radius: 4px;
}

.line-item {
  padding: var(--spacing-sm) 0;
  border-top: 1px solid var(--colors-hairline-soft);
}

.item-money {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
}

.discount {
  color: var(--colors-coral);
  font-size: 13px;
}

.section-title {
  margin-bottom: var(--spacing-sm);
}

.summary-row,
.summary-total {
  padding: 8px 0;
  border-bottom: 1px solid var(--colors-hairline-soft);
}

.summary-total strong {
  font-size: 20px;
}

.pay-box {
  margin-top: var(--spacing-md);
}

.pay-hint {
  margin-top: var(--spacing-xs);
  font-size: 13px;
  color: var(--colors-muted);
  text-align: right;
}

.timeline-row {
  position: relative;
  display: grid;
  grid-template-columns: 16px 1fr;
  gap: var(--spacing-sm);
  padding: 0 0 var(--spacing-md);
}

.dot {
  width: 9px;
  height: 9px;
  margin-top: 5px;
  border-radius: 999px;
  background: var(--colors-coral);
}

.empty-state {
  padding: 72px 20px;
  text-align: center;
  color: var(--colors-muted);
  background: var(--colors-surface-soft);
  border-radius: 8px;
}

.skeleton {
  display: block;
  border-radius: 4px;
  background: linear-gradient(90deg, var(--colors-surface-soft) 25%, var(--colors-hairline-soft) 37%, var(--colors-surface-soft) 63%);
  background-size: 400% 100%;
  animation: shimmer 1.4s ease infinite;
}

.skeleton-order-card {
  min-height: 230px;
}

.skeleton-timeline-card {
  min-height: 190px;
}

.skeleton-summary-card {
  min-height: 260px;
}

.skeleton-payment-card {
  min-height: 190px;
}

.skeleton-aftersale-card {
  min-height: 130px;
}

.skeleton-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--spacing-sm);
  padding: 8px 0;
}

.skeleton-row-head {
  padding: 0 0 var(--spacing-md);
}

.skeleton-line {
  width: 55%;
  height: 14px;
}

.skeleton-line-wide {
  width: 72%;
}

.skeleton-line-sm {
  width: 32%;
}

.skeleton-line-xs {
  width: 24%;
}

.skeleton-badge {
  width: 64px;
  height: 28px;
  border-radius: 999px;
}

.skeleton-address {
  width: 100%;
  height: 58px;
  margin-bottom: var(--spacing-md);
}

.skeleton-button {
  width: 120px;
  height: 36px;
  margin: var(--spacing-md) 0 0 auto;
  border-radius: 999px;
}

.skeleton-timeline-row {
  display: grid;
  grid-template-columns: 16px 1fr;
  gap: var(--spacing-sm);
  padding: var(--spacing-md) 0 0;
}

.skeleton-dot {
  width: 9px;
  height: 9px;
  margin-top: 3px;
  border-radius: 999px;
}

@keyframes shimmer {
  0% {
    background-position: 100% 0;
  }
  100% {
    background-position: 0 0;
  }
}

.review-dialog-title,
.review-sku-title,
.review-field {
  margin-bottom: 15px;
}

.review-dialog-title {
  font-size: 18px;
  color: #fff;
}

.review-sku-title {
  font-weight: bold;
  color: #f39c12;
}

.review-label {
  display: block;
  margin-bottom: 5px;
  font-size: 14px;
  color: #ccc;
}

.review-input {
  width: 100%;
  padding: 8px;
  border-radius: 4px;
  background: #2c2c35;
  color: #fff;
  border: 1px solid rgba(255,255,255,0.2);
}

.review-textarea {
  resize: vertical;
}

.review-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
}

.review-button {
  padding: 6px 12px;
  border: none;
  border-radius: 4px;
  color: white;
  cursor: pointer;
}

.review-button-muted {
  background: #7f8c8d;
}

.review-button-primary {
  background: #e67e22;
}

@media (max-width: 900px) {
  .detail-grid {
    grid-template-columns: 1fr;
  }
}
</style>
