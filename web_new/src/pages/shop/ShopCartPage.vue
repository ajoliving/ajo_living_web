<!--
 * 商城購物車和結帳。
 * 1. 載入目前可購買商品及付款方式。
 * 2. 建立訂單並保留失敗重試所用的請求識別。
-->
<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { isAxiosError } from 'axios';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import { fetchShopFulfilment, fetchShopLoyalty, fetchShopPaymentOptions, fetchShopProduct, placeGuestShopOrder, placeShopOrder } from '@/httpapis/shop';
import {
  SHOP_PAYMENT_CHANNELS, type ShopCheckout, type ShopCheckoutItem, type ShopDelivery, type ShopFulfilment,
  type ShopFulfilmentSettings, type ShopLoyalty, type ShopPaymentChannel, type ShopProduct,
} from '@/model/shop';
import { useSessionStore } from '@/stores/session';
import { readShopPurchaseLine, shopCartKey, useShopCart } from './shop_cart';
import { shopErrorKey, shopMoney, shopName } from './shop_format';
import { newGuestToken, rememberGuestOrder, validGuestToken } from './shop_guest';
import ShopSFPickupMap from './ShopSFPickupMap.vue';

const { locale, t } = useI18n();
const router = useRouter();
const route = useRoute();
const cart = useShopCart();
const session = useSessionStore();
const products = ref<Record<string, ShopProduct>>({});
const unavailable = ref<Set<string>>(new Set());
const loading = ref(false);
const loadError = ref(false);
const submitting = ref(false);
const feedback = ref('');
const refresh = ref(0);
const refreshPaymentOptions = ref(0);
const paymentOptions = ref<ShopPaymentChannel[]>([]);
const paymentChannel = ref<ShopPaymentChannel>();
const paymentOptionsState = ref<'loading' | 'ready' | 'error'>('loading');
const delivery = reactive<ShopDelivery>({ recipient: '', phone: '', address: '' });
const fulfilment = ref<ShopFulfilment>('delivery');
const pickupCode = ref('');
const fulfilmentSettings = ref<ShopFulfilmentSettings>();
const loyalty = ref<ShopLoyalty>();
const loyaltyUnavailable = ref(false);
const refreshLoyalty = ref(0);
const pointsInput = ref<number | ''>(0);
type RetryOrder = { key: string; guestToken?: string };
const retryKeys = new Map<string, RetryOrder>();
const RETRY_STORAGE = 'ajo.shop.checkout.v1';

const signedIn = computed(() => session.isAuthenticated);
const directCheckout = computed(() => route.query.buy !== undefined);
const purchaseLine = computed(() => readShopPurchaseLine(route.query.buy, route.query.variant, route.query.quantity));
const checkoutLines = computed(() => directCheckout.value ? (purchaseLine.value ? [purchaseLine.value] : []) : cart.lines);
const cartLines = computed(() => checkoutLines.value.map((line) => {
  const product = products.value[line.id];
  const variant = line.variantID ? product?.variants?.find((item) => item.id === line.variantID) : undefined;
  const offer = line.variantID || product?.has_variants ? variant : product;
  return { ...line, product, variant, offer };
}));
const subtotal = computed(() => cartLines.value.reduce((sum, line) => sum + (line.offer?.price_cents ?? 0) * line.quantity, 0));
const shippingFee = computed(() => {
  const settings = fulfilmentSettings.value;
  return fulfilment.value === 'store_pickup' || !settings || subtotal.value >= settings.free_shipping_min_cents
    ? 0 : settings.delivery_fee_cents;
});
const redemptionStep = computed(() => {
  const rate = loyalty.value?.points_per_hkd ?? 1;
  let divisor = rate;
  let remainder = 100;
  while (remainder) [divisor, remainder] = [remainder, divisor % remainder];
  return rate / divisor;
});
const maxPoints = computed(() => {
  const rules = loyalty.value;
  if (!rules) return 0;
  const limit = Math.min(Math.max(0, rules.balance), Math.floor(subtotal.value * rules.points_per_hkd / 100));
  return Math.floor(limit / redemptionStep.value) * redemptionStep.value;
});
const pointsUsed = computed(() => Number(pointsInput.value));
watch(maxPoints, (max) => { if (pointsUsed.value > max) pointsInput.value = max; });
const validRedemption = computed(() => Number.isInteger(pointsUsed.value) && pointsUsed.value >= 0 &&
  pointsUsed.value <= maxPoints.value && pointsUsed.value % redemptionStep.value === 0);
const discount = computed(() => loyalty.value && validRedemption.value ? pointsUsed.value * 100 / loyalty.value.points_per_hkd : 0);
const reward = computed(() => loyalty.value ? Math.floor((subtotal.value - discount.value) * loyalty.value.reward_per_hkd / 100) : 0);
const total = computed(() => subtotal.value + shippingFee.value - discount.value);
const canPlaceOrder = computed(() => signedIn.value || paymentOptions.value.length > 0);
const checkoutAvailable = computed(() =>
  !loading.value && !loadError.value && checkoutLines.value.length > 0 && paymentOptionsState.value === 'ready' && !!fulfilmentSettings.value &&
  canPlaceOrder.value && (fulfilment.value !== 'sf_pickup' || !!pickupCode.value) &&
  validRedemption.value && (total.value === 0 || !paymentOptions.value.length || (paymentChannel.value && paymentOptions.value.includes(paymentChannel.value))) &&
  cartLines.value.every((line) => (line.offer?.stock ?? 0) >= line.quantity),
);

watch([() => signedIn.value ? session.currentUser.public_id : '', () => checkoutLines.value.length > 0, refreshLoyalty], async ([member, hasItems], _, onCleanup) => {
  loyalty.value = undefined;
  loyaltyUnavailable.value = false;
  pointsInput.value = 0;
  if (!member || !hasItems) return;
  let current = true;
  onCleanup(() => { current = false; });
  try {
    const rules = await fetchShopLoyalty();
    if (current) loyalty.value = rules;
  } catch {
    if (current) loyaltyUnavailable.value = true;
  }
}, { immediate: true });

watch([() => [...new Set(checkoutLines.value.map((line) => line.id))].join(','), refresh], async ([ids], _, onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  loading.value = true;
  loadError.value = false;
  products.value = {};
  unavailable.value = new Set();
  const productIDs = ids ? ids.split(',') : [];
  const results = await Promise.allSettled(productIDs.map(fetchShopProduct));
  if (!current) return;
  results.forEach((result, index) => {
    const id = productIDs[index];
    if (!id) return;
    if (result.status === 'fulfilled') products.value[id] = result.value;
    else if (isAxiosError(result.reason) && result.reason.response?.status === 404) unavailable.value.add(id);
    else loadError.value = true;
  });
  loading.value = false;
}, { immediate: true });

// 1. 由商城提供可用付款方式，載入失敗時停止結帳。
watch([() => checkoutLines.value.length > 0, refreshPaymentOptions], async ([hasItems], _, onCleanup) => {
  if (!hasItems) return;
  let current = true;
  onCleanup(() => { current = false; });
  paymentOptionsState.value = 'loading';
  try {
    const [channels, settings] = await Promise.all([fetchShopPaymentOptions(), fetchShopFulfilment()]);
    if (!current) return;
    if (!Array.isArray(channels)) {
      paymentOptionsState.value = 'error';
      return;
    }
    const usable = SHOP_PAYMENT_CHANNELS.filter((channel) => channels.includes(channel));
    if (channels.length && !usable.length) {
      paymentOptionsState.value = 'error';
      return;
    }
    paymentOptions.value = usable;
    fulfilmentSettings.value = settings;
    if ((fulfilment.value === 'store_pickup' && !settings.store_pickup_address) ||
        (fulfilment.value === 'sf_pickup' && !settings.sf_pickup_available)) fulfilment.value = 'delivery';
    if (!paymentChannel.value || !usable.includes(paymentChannel.value)) paymentChannel.value = usable[0];
    paymentOptionsState.value = 'ready';
  } catch {
    if (current) paymentOptionsState.value = 'error';
  }
}, { immediate: true });

// 2. 將付款方式納入訂單重試識別。
async function requestKey(input: Omit<ShopCheckout, 'request_key'>, guest: boolean) {
  const payload = { ...input, buyer: guest ? 'guest' : session.currentUser.public_id };
  const bytes = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(JSON.stringify(payload)));
  const fingerprint = Array.from(new Uint8Array(bytes), (value) => value.toString(16).padStart(2, '0')).join('');
  let retry = retryKeys.get(fingerprint);
  try {
    const saved: Partial<RetryOrder> & { fingerprint?: string } = JSON.parse(sessionStorage.getItem(RETRY_STORAGE) ?? '{}');
    if (saved.fingerprint === fingerprint && saved.key && /^[a-f0-9-]{36}$/i.test(saved.key) &&
      (!guest || validGuestToken(saved.guestToken ?? ''))) retry = { key: saved.key, guestToken: saved.guestToken };
  } catch {
    // Retain the in-memory key when session storage is unavailable.
  }
  retry ??= { key: crypto.randomUUID(), guestToken: guest ? newGuestToken() : undefined };
  retryKeys.set(fingerprint, retry);
  try {
    sessionStorage.setItem(RETRY_STORAGE, JSON.stringify({ fingerprint, ...retry }));
  } catch {
    // Retries in this tab still reuse their key.
  }
  return { ...retry, fingerprint };
}

// 3. 下單成功後前往訂單詳情。
async function submitOrder() {
  if (!checkoutAvailable.value || submitting.value) return;
  submitting.value = true;
  feedback.value = '';
  const fromCart = !directCheckout.value;
  const items: ShopCheckoutItem[] = cartLines.value.map((line) => ({
    product_id: line.id,
    variant_id: line.variantID,
    quantity: line.quantity,
    unit_price_cents: line.offer!.price_cents,
  })).sort((a, b) => shopCartKey(a.product_id, a.variant_id).localeCompare(shopCartKey(b.product_id, b.variant_id)));
  try {
    const guest = !signedIn.value;
    const payload = {
      recipient: delivery.recipient.trim(),
      phone: delivery.phone.replace(/[ -]/g, '').replace(/^\+852/, ''),
      address: fulfilment.value === 'delivery' ? delivery.address.trim() : '',
      items, payment_channel: total.value > 0 ? paymentChannel.value : undefined, fulfilment: fulfilment.value,
      pickup_code: fulfilment.value === 'sf_pickup' ? pickupCode.value : undefined,
      shipping_fee_cents: shippingFee.value,
      ...(loyalty.value && !guest ? {
        points_used: pointsUsed.value || undefined,
        points_discount_cents: pointsUsed.value ? discount.value : undefined,
        reward_points: reward.value,
      } : {}),
    };
    const { key, guestToken, fingerprint } = await requestKey(payload, guest);
    const input = { ...payload, request_key: key };
    const order = guest ? await placeGuestShopOrder(input, guestToken!) : await placeShopOrder(input);
    if (guestToken) rememberGuestOrder(order.id, guestToken);
    retryKeys.delete(fingerprint);
    try {
      const saved: { key?: string } = JSON.parse(sessionStorage.getItem(RETRY_STORAGE) ?? '{}');
      if (saved.key === key) sessionStorage.removeItem(RETRY_STORAGE);
    } catch {
      // 下單結果不受重試儲存項目的清理影響。
    }
    if (fromCart) items.forEach((item) => cart.remove(item.product_id, item.variant_id));
    await router.push(`/shop/${guest ? 'guest-orders' : 'orders'}/${order.id}`);
  } catch (error) {
    feedback.value = shopErrorKey(error);
    if (['shop.notFound', 'shop.stockChanged', 'shop.priceChanged', 'shop.optionUnavailable'].includes(feedback.value)) refresh.value += 1;
    if (['shop.shippingChanged', 'shop.pickupUnavailable', 'shop.sfPointsUnavailable'].includes(feedback.value)) {
      pickupCode.value = '';
      refreshPaymentOptions.value += 1;
    }
    if (['shop.pointsChanged', 'shop.insufficientPoints'].includes(feedback.value)) refreshLoyalty.value += 1;
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <header class="shop-heading shop-heading-compact">
    <h1>{{ t(directCheckout ? 'shop.buyNow' : 'shop.cart') }}</h1>
    <RouterLink v-if="directCheckout" class="shop-back" to="/shop/cart">{{ t('shop.cart') }}</RouterLink>
  </header>
  <p v-if="feedback" class="shop-message" role="alert">{{ t(feedback) }}</p>
  <p v-if="!checkoutLines.length" class="shop-message">
    {{ t(directCheckout ? 'shop.invalidPurchase' : 'shop.emptyCart') }} <RouterLink to="/shop">{{ t('shop.backToShop') }}</RouterLink>
  </p>
  <div v-else class="shop-checkout">
    <div>
      <p v-if="loading" role="status">{{ t('shop.loading') }}</p>
      <p v-if="loadError" class="shop-message" role="alert">
        {{ t('shop.requestFailed') }}
        <button class="shop-secondary" type="button" :disabled="submitting" @click="refresh += 1">{{ t('shop.retry') }}</button>
      </p>
      <ul class="shop-list">
        <li v-for="line in cartLines" :key="shopCartKey(line.id, line.variantID)" class="shop-line">
          <div>
            <RouterLink v-if="line.product" :to="`/shop/products/${line.id}`">
              {{ shopName(line.product, locale) }}
            </RouterLink>
            <p v-else-if="unavailable.has(line.id)">{{ t('shop.notFound') }}</p>
            <p v-if="line.variant" class="shop-muted">{{ shopName(line.variant, locale) }}</p>
            <p v-if="line.offer" class="shop-muted">
              {{ shopMoney(line.offer.price_cents, locale) }}
            </p>
            <p v-if="line.product && !line.offer" class="shop-muted">{{ t('shop.optionUnavailable') }}</p>
            <p v-else-if="line.offer && line.offer.stock < line.quantity" class="shop-muted">
              {{ t('shop.stockChanged') }}
            </p>
          </div>
          <p v-if="directCheckout">{{ t('shop.itemQuantity', { quantity: line.quantity }) }}</p>
          <label v-else-if="line.offer" class="shop-quantity">{{ t('shop.quantity') }}
            <input :value="line.quantity" type="number" min="1" :max="Math.min(line.offer.stock, 99)"
              :disabled="submitting || line.offer.stock === 0"
              @change="cart.setQuantity(line.id, ($event.target as HTMLInputElement).valueAsNumber, line.offer.stock, line.variantID); ($event.target as HTMLInputElement).value = String(line.quantity)">
          </label>
          <button v-if="!directCheckout" class="shop-secondary" type="button" :disabled="submitting" @click="cart.remove(line.id, line.variantID)">{{ t('shop.remove') }}</button>
        </li>
      </ul>
    </div>

    <form class="shop-form shop-panel" @submit.prevent="submitOrder">
      <h2>{{ t('shop.checkout') }}</h2>
      <p v-if="paymentOptionsState === 'loading'" class="shop-muted" role="status">{{ t('shop.loading') }}</p>
      <div v-else-if="paymentOptionsState === 'error'" class="shop-message" role="alert">
        {{ t('shop.paymentOptionsUnavailable') }}
        <button class="shop-secondary" type="button" :disabled="submitting" @click="refreshPaymentOptions += 1">{{ t('shop.retry') }}</button>
      </div>
      <template v-if="canPlaceOrder && paymentOptionsState === 'ready' && fulfilmentSettings">
        <p v-if="!signedIn" class="shop-muted">
          {{ t('shop.guestCheckout') }} · <RouterLink :to="{ path: '/login', query: { redirect: route.fullPath } }">{{ t('shop.signInToCheckout') }}</RouterLink>
        </p>
        <label>{{ t('shop.recipient') }}
          <input v-model="delivery.recipient" autocomplete="shipping name" :disabled="submitting" required maxlength="80">
        </label>
        <label>{{ t('shop.phone') }}
          <input v-model="delivery.phone" autocomplete="shipping tel" type="tel" :disabled="submitting" required maxlength="24" placeholder="+852">
        </label>
        <label>{{ t('shop.fulfilmentLabel') }}
          <select v-model="fulfilment" :disabled="submitting">
            <option value="delivery">{{ t('shop.fulfilment.delivery') }}</option>
            <option v-if="fulfilmentSettings.sf_pickup_available" value="sf_pickup">{{ t('shop.fulfilment.sf_pickup') }}</option>
            <option v-if="fulfilmentSettings.store_pickup_address" value="store_pickup">{{ t('shop.fulfilment.store_pickup') }}</option>
          </select>
        </label>
        <p v-if="fulfilment !== 'store_pickup' && fulfilmentSettings.delivery_fee_cents" class="shop-muted">
          {{ t('shop.freeShippingAt', { amount: shopMoney(fulfilmentSettings.free_shipping_min_cents, locale) }) }}
        </p>
        <label v-if="fulfilment === 'delivery'">{{ t('shop.deliveryAddress') }}
          <input v-model="delivery.address" autocomplete="shipping street-address" :disabled="submitting" required maxlength="300">
        </label>
        <div v-else-if="fulfilment === 'store_pickup'" class="shop-picked-point">
          <strong>{{ fulfilmentSettings.store_pickup_name }}</strong>
          <p>{{ fulfilmentSettings.store_pickup_address }}</p>
        </div>
        <ShopSFPickupMap v-else v-model="pickupCode" :disabled="submitting" :key="refreshPaymentOptions" />
        <div v-if="loyalty" class="shop-checkout-points">
          <p>{{ t('shop.pointsBalance', { count: loyalty.balance }) }}</p>
          <p class="shop-muted">{{ t('shop.pointsRates', { redemption: loyalty.points_per_hkd, reward: loyalty.reward_per_hkd }) }}</p>
          <div v-if="maxPoints" class="shop-points-input">
            <label>{{ t('shop.pointsToUse') }}
              <input v-model.number="pointsInput" type="number" inputmode="numeric" min="0" :max="maxPoints" :step="redemptionStep" :disabled="submitting">
            </label>
            <button class="shop-secondary" type="button" :disabled="submitting" @click="pointsInput = maxPoints">{{ t('shop.useMaxPoints') }}</button>
          </div>
          <p v-if="!validRedemption" role="alert">{{ t('shop.invalidPointsAmount') }}</p>
        </div>
        <div v-else-if="loyaltyUnavailable" class="shop-message">
          {{ t('shop.pointsUnavailable') }} <button type="button" class="shop-secondary" :disabled="submitting" @click="refreshLoyalty += 1">{{ t('shop.retry') }}</button>
        </div>
        <label v-if="total > 0 && paymentOptions.length">{{ t('shop.paymentMethod') }}
          <select v-model="paymentChannel" :disabled="submitting" required>
            <option v-for="channel in paymentOptions" :key="channel" :value="channel">{{ t(`shop.paymentChannels.${channel}`) }}</option>
          </select>
        </label>
        <p v-else-if="total === 0 && discount" class="shop-muted">{{ t('shop.paidWithPoints') }}</p>
        <p v-else-if="!paymentOptions.length" class="shop-muted">{{ t('shop.cod') }}</p>
        <dl class="shop-totals">
          <div><dt>{{ t('shop.subtotal') }}</dt><dd>{{ shopMoney(subtotal, locale) }}</dd></div>
          <div><dt>{{ t('shop.shippingFee') }}</dt><dd>{{ shopMoney(shippingFee, locale) }}</dd></div>
          <div v-if="discount"><dt>{{ t('shop.pointsDiscount') }}</dt><dd>−{{ shopMoney(discount, locale) }}</dd></div>
          <div><dt>{{ t('shop.total') }}</dt><dd>{{ shopMoney(total, locale) }}</dd></div>
          <div v-if="reward"><dt>{{ t('shop.expectedReward') }}</dt><dd>{{ t('shop.pointsCount', { count: reward }) }}</dd></div>
        </dl>
        <button class="shop-primary" type="submit" :disabled="!checkoutAvailable || submitting">
          {{ t(submitting ? 'shop.saving' : 'shop.placeOrder') }}
        </button>
      </template>
      <template v-else-if="!signedIn && paymentOptionsState === 'ready'">
        <p class="shop-muted" role="status">{{ t('shop.guestPaymentUnavailable') }}</p>
        <RouterLink class="shop-primary" :to="{ path: '/login', query: { redirect: route.fullPath } }">
          {{ t('shop.signInToCheckout') }}
        </RouterLink>
      </template>
    </form>
  </div>
</template>
