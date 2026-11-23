<script setup lang="ts">
import { ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { fetchShopProducts } from '@/httpapis/shop';
import { SHOP_PAGE_SIZE, type ShopCatalogue } from '@/model/shop';
import ShopProductImage from './ShopProductImage.vue';
import { shopErrorKey, shopMoney, shopName } from './shop_format';

const { locale, t } = useI18n();
const searchInput = ref('');
const search = ref('');
const category = ref('');
const page = ref(1);
const data = ref<ShopCatalogue>();
const loading = ref(true);
const error = ref('');
const refresh = ref(0);

watch([search, category, page, refresh], async (_, __, onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  loading.value = true;
  error.value = '';
  try {
    const response = await fetchShopProducts({ page: page.value, q: search.value, category: category.value });
    if (current) data.value = response;
  } catch (cause) {
    if (current) error.value = shopErrorKey(cause);
  } finally {
    if (current) loading.value = false;
  }
}, { immediate: true });

function submitSearch() {
  search.value = searchInput.value.trim();
  page.value = 1;
}
</script>

<template>
  <section class="shop-catalogue">
    <header class="shop-heading">
      <h1>{{ t('shop.catalogue') }}</h1>
      <p>{{ t('shop.firstPartyIntro') }}</p>
    </header>

    <form class="shop-filters" role="search" @submit.prevent="submitSearch">
      <label>{{ t('shop.search') }}
        <input v-model="searchInput" type="search" maxlength="120" :placeholder="t('shop.searchPlaceholder')">
      </label>
      <label>{{ t('shop.category') }}
        <select v-model="category" @change="page = 1">
          <option value="">{{ t('shop.allCategories') }}</option>
          <option v-for="group in data?.categories" :key="group.category_en" :value="group.category_en">
            {{ locale === 'en' ? group.category_en : group.category_zh }}
          </option>
        </select>
      </label>
      <button class="shop-secondary" type="submit">{{ t('shop.search') }}</button>
    </form>

    <p v-if="loading" role="status">{{ t('shop.loading') }}</p>
    <div v-else-if="error" role="alert" class="shop-message">
      {{ t(error) }} <button class="shop-secondary" type="button" @click="refresh += 1">{{ t('shop.retry') }}</button>
    </div>
    <p v-else-if="!data?.items.length" class="shop-message">{{ t('shop.emptyProducts') }}</p>
    <ul v-else class="shop-grid">
      <li v-for="product in data.items" :key="product.id" class="shop-product-card">
        <RouterLink :to="`/shop/products/${product.id}`">
          <ShopProductImage :src="product.image_url" :alt="shopName(product, locale)" lazy />
          <div class="shop-card-body">
            <p class="shop-muted">{{ locale === 'en' ? product.category_en : product.category_zh }}</p>
            <h2>{{ shopName(product, locale) }}</h2>
            <strong>{{ shopMoney(product.price_cents, locale) }}</strong>
            <p v-if="!product.stock" class="shop-muted">{{ t('shop.soldOut') }}</p>
          </div>
        </RouterLink>
      </li>
    </ul>
    <div v-if="data && data.total > SHOP_PAGE_SIZE" class="shop-pages">
      <button class="shop-secondary" type="button" :disabled="loading || page <= 1" @click="page -= 1">{{ t('shop.previous') }}</button>
      <span>{{ t('shop.page', { page }) }}</span>
      <button class="shop-secondary" type="button" :disabled="loading || page * SHOP_PAGE_SIZE >= data.total" @click="page += 1">{{ t('shop.next') }}</button>
    </div>
  </section>
</template>
