<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { fetchShopProducts } from '@/httpapis/shop';
import { SHOP_PAGE_SIZE, type ShopCatalogue, type ShopCatalogueSort } from '@/model/shop';
import ShopProductImage from './ShopProductImage.vue';
import { shopCategoryOptions, shopErrorKey, shopMoney, shopName } from './shop_format';

const { locale, t } = useI18n();
const searchInput = ref('');
const search = ref('');
const category = ref('');
const brand = ref('');
const sort = ref<ShopCatalogueSort>('newest');
const inStock = ref(false);
const minPrice = ref<number | ''>('');
const maxPrice = ref<number | ''>('');
const prices = ref<{ min?: number; max?: number }>({});
const priceError = ref(false);
const page = ref(1);
const data = ref<ShopCatalogue>();
const loading = ref(true);
const error = ref('');
const refresh = ref(0);
const categoryNavID = useId();
const categoryToggle = ref<HTMLButtonElement>();
const mobileCategoriesOpen = ref(false);
const categoryOptions = computed(() => shopCategoryOptions(data.value?.category_tree ?? [], locale.value));
const primaryCategories = computed(() => {
  const parents = new Set(categoryOptions.value.map(({ category }) => category.parent_id));
  return [
    ...categoryOptions.value.filter(({ category }) => !category.parent_id).map(({ category, label }) => ({
      id: `id:${category.id}`, label, hasChildren: parents.has(category.id),
    })),
    ...(data.value?.categories ?? []).map((group) => ({
      id: `legacy:${group.category_en || group.category_zh}`,
      label: shopName({ name_en: group.category_en, name_zh: group.category_zh }, locale.value),
      hasChildren: false,
    })).filter(({ label }) => label),
  ];
});
const activeOption = computed(() => categoryOptions.value.find(({ category: node }) => `id:${node.id}` === category.value));
const activePrimary = computed(() => activeOption.value ? `id:${activeOption.value.rootID}` : category.value);
const activeLabel = computed(() => activeOption.value?.label ?? primaryCategories.value.find(({ id }) => id === category.value)?.label);
const subCategories = computed(() => categoryOptions.value.filter(({ category: node, rootID }) =>
  rootID === activeOption.value?.rootID && node.id !== rootID,
));
const numberFormat = computed(() => new Intl.NumberFormat(locale.value));

watch([search, category, brand, sort, inStock, prices, page, refresh], async (_, __, onCleanup) => {
  let current = true;
  onCleanup(() => { current = false; });
  loading.value = true;
  error.value = '';
  try {
    const selected = category.value;
    const response = await fetchShopProducts({
      page: page.value,
      q: search.value,
      category: selected.startsWith('legacy:') ? selected.slice(7) : undefined,
      category_id: selected.startsWith('id:') ? selected.slice(3) : undefined,
      brand: brand.value || undefined,
      min_price_cents: prices.value.min,
      max_price_cents: prices.value.max,
      in_stock: inStock.value || undefined,
      sort: sort.value,
    });
    if (current) data.value = response;
  } catch (cause) {
    if (current) error.value = shopErrorKey(cause);
  } finally {
    if (current) loading.value = false;
  }
}, { immediate: true });

function submitFilters() {
  const min = minPrice.value === '' ? undefined : Math.round(minPrice.value * 100);
  const max = maxPrice.value === '' ? undefined : Math.round(maxPrice.value * 100);
  priceError.value = min !== undefined && max !== undefined && min > max;
  if (priceError.value) return;
  prices.value = { min, max };
  search.value = searchInput.value.trim();
  page.value = 1;
}

function clearFilters() {
  searchInput.value = category.value = brand.value = '';
  minPrice.value = maxPrice.value = '';
  sort.value = 'newest';
  inStock.value = false;
  submitFilters();
}

function selectCategory(id: string, hasChildren = false) {
  category.value = id;
  page.value = 1;
  if (mobileCategoriesOpen.value && !hasChildren) {
    mobileCategoriesOpen.value = false;
    categoryToggle.value?.focus();
  }
}
</script>

<template>
  <section class="shop-catalogue">
    <header class="shop-heading shop-intro">
      <p>{{ t('shop.storefrontIntro') }}</p>
    </header>

    <div class="shop-catalogue-layout">
      <aside v-if="primaryCategories.length" class="shop-category-sidebar">
        <button ref="categoryToggle" class="shop-category-toggle" type="button" :aria-controls="categoryNavID"
          :aria-expanded="mobileCategoriesOpen" @click="mobileCategoriesOpen = !mobileCategoriesOpen">
          <span>{{ t('shop.category') }}</span>
          <span class="shop-muted">{{ activeLabel || t('shop.allCategories') }}</span>
        </button>
        <nav :id="categoryNavID" class="shop-category-nav" :class="{ 'is-open': mobileCategoriesOpen }" :aria-label="t('shop.categoryNavigation')">
          <h2 class="shop-category-heading">{{ t('shop.category') }}</h2>
          <ul>
            <li><button type="button" :aria-pressed="!category" @click="selectCategory('')">{{ t('shop.allCategories') }}</button></li>
            <li v-for="group in primaryCategories" :key="group.id">
              <button type="button" :class="{ 'is-current-branch': activePrimary === group.id }"
                :aria-pressed="category === group.id" :aria-expanded="group.hasChildren ? activePrimary === group.id : undefined"
                @click="selectCategory(group.id, group.hasChildren)">{{ group.label }}</button>
              <ul v-if="activePrimary === group.id && subCategories.length" class="shop-subcategory-list" :aria-label="group.label">
                <li v-for="{ category: node, branchLabel } in subCategories" :key="node.id">
                  <button type="button" :aria-pressed="category === `id:${node.id}`" @click="selectCategory(`id:${node.id}`)">{{ branchLabel }}</button>
                </li>
              </ul>
            </li>
          </ul>
        </nav>
      </aside>

      <div class="shop-catalogue-content">

        <form class="shop-filters" role="search" @submit.prevent="submitFilters">
          <label class="shop-filter-search">{{ t('shop.search') }}
            <input v-model="searchInput" type="search" maxlength="120" :placeholder="t('shop.searchPlaceholder')">
          </label>
          <label>{{ t('shop.brand') }}
            <select v-model="brand" @change="page = 1">
              <option value="">{{ t('shop.allBrands') }}</option>
              <option v-for="name in data?.brands" :key="name" :value="name">{{ name }}</option>
            </select>
          </label>
          <label>{{ t('shop.catalogueSort') }}
            <select v-model="sort" @change="page = 1">
              <option value="newest">{{ t('shop.newestFirst') }}</option>
              <option value="sold_desc">{{ t('shop.bestSellers') }}</option>
              <option value="price_asc">{{ t('shop.lowestPriceFirst') }}</option>
              <option value="price_desc">{{ t('shop.highestPriceFirst') }}</option>
            </select>
          </label>
          <label>{{ t('shop.minPrice') }}
            <input v-model.number="minPrice" type="number" min="0" max="100000" step="0.01" inputmode="decimal" placeholder="HK$">
          </label>
          <label>{{ t('shop.maxPrice') }}
            <input v-model.number="maxPrice" type="number" min="0" max="100000" step="0.01" inputmode="decimal" placeholder="HK$">
          </label>
          <label class="shop-stock-filter">
            <input v-model="inStock" type="checkbox" @change="page = 1"> {{ t('shop.inStockOnly') }}
          </label>
          <div class="shop-actions">
            <button class="shop-primary" type="submit">{{ t('shop.applyFilters') }}</button>
            <button class="shop-secondary" type="button" @click="clearFilters">{{ t('shop.clearFilters') }}</button>
          </div>
          <p v-if="priceError" class="shop-message shop-filter-error" role="alert">{{ t('shop.invalidPriceRange') }}</p>
        </form>

        <p v-if="loading" role="status">{{ t('shop.loading') }}</p>
        <div v-else-if="error" role="alert" class="shop-message">
          {{ t(error) }} <button class="shop-secondary" type="button" @click="refresh += 1">{{ t('shop.retry') }}</button>
        </div>
        <p v-else-if="!data?.items.length" class="shop-message">{{ t('shop.emptyProducts') }}</p>
        <ul v-else class="shop-grid">
          <li v-for="product in data.items" :key="product.id" class="shop-product-card">
            <RouterLink :to="`/shop/products/${product.id}`">
              <ShopProductImage :src="product.image_url || product.details?.gallery_urls?.[0] || ''" :alt="shopName(product, locale)" lazy />
              <div class="shop-card-body">
                <p class="shop-muted">{{ shopName({ name_en: product.category_en, name_zh: product.category_zh }, locale) }}</p>
                <h2>{{ shopName(product, locale) }}</h2>
                <strong>{{ shopMoney(product.price_cents, locale) }}</strong>
                <del v-if="product.details && product.details.compare_at_price_cents > product.price_cents" class="shop-muted">
                  <span class="sr-only">{{ t('shop.originalPrice') }}</span> {{ shopMoney(product.details.compare_at_price_cents, locale) }}
                </del>
                <p v-if="!product.stock" class="shop-muted">{{ t('shop.soldOut') }}</p>
                <div class="shop-product-metrics shop-muted">
                  <span>{{ t('shop.productViews', { count: numberFormat.format(product.view_count ?? 0) }) }}</span>
                  <span>{{ t('shop.productSold', { count: numberFormat.format(product.sold_count ?? 0) }) }}</span>
                </div>
              </div>
            </RouterLink>
          </li>
        </ul>
        <div v-if="data && data.total > SHOP_PAGE_SIZE" class="shop-pages">
          <button class="shop-secondary" type="button" :disabled="loading || page <= 1" @click="page -= 1">{{ t('shop.previous') }}</button>
          <span>{{ t('shop.page', { page }) }}</span>
          <button class="shop-secondary" type="button" :disabled="loading || page * SHOP_PAGE_SIZE >= data.total" @click="page += 1">{{ t('shop.next') }}</button>
        </div>
      </div>
    </div>
  </section>
</template>
