<script setup lang="ts">
import { ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { useI18n } from 'vue-i18n';
import { cancelShopOrder, fetchShopOrder, fetchShopOrders } from '@/httpapis/shop';
import { SHOP_PAGE_SIZE, type ShopOrder } from '@/model/shop';
import ShopOrderCard from './ShopOrderCard.vue';
import { shopErrorKey } from './shop_format';

const { t } = useI18n();
const route = useRoute();
const page = ref(1);
const records = ref<ShopOrder[]>([]);
const total = ref(0);
const loading = ref(true);
const error = ref('');
const feedback = ref('');
const busy = ref('');
const refresh = ref(0);

watch([() => route.params.id, page, refresh], async ([id], _, onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  loading.value = true;
  error.value = '';
  try {
    const data = id ? { items: [await fetchShopOrder(String(id))], total: 1 } : await fetchShopOrders(page.value);
    if (current) {
      records.value = data.items;
      total.value = data.total;
    }
  } catch (cause) {
    if (current) error.value = shopErrorKey(cause);
  } finally {
    if (current) loading.value = false;
  }
}, { immediate: true });

async function cancel(order: ShopOrder) {
  if (busy.value || !window.confirm(t('shop.confirmCancel'))) return;
  busy.value = order.id;
  feedback.value = '';
  try {
    const updated = await cancelShopOrder(order.id);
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
  <RouterLink v-if="route.params.id" class="shop-back" to="/shop/orders">{{ t('shop.orders') }}</RouterLink>
  <header class="shop-heading shop-heading-compact"><h1>{{ t(route.params.id ? 'shop.orderDetails' : 'shop.orders') }}</h1></header>
  <p v-if="feedback" class="shop-message" role="alert">{{ t(feedback) }}</p>
  <p v-if="loading" role="status">{{ t('shop.loading') }}</p>
  <div v-else-if="error" class="shop-message" role="alert">
    {{ t(error) }} <button class="shop-secondary" type="button" @click="refresh += 1">{{ t('shop.retry') }}</button>
  </div>
  <p v-else-if="!records.length" class="shop-message">{{ t('shop.emptyOrders') }}</p>
  <div v-else class="shop-order-list">
    <ShopOrderCard v-for="order in records" :key="order.id" :order="order" :link="!route.params.id">
      <div v-if="order.status === 'placed'" class="shop-actions">
        <button class="shop-secondary" type="button" :disabled="Boolean(busy)" @click="cancel(order)">{{ t('shop.cancelOrder') }}</button>
      </div>
    </ShopOrderCard>
  </div>
  <div v-if="!route.params.id && total > SHOP_PAGE_SIZE" class="shop-pages">
    <button class="shop-secondary" type="button" :disabled="loading || page <= 1" @click="page -= 1">{{ t('shop.previous') }}</button>
    <span>{{ t('shop.page', { page }) }}</span>
    <button class="shop-secondary" type="button" :disabled="loading || page * SHOP_PAGE_SIZE >= total" @click="page += 1">{{ t('shop.next') }}</button>
  </div>
</template>
