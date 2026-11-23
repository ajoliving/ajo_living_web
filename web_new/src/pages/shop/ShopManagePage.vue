<script setup lang="ts">
import { reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { fetchShopOrders, fetchShopProducts, saveShopProduct, updateShopOrder } from '@/httpapis/shop';
import { SHOP_PAGE_SIZE, type ShopOrder, type ShopOrderStatus, type ShopProduct, type ShopProductInput } from '@/model/shop';
import ShopOrderCard from './ShopOrderCard.vue';
import { shopErrorKey, shopMoney, shopName } from './shop_format';

const { locale, t } = useI18n();
const section = ref<'products' | 'orders'>('products');
const page = ref(1);
const total = ref(0);
const products = ref<ShopProduct[]>([]);
const orders = ref<ShopOrder[]>([]);
const busy = ref(false);
const loading = ref(true);
const loadError = ref('');
const feedback = ref('');
const refresh = ref(0);
const tracking = reactive<Record<string, string>>({});
const editor = ref<ShopProductInput>();
const editingID = ref('');
const price = ref<number | string>('');

watch([section, page, refresh], async ([active], _, onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  loading.value = true;
  loadError.value = '';
  try {
    if (active === 'products') {
      const data = await fetchShopProducts({ page: page.value }, true);
      if (current) {
        products.value = data.items;
        total.value = data.total;
      }
    } else {
      const data = await fetchShopOrders(page.value, true);
      if (current) {
        orders.value = data.items;
        total.value = data.total;
      }
    }
  } catch (cause) {
    if (current) loadError.value = shopErrorKey(cause);
  } finally {
    if (current) loading.value = false;
  }
}, { immediate: true });

function selectSection(value: typeof section.value) {
  section.value = value;
  editor.value = undefined;
  feedback.value = '';
  page.value = 1;
}

function openEditor(product?: ShopProduct) {
  feedback.value = '';
  editingID.value = product?.id ?? '';
  price.value = product ? product.price_cents / 100 : '';
  editor.value = product ? { ...product } : {
    sku: '', name_zh: '', name_en: '', category_zh: '', category_en: '', description_zh: '', description_en: '',
    image_url: '', price_cents: 0, stock: 0, published: false, revision: 0,
  };
}

async function save() {
  if (busy.value || !editor.value) return;
  busy.value = true;
  feedback.value = '';
  try {
    await saveShopProduct({ ...editor.value, price_cents: Math.round(Number(price.value) * 100) }, editingID.value);
    editor.value = undefined;
    page.value = 1;
    refresh.value += 1;
    feedback.value = 'shop.saved';
  } catch (cause) {
    feedback.value = shopErrorKey(cause);
    if (feedback.value === 'shop.productChanged') refresh.value += 1;
  } finally {
    busy.value = false;
  }
}

async function fulfil(order: ShopOrder, status: ShopOrderStatus) {
  if (busy.value) return;
  if (status === 'cancelled' && !window.confirm(t('shop.confirmCancel'))) return;
  if (status === 'delivered' && !window.confirm(t('shop.confirmDelivery'))) return;
  busy.value = true;
  feedback.value = '';
  try {
    const updated = await updateShopOrder(order.id, status, tracking[order.id]?.trim() ?? '');
    orders.value = orders.value.map((item) => item.id === updated.id ? updated : item);
  } catch (cause) {
    feedback.value = shopErrorKey(cause);
    refresh.value += 1;
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <header class="shop-heading shop-heading-compact"><h1>{{ t('shop.manage') }}</h1></header>
  <div class="shop-actions shop-manage-toolbar">
    <button class="shop-secondary" type="button" :disabled="busy" :aria-pressed="section === 'products'" @click="selectSection('products')">{{ t('shop.catalogue') }}</button>
    <button class="shop-secondary" type="button" :disabled="busy" :aria-pressed="section === 'orders'" @click="selectSection('orders')">{{ t('shop.manageOrders') }}</button>
    <button v-if="section === 'products'" class="shop-primary" type="button" :disabled="busy" @click="openEditor()">{{ t('shop.createProduct') }}</button>
  </div>

  <p v-if="feedback" class="shop-message" :role="feedback === 'shop.saved' ? 'status' : 'alert'">{{ t(feedback) }}</p>
  <form v-if="section === 'products' && editor" class="shop-form shop-panel shop-editor" @submit.prevent="save">
    <h2>{{ t(editingID ? 'shop.editProduct' : 'shop.createProduct') }}</h2>
    <fieldset :disabled="busy">
      <label>{{ t('shop.sku') }} <input v-model="editor.sku" :readonly="Boolean(editingID)" required maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._\-]{0,63}"></label>
      <label>{{ t('shop.price') }} (HKD) <input v-model="price" type="number" min="0.01" max="100000" step="0.01" required></label>
      <label>{{ t('shop.nameZH') }} <input v-model="editor.name_zh" maxlength="160" required></label>
      <label>{{ t('shop.nameEN') }} <input v-model="editor.name_en" maxlength="160" required></label>
      <label>{{ t('shop.categoryZH') }} <input v-model="editor.category_zh" maxlength="80" required></label>
      <label>{{ t('shop.categoryEN') }} <input v-model="editor.category_en" maxlength="80" required></label>
      <label>{{ t('shop.descriptionZH') }} <textarea v-model="editor.description_zh" maxlength="4000" rows="3" /></label>
      <label>{{ t('shop.descriptionEN') }} <textarea v-model="editor.description_en" maxlength="4000" rows="3" /></label>
      <label>{{ t('shop.imageUrl') }} <input v-model="editor.image_url" type="url" placeholder="https://" maxlength="512"></label>
      <label>{{ t('shop.stock') }} <input v-model.number="editor.stock" type="number" min="0" max="1000000" step="1" required></label>
      <label class="shop-checkbox"><input v-model="editor.published" type="checkbox"> {{ t('shop.published') }}</label>
    </fieldset>
    <div class="shop-actions">
      <button class="shop-primary" type="submit" :disabled="busy">{{ t(busy ? 'shop.saving' : 'shop.save') }}</button>
      <button class="shop-secondary" type="button" :disabled="busy" @click="editor = undefined">{{ t('shop.close') }}</button>
    </div>
  </form>

  <p v-if="loading" role="status">{{ t('shop.loading') }}</p>
  <div v-else-if="loadError" class="shop-message" role="alert">
    {{ t(loadError) }} <button class="shop-secondary" type="button" @click="refresh += 1">{{ t('shop.retry') }}</button>
  </div>
  <template v-else-if="section === 'products'">
    <p v-if="!products.length" class="shop-message">{{ t('shop.emptyProducts') }}</p>
    <ul v-else class="shop-list">
      <li v-for="product in products" :key="product.id" class="shop-line">
        <div>
          <strong>{{ shopName(product, locale) }}</strong>
          <p class="shop-muted">{{ product.sku }} · {{ shopMoney(product.price_cents, locale) }} · {{ t('shop.stockCount', { count: product.stock }) }}</p>
        </div>
        <span class="shop-state">{{ t(product.published ? 'shop.published' : 'shop.draft') }}</span>
        <button class="shop-secondary" type="button" :disabled="busy" @click="openEditor(product)">{{ t('shop.editProduct') }}</button>
      </li>
    </ul>
  </template>
  <template v-else>
    <p v-if="!orders.length" class="shop-message">{{ t('shop.emptyOrders') }}</p>
    <div v-else class="shop-order-list">
      <ShopOrderCard v-for="order in orders" :key="order.id" :order="order">
        <template v-if="order.status === 'placed'">
          <form class="shop-actions shop-fulfil" @submit.prevent="fulfil(order, 'shipped')">
            <label>{{ t('shop.tracking') }} <input v-model="tracking[order.id]" maxlength="120" required :disabled="busy"></label>
            <button class="shop-primary" type="submit" :disabled="busy">{{ t('shop.ship') }}</button>
            <button class="shop-secondary" type="button" :disabled="busy" @click="fulfil(order, 'cancelled')">{{ t('shop.cancelOrder') }}</button>
          </form>
        </template>
        <button v-if="order.status === 'shipped'" class="shop-primary" type="button" :disabled="busy" @click="fulfil(order, 'delivered')">
          {{ t('shop.deliverAndCollect') }}
        </button>
      </ShopOrderCard>
    </div>
  </template>
  <div v-if="total > SHOP_PAGE_SIZE" class="shop-pages">
    <button class="shop-secondary" type="button" :disabled="loading || page <= 1 || busy" @click="page -= 1">{{ t('shop.previous') }}</button>
    <span>{{ t('shop.page', { page }) }}</span>
    <button class="shop-secondary" type="button" :disabled="loading || page * SHOP_PAGE_SIZE >= total || busy" @click="page += 1">{{ t('shop.next') }}</button>
  </div>
</template>
