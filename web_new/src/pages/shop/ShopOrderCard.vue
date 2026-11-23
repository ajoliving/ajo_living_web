<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import type { ShopOrder } from '@/model/shop';
import { shopMoney, shopName } from './shop_format';

defineProps<{ order: ShopOrder; link?: boolean }>();
const { locale, t } = useI18n();
</script>

<template>
  <article class="shop-order shop-panel">
    <header class="shop-order-head">
      <div>
        <h2>
          <RouterLink v-if="link" :to="`/shop/orders/${order.id}`">{{ order.id }}</RouterLink>
          <span v-else>{{ order.id }}</span>
        </h2>
        <time :datetime="order.created_at">
          {{ new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Hong_Kong' }).format(new Date(order.created_at)) }}
        </time>
      </div>
      <span class="shop-state">{{ t(`shop.status.${order.status}`) }}</span>
    </header>
    <ul class="shop-order-items">
      <li v-for="item in order.items" :key="item.sku">
        <span>{{ shopName(item, locale) }} ({{ t('shop.itemQuantity', { quantity: item.quantity }) }})</span>
        <span>{{ shopMoney(item.unit_price_cents * item.quantity, locale) }}</span>
      </li>
    </ul>
    <dl class="shop-totals">
      <div><dt>{{ t('shop.total') }}</dt><dd>{{ shopMoney(order.total_cents, locale) }}</dd></div>
      <div><dt>{{ t('shop.payment') }}</dt><dd>{{ t(order.paid_at ? 'shop.paid' : 'shop.cod') }}</dd></div>
      <div><dt>{{ t('shop.recipient') }}</dt><dd>{{ order.recipient }}</dd></div>
      <div><dt>{{ t('shop.phone') }}</dt><dd>{{ order.phone }}</dd></div>
      <div><dt>{{ t('shop.deliveryAddress') }}</dt><dd>{{ order.address }}</dd></div>
      <div v-if="order.tracking"><dt>{{ t('shop.tracking') }}</dt><dd>{{ order.tracking }}</dd></div>
    </dl>
    <slot />
  </article>
</template>
