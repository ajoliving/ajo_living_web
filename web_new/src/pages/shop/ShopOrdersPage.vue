<!--
 * 會員商城訂單。
 * 1. 查閱訂單、開始線上付款和查詢付款狀態。
 * 2. 按訂單目前狀態提供取消操作。
-->
<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useI18n } from 'vue-i18n';
import {
  cancelGuestShopOrder, cancelShopOrder, fetchGuestShopOrder, fetchShopOrder, fetchShopOrders,
  refreshGuestShopPayment, refreshShopPayment,
} from '@/httpapis/shop';
import { SHOP_PAGE_SIZE, type ShopOrder } from '@/model/shop';
import QrCodeImage from '@/shared/components/base/QrCodeImage.vue';
import ShopOrderCard from './ShopOrderCard.vue';
import { shopErrorKey } from './shop_format';
import { guestOrderToken, rememberGuestOrder, validGuestToken } from './shop_guest';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const page = ref(1);
const records = ref<ShopOrder[]>([]);
const total = ref(0);
const loading = ref(true);
const error = ref('');
const feedback = ref('');
const busy = ref('');
const refresh = ref(0);
const guest = computed(() => route.path?.startsWith('/shop/guest-orders') ?? false);
const guestID = ref('');
const enteredKey = ref('');
const showGuestKey = ref(false);
const submittedGuest = ref<{ id: string; key: string }>();
const orderKey = computed(() => {
  const id = typeof route.params.id === 'string' ? route.params.id : '';
  if (!guest.value || !id) return '';
  return submittedGuest.value?.id === id ? submittedGuest.value.key : guestOrderToken(id);
});
const payment = computed(() => records.value.find((order) => order.id === route.params.id)?.payment);
const payDataType = computed(() => payment.value?.pay_data_type?.trim().toLowerCase());
const qrText = computed(() => payDataType.value === 'codeurl' ? payment.value?.pay_data : undefined);
const hostedPaymentURL = computed(() => {
  const data = payment.value?.pay_data;
  if (!data || (payDataType.value !== 'payurl' && payDataType.value !== 'codeimgurl')) return undefined;
  try {
    const url = new URL(data);
    return url.protocol === 'https:' && !url.username && !url.password ? url.href : undefined;
  } catch {
    return undefined;
  }
});

// 1. 載入訂單並在付款頁返回時核對已開始的付款。
watch([() => route.params.id, () => route.query.payment, page, refresh, guest, orderKey], async ([id, returnSource, , , guestOrder, key], _, onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  loading.value = true;
  error.value = '';
  if (guestOrder && (!id || !key)) {
    records.value = [];
    total.value = 0;
    loading.value = false;
    if (typeof id === 'string') guestID.value = id;
    return;
  }
  try {
    const data = id
      ? { items: [guestOrder ? await fetchGuestShopOrder(String(id), key) : await fetchShopOrder(String(id))], total: 1 }
      : await fetchShopOrders(page.value);
    if (!current) return;
    records.value = data.items;
    total.value = data.total;
    const order = data.items[0];
    if (guestOrder && order) rememberGuestOrder(order.id, key);
    if (id && returnSource === 'return' && order?.payment?.status === 'pending' && order.payment.started) {
      try {
        const updated = guestOrder ? await refreshGuestShopPayment(order.id, key) : await refreshShopPayment(order.id);
        if (current) records.value = [updated];
      } catch (cause) {
        if (current) feedback.value = shopErrorKey(cause);
      }
    }
  } catch (cause) {
    if (current) {
      records.value = [];
      error.value = shopErrorKey(cause);
      if (guestOrder && typeof id === 'string') guestID.value = id;
    }
  } finally {
    if (current) loading.value = false;
  }
}, { immediate: true });

async function lookUpGuestOrder() {
  const id = guestID.value.trim().toUpperCase();
  const key = enteredKey.value.trim().toLowerCase();
  if (!/^[0-9A-HJKMNP-TV-Z]{26}$/.test(id) || !validGuestToken(key)) {
    error.value = 'shop.invalidGuestLookup';
    return;
  }
  submittedGuest.value = { id, key };
  enteredKey.value = '';
  if (route.params.id !== id) await router.push(`/shop/guest-orders/${id}`);
  else refresh.value += 1;
}

// 2. 開始付款或查詢同一筆付款。
async function checkPayment(order: ShopOrder) {
  if (busy.value) return;
  busy.value = order.id;
  feedback.value = '';
  try {
    const updated = guest.value ? await refreshGuestShopPayment(order.id, orderKey.value) : await refreshShopPayment(order.id);
    records.value = records.value.map((item) => item.id === updated.id ? updated : item);
  } catch (cause) {
    feedback.value = shopErrorKey(cause);
  } finally {
    busy.value = '';
  }
}

// 3. 取消未完成的訂單。
async function cancel(order: ShopOrder) {
  if (busy.value || !window.confirm(t('shop.confirmCancel'))) return;
  busy.value = order.id;
  feedback.value = '';
  try {
    const updated = guest.value ? await cancelGuestShopOrder(order.id, orderKey.value) : await cancelShopOrder(order.id);
    records.value = records.value.map((item) => item.id === updated.id ? updated : item);
  } catch (cause) {
    feedback.value = shopErrorKey(cause);
    refresh.value += 1;
  } finally {
    busy.value = '';
  }
}
</script>

<template>
  <RouterLink v-if="route.params.id" class="shop-back" :to="guest ? '/shop/guest-orders' : '/shop/orders'">
    {{ t(guest ? 'shop.guestOrders' : 'shop.orders') }}
  </RouterLink>
  <header class="shop-heading shop-heading-compact"><h1>{{ t(route.params.id && records.length ? 'shop.orderDetails' : guest ? 'shop.guestOrders' : 'shop.orders') }}</h1></header>
  <p v-if="feedback" class="shop-message" role="alert">{{ t(feedback) }}</p>
  <p v-if="loading" role="status">{{ t('shop.loading') }}</p>
  <form v-else-if="guest && !records.length" class="shop-form shop-panel" @submit.prevent="lookUpGuestOrder">
    <p v-if="error" role="alert">{{ t(error) }}</p>
    <label>{{ t('shop.orderNumber') }} <input v-model="guestID" maxlength="26" autocomplete="off" required></label>
    <label>{{ t('shop.guestOrderKey') }} <input v-model="enteredKey" type="password" maxlength="64" autocomplete="off" required></label>
    <button class="shop-primary" type="submit">{{ t('shop.lookupOrder') }}</button>
  </form>
  <div v-else-if="error" class="shop-message" role="alert">
    {{ t(error) }} <button class="shop-secondary" type="button" @click="refresh += 1">{{ t('shop.retry') }}</button>
  </div>
  <p v-else-if="!records.length" class="shop-message">{{ t('shop.emptyOrders') }}</p>
  <div v-else class="shop-order-list">
    <ShopOrderCard v-for="order in records" :key="order.id" :order="order" :link="!route.params.id">
      <div v-if="guest" class="shop-guest-key">
        <p class="shop-muted">{{ t('shop.keepGuestKey') }}</p>
        <button class="shop-secondary" type="button" :aria-expanded="showGuestKey" @click="showGuestKey = !showGuestKey">
          {{ t(showGuestKey ? 'shop.hideGuestKey' : 'shop.showGuestKey') }}
        </button>
        <label v-if="showGuestKey">{{ t('shop.guestOrderKey') }}
          <input :value="orderKey" readonly @focus="($event.target as HTMLInputElement).select()">
        </label>
      </div>
      <template v-if="route.params.id && order.status === 'placed' && order.payment?.status === 'pending'">
        <div v-if="qrText || (hostedPaymentURL && payDataType === 'codeimgurl')" class="shop-payment-qr">
          <p class="shop-muted">{{ t('shop.paymentQr') }}</p>
          <QrCodeImage v-if="qrText" :key="qrText" :text="qrText" :alt="t('shop.paymentQrAlt')" :size="220" />
          <img v-else :src="hostedPaymentURL" :alt="t('shop.paymentQrAlt')" referrerpolicy="no-referrer">
        </div>
        <p v-else-if="order.payment.started && !hostedPaymentURL" class="shop-muted">
          {{ t('shop.paymentEntryUnavailable') }}
        </p>
        <div class="shop-actions">
          <a v-if="hostedPaymentURL && payDataType === 'payurl'" class="shop-primary" :href="hostedPaymentURL" rel="noreferrer">
            {{ t('shop.continuePayment') }}
          </a>
          <button class="shop-secondary" type="button" :disabled="Boolean(busy)" @click="checkPayment(order)">
            {{ t(busy ? 'shop.loading' : order.payment.started ? 'shop.checkPayment' : 'shop.startPayment') }}
          </button>
        </div>
      </template>
      <div v-if="(order.status === 'placed' || order.status === 'ready_for_pickup') && order.payment?.status !== 'paid'" class="shop-actions">
        <button class="shop-secondary" type="button" :disabled="Boolean(busy)" @click="cancel(order)">{{ t('shop.cancelOrder') }}</button>
      </div>
    </ShopOrderCard>
  </div>
  <div v-if="!guest && !route.params.id && total > SHOP_PAGE_SIZE" class="shop-pages">
    <button class="shop-secondary" type="button" :disabled="loading || page <= 1" @click="page -= 1">{{ t('shop.previous') }}</button>
    <span>{{ t('shop.page', { page }) }}</span>
    <button class="shop-secondary" type="button" :disabled="loading || page * SHOP_PAGE_SIZE >= total" @click="page += 1">{{ t('shop.next') }}</button>
  </div>
</template>
