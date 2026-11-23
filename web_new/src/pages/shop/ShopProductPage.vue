<script setup lang="ts">
import { ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute } from 'vue-router';
import { fetchShopProduct } from '@/httpapis/shop';
import type { ShopProduct } from '@/model/shop';
import ShopProductImage from './ShopProductImage.vue';
import { useShopCart } from './shop_cart';
import { shopErrorKey, shopMoney, shopName } from './shop_format';

const route = useRoute();
const cart = useShopCart();
const { locale, t } = useI18n();
const product = ref<ShopProduct>();
const error = ref('');
const feedback = ref('');
const refresh = ref(0);

watch([() => route.params.id, refresh], async ([id], _, onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  product.value = undefined;
  error.value = '';
  feedback.value = '';
  try {
    const response = await fetchShopProduct(String(id));
    if (current) product.value = response;
  } catch (cause) {
    if (current) error.value = shopErrorKey(cause);
  }
}, { immediate: true });

function addToCart() {
  if (!product.value) return;
  feedback.value = cart.add(product.value.id, product.value.stock) ? 'shop.added' : 'shop.cartLimit';
}
</script>

<template>
  <RouterLink class="shop-back" to="/shop">{{ t('shop.backToShop') }}</RouterLink>
  <div v-if="error" class="shop-message" role="alert">
    {{ t(error) }} <button class="shop-secondary" type="button" @click="refresh += 1">{{ t('shop.retry') }}</button>
  </div>
  <p v-else-if="!product" role="status">{{ t('shop.loading') }}</p>
  <article v-else class="shop-detail">
    <ShopProductImage :src="product.image_url" :alt="shopName(product, locale)" />
    <div>
      <p class="shop-muted">{{ locale === 'en' ? product.category_en : product.category_zh }}</p>
      <h1>{{ shopName(product, locale) }}</h1>
      <p class="shop-price">{{ shopMoney(product.price_cents, locale) }}</p>
      <p class="shop-description">{{ locale === 'en' ? product.description_en : product.description_zh }}</p>
      <p class="shop-muted">{{ t('shop.sku') }} {{ product.sku }}</p>
      <div class="shop-actions">
        <button class="shop-primary" type="button" :disabled="product.stock === 0" @click="addToCart">
          {{ t(product.stock ? 'shop.addToCart' : 'shop.soldOut') }}
        </button>
        <RouterLink class="shop-secondary" to="/shop/cart">{{ t('shop.cart') }}</RouterLink>
      </div>
      <p v-if="feedback" role="status">{{ t(feedback) }}</p>
    </div>
  </article>
</template>
