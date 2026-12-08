<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import {
  fetchShopFulfilment, fetchShopLoyaltySettings, fetchShopOrders, fetchShopProducts, recordShopRefund, saveShopCategory,
  saveShopFulfilment, saveShopLoyaltySettings, saveShopProduct, updateShopOrder,
} from '@/httpapis/shop';
import {
  SHOP_PAGE_SIZE, type ShopCategoryInput, type ShopCategoryNode, type ShopLoyaltySettings, type ShopOrder, type ShopOrderStatus,
  type ShopProduct, type ShopProductInput, type ShopVariantInput,
} from '@/model/shop';
import ShopOrderCard from './ShopOrderCard.vue';
import { shopCategoryOptions, shopErrorKey, shopMoney, shopName, shopRefundStatus } from './shop_format';

const { locale, t } = useI18n();
const section = ref<'products' | 'categories' | 'orders' | 'fulfilment' | 'loyalty'>('products');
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
const refundEditor = ref<{ orderID: string; note: string }>();
const editor = ref<ShopProductInput>();
const editingID = ref('');
const price = ref<number | string>('');
const originalPrice = ref<number | string>('');
const galleryURLs = ref('');
const legacyIDLocked = ref(false);
const categories = ref<ShopCategoryNode[]>([]);
const categoryOptions = computed(() => shopCategoryOptions(categories.value, locale.value));
const categoryEditor = ref<ShopCategoryInput>();
const categoryID = ref('');
const nextVariantKey = ref(0);
const variants = ref<Array<ShopVariantInput & { key: number }>>([]);
const fulfilmentSettings = reactive({ deliveryFee: 0, freeShippingMin: 0, storeName: '', storeAddress: '' });
const loyaltySettings = ref<ShopLoyaltySettings>();
const sfPointsAvailable = ref(false);

watch([section, page, refresh], async ([active], _, onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  loading.value = true;
  loadError.value = '';
  try {
    if (active === 'fulfilment') {
      const settings = await fetchShopFulfilment();
      if (current) {
        fulfilmentSettings.deliveryFee = settings.delivery_fee_cents / 100;
        fulfilmentSettings.freeShippingMin = settings.free_shipping_min_cents / 100;
        fulfilmentSettings.storeName = settings.store_pickup_name;
        fulfilmentSettings.storeAddress = settings.store_pickup_address;
        sfPointsAvailable.value = settings.sf_pickup_available;
        total.value = 0;
      }
    } else if (active === 'loyalty') {
      const settings = await fetchShopLoyaltySettings();
      if (current) {
        loyaltySettings.value = settings;
        total.value = 0;
      }
    } else if (active !== 'orders') {
      const data = await fetchShopProducts({ page: page.value }, true);
      if (current) {
        products.value = data.items;
        categories.value = data.category_tree ?? [];
        total.value = active === 'products' ? data.total : 0;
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
  categoryEditor.value = undefined;
  refundEditor.value = undefined;
  feedback.value = '';
  page.value = 1;
}

function openEditor(product?: ShopProduct) {
  feedback.value = '';
  editingID.value = product?.id ?? '';
  price.value = product ? product.price_cents / 100 : '';
  originalPrice.value = product?.details?.compare_at_price_cents ? product.details.compare_at_price_cents / 100 : '';
  galleryURLs.value = product?.details?.gallery_urls?.join('\n') ?? '';
  legacyIDLocked.value = Boolean(product?.smartclub_product_id);
  editor.value = product ? { ...product } : {
    sku: '', name_zh: '', name_en: '', category_zh: '', category_en: '', description_zh: '', description_en: '',
    image_url: '', price_cents: 0, stock: 0, published: false, revision: 0,
  };
  editor.value.details = {
    brand: '', model_number: '', compare_at_price_cents: 0, warranty_zh: '', warranty_en: '', gallery_urls: [],
    ...product?.details,
  };
  editor.value.category_ids = product?.categories?.map((category) => category.id) ?? [];
  variants.value = (product?.variants ?? []).map((variant) => ({ ...variant, key: nextVariantKey.value++ }));
}

function addVariant() {
  variants.value.push({
    key: nextVariantKey.value++, sku: '', name_zh: '', name_en: '', barcode: '',
    price_cents: 0, compare_at_price_cents: 0, stock: 0, active: true,
  });
}

function openCategory(category?: ShopCategoryNode) {
  feedback.value = '';
  categoryID.value = category?.id ?? '';
  categoryEditor.value = category ? { ...category } : { name_zh: '', name_en: '', parent_id: '', sort_order: 0 };
}

async function saveCategory() {
  if (busy.value || !categoryEditor.value) return;
  busy.value = true;
  feedback.value = '';
  try {
    await saveShopCategory(categoryEditor.value, categoryID.value);
    categoryEditor.value = undefined;
    refresh.value += 1;
    feedback.value = 'shop.categorySaved';
  } catch (cause) {
    feedback.value = shopErrorKey(cause);
  } finally {
    busy.value = false;
  }
}

async function save() {
  if (busy.value || !editor.value?.details) return;
  busy.value = true;
  feedback.value = '';
  try {
    await saveShopProduct({
      ...editor.value,
      price_cents: Math.round(Number(price.value) * 100),
      variants: variants.value.map(({ key: _key, ...variant }) => variant),
      details: {
        ...editor.value.details,
        compare_at_price_cents: Math.round(Number(originalPrice.value) * 100),
        gallery_urls: galleryURLs.value.split('\n').map((url) => url.trim()).filter(Boolean),
      },
    }, editingID.value);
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
  if (status === 'delivered' && !window.confirm(t(order.payment_method === 'cash_on_delivery' ? 'shop.confirmDelivery' : 'shop.confirmDeliveryOnly'))) return;
  if (status === 'collected' && !window.confirm(t(order.payment_method === 'cash_on_delivery' ? 'shop.confirmCollectAndPay' : 'shop.confirmCollectOnly'))) return;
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

async function saveShippingSettings() {
  if (busy.value) return;
  busy.value = true;
  feedback.value = '';
  try {
    const settings = await saveShopFulfilment({
      delivery_fee_cents: Math.round(fulfilmentSettings.deliveryFee * 100),
      free_shipping_min_cents: Math.round(fulfilmentSettings.freeShippingMin * 100),
      store_pickup_name: fulfilmentSettings.storeName,
      store_pickup_address: fulfilmentSettings.storeAddress,
    });
    fulfilmentSettings.storeName = settings.store_pickup_name;
    fulfilmentSettings.storeAddress = settings.store_pickup_address;
    feedback.value = 'shop.fulfilmentSaved';
  } catch (cause) {
    feedback.value = shopErrorKey(cause);
  } finally {
    busy.value = false;
  }
}

async function confirmManualRefund(order: ShopOrder) {
  const draft = refundEditor.value;
  if (busy.value || draft?.orderID !== order.id || !canRecordRefund(order) ||
    !window.confirm(order.payment_method === 'ajo_points'
      ? t('shop.confirmPointsRefund', { count: order.points_used })
      : t('shop.confirmRefund', { amount: shopMoney(order.total_cents, locale.value) }))) return;
  busy.value = true;
  feedback.value = '';
  try {
    const updated = await recordShopRefund(order.id, draft.note.trim());
    orders.value = orders.value.map((item) => item.id === updated.id ? updated : item);
    refundEditor.value = undefined;
    feedback.value = 'shop.refundRecorded';
  } catch (cause) {
    feedback.value = shopErrorKey(cause);
    refresh.value += 1;
  } finally {
    busy.value = false;
  }
}

function canRecordRefund(order: ShopOrder) {
  if (!order.paid_at || (order.total_cents <= 0 && !order.points_used) || order.status === 'cancelled' || shopRefundStatus(order) === 'succeeded') return false;
  if (order.payment_method === 'easylink') return order.payment?.status === 'paid';
  if (order.payment_method === 'ajo_points') return true;
  return order.status === 'delivered' || order.status === 'collected';
}

async function savePointsSettings() {
  if (busy.value || !loyaltySettings.value) return;
  busy.value = true;
  feedback.value = '';
  try {
    loyaltySettings.value = await saveShopLoyaltySettings(loyaltySettings.value);
    feedback.value = 'shop.pointsSettingsSaved';
  } catch (cause) {
    feedback.value = shopErrorKey(cause);
  } finally {
    busy.value = false;
  }
}
</script>

<template>
  <header class="shop-heading shop-heading-compact"><h1>{{ t('shop.manage') }}</h1></header>
  <div class="shop-actions shop-manage-toolbar">
    <button class="shop-secondary" type="button" :disabled="busy" :aria-pressed="section === 'products'" @click="selectSection('products')">{{ t('shop.catalogue') }}</button>
    <button class="shop-secondary" type="button" :disabled="busy" :aria-pressed="section === 'categories'" @click="selectSection('categories')">{{ t('shop.manageCategories') }}</button>
    <button class="shop-secondary" type="button" :disabled="busy" :aria-pressed="section === 'orders'" @click="selectSection('orders')">{{ t('shop.manageOrders') }}</button>
    <button class="shop-secondary" type="button" :disabled="busy" :aria-pressed="section === 'fulfilment'" @click="selectSection('fulfilment')">{{ t('shop.fulfilmentSettings') }}</button>
    <button class="shop-secondary" type="button" :disabled="busy" :aria-pressed="section === 'loyalty'" @click="selectSection('loyalty')">{{ t('shop.pointsSettings') }}</button>
    <button v-if="section === 'products'" class="shop-primary" type="button" :disabled="busy" @click="openEditor()">{{ t('shop.createProduct') }}</button>
    <button v-if="section === 'categories'" class="shop-primary" type="button" :disabled="busy" @click="openCategory()">{{ t('shop.createCategory') }}</button>
  </div>

  <p v-if="feedback" class="shop-message" :role="['shop.saved', 'shop.categorySaved', 'shop.fulfilmentSaved', 'shop.pointsSettingsSaved', 'shop.refundRecorded'].includes(feedback) ? 'status' : 'alert'">{{ t(feedback) }}</p>
  <form v-if="section === 'categories' && categoryEditor" class="shop-form shop-panel shop-editor" @submit.prevent="saveCategory">
    <h2>{{ t(categoryID ? 'shop.editCategory' : 'shop.createCategory') }}</h2>
    <fieldset :disabled="busy">
      <label>{{ t('shop.nameZH') }} <input v-model="categoryEditor.name_zh" maxlength="80" required></label>
      <label>{{ t('shop.nameEN') }} <input v-model="categoryEditor.name_en" maxlength="80"></label>
      <label>{{ t('shop.parentCategory') }}
        <select v-model="categoryEditor.parent_id">
          <option value="">{{ t('shop.rootCategory') }}</option>
          <option v-for="{ category, label } in categoryOptions" :key="category.id" :value="category.id" :disabled="category.id === categoryID">{{ label }}</option>
        </select>
      </label>
      <label>{{ t('shop.sortOrder') }} <input v-model.number="categoryEditor.sort_order" type="number" min="0" max="100000" step="1" required></label>
      <label>{{ t('shop.smartClubCategoryID') }}
        <input v-model="categoryEditor.smartclub_category_id" inputmode="numeric" pattern="[1-9][0-9]{0,17}" maxlength="18"
          :readonly="Boolean(categories.find((category) => category.id === categoryID)?.smartclub_category_id)">
      </label>
    </fieldset>
    <div class="shop-actions">
      <button class="shop-primary" type="submit" :disabled="busy">{{ t(busy ? 'shop.saving' : 'shop.save') }}</button>
      <button class="shop-secondary" type="button" :disabled="busy" @click="categoryEditor = undefined">{{ t('shop.close') }}</button>
    </div>
  </form>
  <form v-if="section === 'products' && editor" class="shop-form shop-panel shop-editor" @submit.prevent="save">
    <h2>{{ t(editingID ? 'shop.editProduct' : 'shop.createProduct') }}</h2>
    <fieldset :disabled="busy">
      <label>{{ t('shop.sku') }} <input v-model="editor.sku" :readonly="Boolean(editingID)" required maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._\-]{0,63}"></label>
      <label v-if="!variants.length">{{ t('shop.price') }} (HKD) <input v-model="price" type="number" min="0.01" max="100000" step="0.01" required></label>
      <label>{{ t('shop.nameZH') }} <input v-model="editor.name_zh" maxlength="160" required></label>
      <label>{{ t('shop.nameEN') }} <input v-model="editor.name_en" maxlength="160"></label>
      <label v-if="categoryOptions.length">{{ t('shop.assignedCategories') }}
        <select v-model="editor.category_ids" multiple size="4">
          <option v-for="{ category, label } in categoryOptions" :key="category.id" :value="category.id">{{ label }}</option>
        </select>
      </label>
      <template v-if="!editor.category_ids?.length">
        <label>{{ t('shop.categoryZH') }} <input v-model="editor.category_zh" maxlength="80" required></label>
        <label>{{ t('shop.categoryEN') }} <input v-model="editor.category_en" maxlength="80"></label>
      </template>
      <label>{{ t('shop.descriptionZH') }} <textarea v-model="editor.description_zh" maxlength="4000" rows="3" /></label>
      <label>{{ t('shop.descriptionEN') }} <textarea v-model="editor.description_en" maxlength="4000" rows="3" /></label>
      <label>{{ t('shop.imageUrl') }} <input v-model="editor.image_url" type="url" placeholder="https://" maxlength="512"></label>
      <label v-if="!variants.length">{{ t('shop.stock') }} <input v-model.number="editor.stock" type="number" min="0" max="1000000" step="1" required></label>
      <template v-if="editor.details">
        <label>{{ t('shop.brand') }} <input v-model="editor.details.brand" maxlength="120"></label>
        <label>{{ t('shop.modelNumber') }} <input v-model="editor.details.model_number" maxlength="120"></label>
        <label v-if="!variants.length">{{ t('shop.originalPrice') }} (HKD) <input v-model="originalPrice" type="number" min="0.01" max="100000" step="0.01"></label>
        <label>{{ t('shop.smartClubProductID') }} <input v-model="editor.smartclub_product_id" inputmode="numeric" pattern="[1-9][0-9]{0,17}" maxlength="18" :readonly="legacyIDLocked"></label>
        <label>{{ t('shop.warrantyZH') }} <textarea v-model="editor.details.warranty_zh" maxlength="4000" rows="3" /></label>
        <label>{{ t('shop.warrantyEN') }} <textarea v-model="editor.details.warranty_en" maxlength="4000" rows="3" /></label>
        <label>{{ t('shop.galleryUrls') }} <textarea v-model="galleryURLs" maxlength="6156" rows="3" /></label>
      </template>
      <label class="shop-checkbox"><input v-model="editor.published" type="checkbox"> {{ t('shop.published') }}</label>
    </fieldset>
    <div class="shop-actions shop-variant-actions">
      <h3>{{ t('shop.variants') }}</h3>
      <button class="shop-secondary" type="button" :disabled="busy || variants.length >= 48" @click="addVariant">{{ t('shop.addVariant') }}</button>
    </div>
    <fieldset v-for="(variant, index) in variants" :key="variant.key" class="shop-variant-form" :disabled="busy">
      <legend>{{ variant.sku || t('shop.variant') }}</legend>
      <label>{{ t('shop.sku') }} <input v-model="variant.sku" :readonly="Boolean(variant.id)" required maxlength="64" pattern="[A-Za-z0-9][A-Za-z0-9._\-]{0,63}"></label>
      <label>{{ t('shop.nameZH') }} <input v-model="variant.name_zh" maxlength="120" required></label>
      <label>{{ t('shop.nameEN') }} <input v-model="variant.name_en" maxlength="120"></label>
      <label>{{ t('shop.barcode') }} <input v-model="variant.barcode" maxlength="64"></label>
      <label>{{ t('shop.price') }} (HKD)
        <input :value="variant.price_cents ? variant.price_cents / 100 : ''" type="number" min="0.01" max="100000" step="0.01" required
          @input="variant.price_cents = Math.round((($event.target as HTMLInputElement).valueAsNumber || 0) * 100)">
      </label>
      <label>{{ t('shop.originalPrice') }} (HKD)
        <input :value="variant.compare_at_price_cents ? variant.compare_at_price_cents / 100 : ''" type="number" min="0.01" max="100000" step="0.01"
          @input="variant.compare_at_price_cents = Math.round((($event.target as HTMLInputElement).valueAsNumber || 0) * 100)">
      </label>
      <label>{{ t('shop.stock') }} <input v-model.number="variant.stock" type="number" min="0" max="1000000" step="1" required></label>
      <label class="shop-checkbox"><input v-model="variant.active" type="checkbox"> {{ t('shop.variantActive') }}</label>
      <button v-if="!variant.id" class="shop-secondary" type="button" @click="variants.splice(index, 1)">{{ t('shop.remove') }}</button>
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
          <p class="shop-muted">
            {{ product.sku }} ·
            {{ product.variants?.length ? t('shop.variantCount', { count: product.variants.length }) : `${shopMoney(product.price_cents, locale)} · ${t('shop.stockCount', { count: product.stock })}` }}
          </p>
        </div>
        <span class="shop-state">{{ t(product.published ? 'shop.published' : 'shop.draft') }}</span>
        <button class="shop-secondary" type="button" :disabled="busy" @click="openEditor(product)">{{ t('shop.editProduct') }}</button>
      </li>
    </ul>
  </template>
  <template v-else-if="section === 'categories'">
    <p v-if="!categoryOptions.length" class="shop-message">{{ t('shop.emptyCategories') }}</p>
    <ul v-else class="shop-list">
      <li v-for="{ category, label } in categoryOptions" :key="category.id" class="shop-line">
        <strong>{{ label }}</strong>
        <button class="shop-secondary" type="button" :disabled="busy" @click="openCategory(category)">{{ t('shop.editCategory') }}</button>
      </li>
    </ul>
  </template>
  <form v-else-if="section === 'loyalty' && loyaltySettings" class="shop-form shop-panel shop-editor" @submit.prevent="savePointsSettings">
    <h2>{{ t('shop.pointsSettings') }}</h2>
    <label>{{ t('shop.pointsPerDollar') }}
      <input v-model.number="loyaltySettings.points_per_hkd" type="number" min="1" max="10000" step="1" required :disabled="busy">
    </label>
    <label>{{ t('shop.rewardPerDollar') }}
      <input v-model.number="loyaltySettings.reward_per_hkd" type="number" min="0" max="10000" step="1" required :disabled="busy">
    </label>
    <button class="shop-primary" type="submit" :disabled="busy">{{ t('shop.save') }}</button>
  </form>
  <form v-else-if="section === 'fulfilment'" class="shop-form shop-panel shop-editor" @submit.prevent="saveShippingSettings">
    <h2>{{ t('shop.fulfilmentSettings') }}</h2>
    <fieldset :disabled="busy">
      <label>{{ t('shop.standardShippingFee') }} (HKD)
        <input v-model.number="fulfilmentSettings.deliveryFee" type="number" min="0" max="1000" step="0.01" required>
      </label>
      <label>{{ t('shop.freeShippingMinimum') }} (HKD)
        <input v-model.number="fulfilmentSettings.freeShippingMin" type="number" :min="fulfilmentSettings.deliveryFee > 0 ? 0.01 : 0" max="100000" step="0.01" required>
      </label>
      <label>{{ t('shop.storePickupName') }} <input v-model="fulfilmentSettings.storeName" maxlength="160" :required="!!fulfilmentSettings.storeAddress"></label>
      <label>{{ t('shop.storePickupAddress') }} <input v-model="fulfilmentSettings.storeAddress" maxlength="300" :required="!!fulfilmentSettings.storeName"></label>
    </fieldset>
    <p v-if="!sfPointsAvailable" class="shop-muted">{{ t('shop.sfCatalogueMissing') }}</p>
    <div class="shop-actions"><button class="shop-primary" type="submit" :disabled="busy">{{ t(busy ? 'shop.saving' : 'shop.save') }}</button></div>
  </form>
  <template v-else>
    <p v-if="!orders.length" class="shop-message">{{ t('shop.emptyOrders') }}</p>
    <div v-else class="shop-order-list">
      <ShopOrderCard v-for="order in orders" :key="order.id" :order="order">
        <template v-if="order.status === 'placed' || order.status === 'ready_for_pickup'">
          <form v-if="shopRefundStatus(order) !== 'pending'" class="shop-actions shop-fulfil" @submit.prevent="fulfil(order, 'shipped')">
            <template v-if="order.payment_method !== 'easylink' || order.payment?.status === 'paid'">
              <template v-if="order.fulfilment === 'store_pickup'">
                <button v-if="order.status === 'placed'" class="shop-primary" type="button" :disabled="busy" @click="fulfil(order, 'ready_for_pickup')">{{ t('shop.readyPickup') }}</button>
                <button v-else class="shop-primary" type="button" :disabled="busy" @click="fulfil(order, 'collected')">
                  {{ t(order.payment_method === 'cash_on_delivery' ? 'shop.collectAndPay' : 'shop.confirmCollected') }}
                </button>
              </template>
              <template v-else>
                <label>{{ t('shop.sfTracking') }} <input v-model="tracking[order.id]" maxlength="120" required :disabled="busy"></label>
                <button class="shop-primary" type="submit" :disabled="busy">{{ t('shop.ship') }}</button>
              </template>
            </template>
            <button v-if="order.payment?.status !== 'paid'" class="shop-secondary" type="button" :disabled="busy" @click="fulfil(order, 'cancelled')">{{ t('shop.cancelOrder') }}</button>
          </form>
        </template>
        <button v-if="order.status === 'shipped' && shopRefundStatus(order) !== 'pending'" class="shop-primary" type="button" :disabled="busy" @click="fulfil(order, 'delivered')">
          {{ t(order.payment_method === 'cash_on_delivery' ? 'shop.deliverAndCollect' : 'shop.confirmDelivered') }}
        </button>
        <template v-if="canRecordRefund(order)">
          <button v-if="refundEditor?.orderID !== order.id" class="shop-secondary" type="button" :disabled="busy"
            @click="refundEditor = { orderID: order.id, note: '' }">{{ t('shop.refundOrder') }}</button>
          <form v-else class="shop-actions shop-fulfil" @submit.prevent="confirmManualRefund(order)">
            <p>{{ t(order.payment_method === 'ajo_points' ? 'shop.pointsOnlyRefundHint' : 'shop.manualRefundHint') }}</p>
            <label>{{ t('shop.refundNote') }} <input v-model="refundEditor.note" maxlength="64" :disabled="busy"></label>
            <button class="shop-secondary" type="submit" :disabled="busy">{{ t('shop.refundOrder') }}</button>
            <button class="shop-secondary" type="button" :disabled="busy" @click="refundEditor = undefined">{{ t('shop.close') }}</button>
          </form>
        </template>
      </ShopOrderCard>
    </div>
  </template>
  <div v-if="total > SHOP_PAGE_SIZE" class="shop-pages">
    <button class="shop-secondary" type="button" :disabled="loading || page <= 1 || busy" @click="page -= 1">{{ t('shop.previous') }}</button>
    <span>{{ t('shop.page', { page }) }}</span>
    <button class="shop-secondary" type="button" :disabled="loading || page * SHOP_PAGE_SIZE >= total || busy" @click="page += 1">{{ t('shop.next') }}</button>
  </div>
</template>
