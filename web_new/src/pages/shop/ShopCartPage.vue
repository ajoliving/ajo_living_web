<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { isAxiosError } from 'axios';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';
import { fetchShopProduct, placeShopOrder } from '@/httpapis/shop';
import type { ShopCheckoutItem, ShopDelivery, ShopProduct } from '@/model/shop';
import { useSessionStore } from '@/stores/session';
import { useShopCart } from './shop_cart';
import { shopErrorKey, shopMoney, shopName } from './shop_format';

const { locale, t } = useI18n();
const router = useRouter();
const cart = useShopCart();
const session = useSessionStore();
const products = ref<Record<string, ShopProduct>>({});
const unavailable = ref<Set<string>>(new Set());
const loading = ref(false);
const loadError = ref(false);
const submitting = ref(false);
const feedback = ref('');
const refresh = ref(0);
const delivery = reactive<ShopDelivery>({ recipient: '', phone: '', address: '' });
const retryKeys = new Map<string, string>();
const RETRY_STORAGE = 'ajo.shop.checkout.v1';

const signedIn = computed(() => session.isAuthenticated);
const total = computed(() => cart.lines.reduce((sum, line) => sum + (products.value[line.id]?.price_cents ?? 0) * line.quantity, 0));
const checkoutAvailable = computed(() =>
  !loading.value && !loadError.value && cart.lines.length > 0 &&
  cart.lines.every((line) => (products.value[line.id]?.stock ?? 0) >= line.quantity),
);

watch([() => cart.lines.map((line) => line.id).join(','), refresh], async ([ids], _, onCleanup) => {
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

async function requestKey(items: ShopCheckoutItem[]) {
  const payload = {
    buyer: session.currentUser.public_id,
    recipient: delivery.recipient.trim(),
    phone: delivery.phone.replace(/[ -]/g, '').replace(/^\+852/, ''),
    address: delivery.address.trim(),
    items,
  };
  const bytes = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(JSON.stringify(payload)));
  const fingerprint = Array.from(new Uint8Array(bytes), (value) => value.toString(16).padStart(2, '0')).join('');
  let key = retryKeys.get(fingerprint);
  try {
    const saved: { fingerprint?: string; key?: string } = JSON.parse(sessionStorage.getItem(RETRY_STORAGE) ?? '{}');
    if (saved.fingerprint === fingerprint && saved.key && /^[a-f0-9-]{36}$/i.test(saved.key)) key = saved.key;
  } catch {
    // Retain the in-memory key when session storage is unavailable.
  }
  key ??= crypto.randomUUID();
  retryKeys.set(fingerprint, key);
  try {
    sessionStorage.setItem(RETRY_STORAGE, JSON.stringify({ fingerprint, key }));
  } catch {
    // Retries in this tab still reuse their key.
  }
  return key;
}

async function submitOrder() {
  if (!checkoutAvailable.value || submitting.value || !signedIn.value) return;
  submitting.value = true;
  feedback.value = '';
  const items: ShopCheckoutItem[] = cart.lines.map((line) => ({
    product_id: line.id,
    quantity: line.quantity,
    unit_price_cents: products.value[line.id]!.price_cents,
  })).sort((a, b) => a.product_id.localeCompare(b.product_id));
  try {
    const key = await requestKey(items);
    const order = await placeShopOrder({ ...delivery, items, request_key: key });
    items.forEach((item) => cart.remove(item.product_id));
    await router.push(`/shop/orders/${order.id}`);
  } catch (error) {
    feedback.value = shopErrorKey(error);
    if (['shop.notFound', 'shop.stockChanged', 'shop.priceChanged'].includes(feedback.value)) refresh.value += 1;
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <header class="shop-heading shop-heading-compact"><h1>{{ t('shop.cart') }}</h1></header>
  <p v-if="feedback" class="shop-message" role="alert">{{ t(feedback) }}</p>
  <p v-if="!cart.lines.length" class="shop-message">
    {{ t('shop.emptyCart') }} <RouterLink to="/shop">{{ t('shop.backToShop') }}</RouterLink>
  </p>
  <div v-else class="shop-checkout">
    <div>
      <p v-if="loading" role="status">{{ t('shop.loading') }}</p>
      <p v-if="loadError" class="shop-message" role="alert">
        {{ t('shop.requestFailed') }}
        <button class="shop-secondary" type="button" :disabled="submitting" @click="refresh += 1">{{ t('shop.retry') }}</button>
      </p>
      <ul class="shop-list">
        <li v-for="line in cart.lines" :key="line.id" class="shop-line">
          <div>
            <RouterLink v-if="products[line.id]" :to="`/shop/products/${line.id}`">
              {{ shopName(products[line.id]!, locale) }}
            </RouterLink>
            <p v-else-if="unavailable.has(line.id)">{{ t('shop.notFound') }}</p>
            <p v-if="products[line.id]" class="shop-muted">
              {{ shopMoney(products[line.id]!.price_cents, locale) }}
            </p>
            <p v-if="products[line.id] && products[line.id]!.stock < line.quantity" class="shop-muted">
              {{ t('shop.stockChanged') }}
            </p>
          </div>
          <label v-if="products[line.id]" class="shop-quantity">{{ t('shop.quantity') }}
            <input :value="line.quantity" type="number" min="1" :max="Math.min(products[line.id]!.stock, 99)"
              :disabled="submitting || products[line.id]!.stock === 0"
              @change="cart.setQuantity(line.id, ($event.target as HTMLInputElement).valueAsNumber, products[line.id]!.stock); ($event.target as HTMLInputElement).value = String(line.quantity)">
          </label>
          <button class="shop-secondary" type="button" :disabled="submitting" @click="cart.remove(line.id)">{{ t('shop.remove') }}</button>
        </li>
      </ul>
    </div>

    <form class="shop-form shop-panel" @submit.prevent="submitOrder">
      <h2>{{ t('shop.checkout') }}</h2>
      <dl class="shop-totals">
        <div><dt>{{ t('shop.shippingFee') }}</dt><dd>{{ shopMoney(0, locale) }}</dd></div>
        <div><dt>{{ t('shop.total') }}</dt><dd>{{ shopMoney(total, locale) }}</dd></div>
      </dl>
      <p class="shop-muted">{{ t('shop.cod') }}</p>
      <template v-if="signedIn">
        <label>{{ t('shop.recipient') }}
          <input v-model="delivery.recipient" autocomplete="shipping name" :disabled="submitting" required maxlength="80">
        </label>
        <label>{{ t('shop.phone') }}
          <input v-model="delivery.phone" autocomplete="shipping tel" type="tel" :disabled="submitting" required maxlength="24" placeholder="+852">
        </label>
        <label>{{ t('shop.deliveryAddress') }}
          <input v-model="delivery.address" autocomplete="shipping street-address" :disabled="submitting" required maxlength="300">
        </label>
        <button class="shop-primary" type="submit" :disabled="!checkoutAvailable || submitting">
          {{ t(submitting ? 'shop.saving' : 'shop.placeOrder') }}
        </button>
      </template>
      <RouterLink v-else class="shop-primary" :to="{ path: '/login', query: { redirect: '/shop/cart' } }">
        {{ t('shop.signInToCheckout') }}
      </RouterLink>
    </form>
  </div>
</template>
