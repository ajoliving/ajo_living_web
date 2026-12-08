<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import { fetchShopProduct, recordShopProductView, resolveShopLegacyProduct } from '@/httpapis/shop';
import type { ShopProduct } from '@/model/shop';
import ShopProductImage from './ShopProductImage.vue';
import { useShopCart } from './shop_cart';
import { shopErrorKey, shopMoney, shopName } from './shop_format';

const route = useRoute();
const router = useRouter();
const cart = useShopCart();
const { locale, t } = useI18n();
const product = ref<ShopProduct>();
const error = ref('');
const feedback = ref('');
const addedQuantity = ref(0);
const quantity = ref(1);
const viewedProducts = new Set<string>();
const refresh = ref(0);
const selectedPhoto = ref(0);
const selectedVariantID = ref('');
const selectedVariant = computed(() => product.value?.variants?.find((item) => item.id === selectedVariantID.value));
const price = computed(() => selectedVariant.value?.price_cents ?? product.value?.price_cents ?? 0);
const originalPrice = computed(() => selectedVariant.value?.compare_at_price_cents ?? product.value?.details?.compare_at_price_cents ?? 0);
const stock = computed(() => product.value?.has_variants ? selectedVariant.value?.stock ?? 0 : product.value?.stock ?? 0);
const quantityLimit = computed(() => Math.min(stock.value, 99));
const photos = computed(() => [...new Set([
  product.value?.image_url, ...(product.value?.details?.gallery_urls ?? []),
].filter((image): image is string => Boolean(image)))]);
const warranty = computed(() => locale.value === 'en'
  ? (product.value?.details?.warranty_en || product.value?.details?.warranty_zh)
  : (product.value?.details?.warranty_zh || product.value?.details?.warranty_en));

watch([() => route.params.id, () => route.params.legacyID, refresh], async ([id, legacyID], _, onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  product.value = undefined;
  error.value = '';
  feedback.value = '';
  addedQuantity.value = 0;
  quantity.value = 1;
  selectedPhoto.value = 0;
  selectedVariantID.value = '';
  try {
    if (typeof legacyID === 'string') {
      const resolved = await resolveShopLegacyProduct(legacyID);
      if (current) await router.replace({ path: `/shop/products/${resolved}`, query: route.query, hash: route.hash });
      return;
    }
    const response = await fetchShopProduct(String(id));
    if (current) {
      product.value = response;
      countProductView(response.id);
      if (response.variants?.length === 1) selectedVariantID.value = response.variants[0]!.id;
    }
  } catch (cause) {
    if (current) error.value = shopErrorKey(cause);
  }
}, { immediate: true });

function countProductView(id: string) {
  const key = `ajo.shop.viewed.${id}`;
  if (viewedProducts.has(id)) return;
  try {
    if (sessionStorage.getItem(key)) return;
  } catch {
    // The page can still track one visit in memory.
  }
  viewedProducts.add(id);
  void recordShopProductView(id).then(() => {
    try {
      sessionStorage.setItem(key, '1');
    } catch {
      // In-memory tracking continues when browser storage is unavailable.
    }
  }).catch(() => viewedProducts.delete(id));
}

function addToCart() {
  if (!product.value || stock.value < 1) return;
  const added = cart.add(product.value.id, stock.value, selectedVariant.value?.id, quantity.value);
  addedQuantity.value = added ? quantity.value : 0;
  feedback.value = added ? '' : 'shop.cartLimit';
}

function setQuantity(value: number) {
  quantity.value = Math.max(1, Math.min(quantityLimit.value, Number.isFinite(value) ? Math.trunc(value) : 1));
}

function changeVariant() {
  quantity.value = 1;
  addedQuantity.value = 0;
  feedback.value = '';
}

function buyNow() {
  if (!product.value || stock.value < quantity.value) return;
  void router.push({ path: '/shop/cart', query: { buy: product.value.id, variant: selectedVariant.value?.id, quantity: String(quantity.value) } });
}
</script>

<template>
  <RouterLink class="shop-back" to="/shop">{{ t('shop.backToShop') }}</RouterLink>
  <div v-if="error" class="shop-message" role="alert">
    {{ t(error) }} <button class="shop-secondary" type="button" @click="refresh += 1">{{ t('shop.retry') }}</button>
  </div>
  <p v-else-if="!product" role="status">{{ t('shop.loading') }}</p>
  <article v-else class="shop-detail">
    <div class="shop-gallery">
      <ShopProductImage :src="photos[selectedPhoto] ?? ''" :alt="shopName(product, locale)" />
      <div v-if="photos.length > 1" class="shop-thumbnails">
        <button v-for="(photo, index) in photos" :key="photo" type="button"
          :aria-label="t('shop.showPhoto', { number: index + 1 })" :aria-pressed="selectedPhoto === index" @click="selectedPhoto = index">
          <ShopProductImage :src="photo" alt="" lazy />
        </button>
      </div>
    </div>
    <div>
      <p class="shop-muted">{{ shopName({ name_en: product.category_en, name_zh: product.category_zh }, locale) }}</p>
      <h1>{{ shopName(product, locale) }}</h1>
      <p v-if="product.details?.brand" class="shop-muted">{{ product.details.brand }}</p>
      <p class="shop-price">
        {{ shopMoney(price, locale) }}
        <del v-if="originalPrice > price">
          <span class="sr-only">{{ t('shop.originalPrice') }}</span> {{ shopMoney(originalPrice, locale) }}
        </del>
      </p>
      <p class="shop-description">{{ shopName({ name_en: product.description_en, name_zh: product.description_zh }, locale) }}</p>
      <p v-if="product.details?.model_number" class="shop-muted">{{ t('shop.modelNumber') }} {{ product.details.model_number }}</p>
      <label v-if="product.variants?.length" class="shop-variant-picker">
        {{ t('shop.variant') }}
        <select v-model="selectedVariantID" @change="changeVariant">
          <option value="" disabled>{{ t('shop.chooseVariant') }}</option>
          <option v-for="variant in product.variants" :key="variant.id" :value="variant.id">
            {{ shopName(variant, locale) }} · {{ shopMoney(variant.price_cents, locale) }}{{ variant.stock ? '' : ` · ${t('shop.soldOut')}` }}
          </option>
        </select>
      </label>
      <p class="shop-muted">{{ t('shop.sku') }} {{ selectedVariant?.sku ?? product.sku }}</p>
      <div v-if="stock" class="shop-detail-quantity">
        <label for="shop-product-quantity">{{ t('shop.quantity') }}</label>
        <div class="shop-quantity-stepper">
          <button class="shop-secondary" type="button" :aria-label="t('shop.decreaseQuantity')" :disabled="quantity <= 1" @click="setQuantity(quantity - 1)">−</button>
          <input id="shop-product-quantity" :value="quantity" type="number" min="1" :max="quantityLimit" inputmode="numeric"
            @change="setQuantity(($event.target as HTMLInputElement).valueAsNumber); ($event.target as HTMLInputElement).value = String(quantity)">
          <button class="shop-secondary" type="button" :aria-label="t('shop.increaseQuantity')" :disabled="quantity >= quantityLimit" @click="setQuantity(quantity + 1)">+</button>
        </div>
      </div>
      <div class="shop-actions">
        <button class="shop-primary" type="button" :disabled="stock === 0" @click="addToCart">
          {{ t(stock ? 'shop.addToCart' : (product.stock && !selectedVariant ? 'shop.chooseVariant' : 'shop.soldOut')) }}
        </button>
        <button class="shop-secondary" type="button" :disabled="stock === 0" @click="buyNow">{{ t('shop.buyNow') }}</button>
      </div>
      <p v-if="feedback" role="status">{{ t(feedback) }}</p>
      <div v-if="addedQuantity" class="shop-cart-confirmation">
        <p role="status">{{ t('shop.addedQuantity', { quantity: addedQuantity, count: cart.count }) }}</p>
        <div class="shop-actions">
          <RouterLink class="shop-primary" to="/shop/cart">{{ t('shop.goToCheckout') }}</RouterLink>
          <RouterLink class="shop-secondary" to="/shop">{{ t('shop.continueShopping') }}</RouterLink>
        </div>
      </div>
      <section v-if="warranty" class="shop-warranty">
        <h2>{{ t('shop.warranty') }}</h2>
        <p class="shop-description">{{ warranty }}</p>
      </section>
    </div>
  </article>
</template>
