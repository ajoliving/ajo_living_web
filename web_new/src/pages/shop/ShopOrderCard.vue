<!--
 * 商城訂單摘要。
 * 1. 顯示商品、配送及訂單進度。
 * 2. 獨立呈現線上付款方式及狀態。
-->
<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import type { ShopOrder } from '@/model/shop';
import { shopMoney, shopName } from './shop_format';

const props = defineProps<{ order: ShopOrder; link?: boolean }>();
const { locale, t } = useI18n();
const refund = computed(() => {
  const refunds = props.order.refunds;
  return refunds?.[refunds.length - 1];
});
const dateFormat = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Hong_Kong' }));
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
          {{ dateFormat.format(new Date(order.created_at)) }}
        </time>
      </div>
      <span class="shop-state">{{ t(order.status === 'placed' && order.payment?.status === 'pending' ? 'shop.orderPlaced' : `shop.status.${order.status}`) }}</span>
    </header>
    <ul class="shop-order-items">
      <li v-for="item in order.items" :key="item.sku">
        <span>
          {{ shopName(item, locale) }}
          <template v-if="item.variant_name_zh || item.variant_name_en">
            · {{ shopName({ name_zh: item.variant_name_zh, name_en: item.variant_name_en }, locale) }}
          </template>
          ({{ t('shop.itemQuantity', { quantity: item.quantity }) }})
        </span>
        <span>{{ shopMoney(item.unit_price_cents * item.quantity, locale) }}</span>
      </li>
    </ul>
    <dl class="shop-totals">
      <div><dt>{{ t('shop.subtotal') }}</dt><dd>{{ shopMoney(order.total_cents - (order.shipping_fee_cents ?? 0) + (order.points_discount_cents ?? 0), locale) }}</dd></div>
      <div><dt>{{ t('shop.shippingFee') }}</dt><dd>{{ shopMoney(order.shipping_fee_cents ?? 0, locale) }}</dd></div>
      <div v-if="order.points_used"><dt>{{ t('shop.pointsDiscount') }}</dt>
        <dd>−{{ shopMoney(order.points_discount_cents ?? 0, locale) }} · {{ t('shop.pointsCount', { count: order.points_used }) }}</dd>
      </div>
      <div><dt>{{ t('shop.total') }}</dt><dd>{{ shopMoney(order.total_cents, locale) }}</dd></div>
      <div v-if="order.reward_points && order.status !== 'cancelled' && refund?.status !== 'succeeded'">
        <dt>{{ t(order.reward_granted_at ? 'shop.creditedReward' : 'shop.expectedReward') }}</dt>
        <dd>{{ t('shop.pointsCount', { count: order.reward_points }) }}</dd>
      </div>
      <template v-if="order.payment">
        <div><dt>{{ t('shop.paymentMethod') }}</dt><dd>{{ t(`shop.paymentChannels.${order.payment.channel}`) }}</dd></div>
        <div><dt>{{ t('shop.paymentStatus') }}</dt><dd>{{ t(`shop.paymentStates.${order.payment.status}`) }}</dd></div>
      </template>
      <div v-else><dt>{{ t('shop.payment') }}</dt><dd>{{ t(refund?.status === 'succeeded' || (order.status === 'cancelled' && order.payment_method === 'ajo_points')
        ? 'shop.paymentStates.refunded' : order.payment_method === 'ajo_points' ? 'shop.paidWithPoints' : order.paid_at ? 'shop.paid' : 'shop.cod') }}</dd></div>
      <div v-if="order.payment_merchant_ref"><dt>{{ t('shop.paymentMerchantRef') }}</dt><dd>{{ order.payment_merchant_ref }}</dd></div>
      <div v-if="refund">
        <dt>{{ t('shop.refundStatus') }}</dt>
        <dd>{{ t(`shop.refundStates.${refund.status}`) }}<template v-if="refund.status === 'succeeded' && refund.completed_at">
          · <time :datetime="refund.completed_at">{{ dateFormat.format(new Date(refund.completed_at)) }}</time>
        </template></dd>
      </div>
      <div v-if="refund?.note"><dt>{{ t('shop.refundRecordNote') }}</dt><dd>{{ refund.note }}</dd></div>
      <div><dt>{{ t('shop.recipient') }}</dt><dd>{{ order.recipient }}</dd></div>
      <div><dt>{{ t('shop.phone') }}</dt><dd>{{ order.phone }}</dd></div>
      <div><dt>{{ t('shop.fulfilmentLabel') }}</dt><dd>{{ t(`shop.fulfilment.${order.fulfilment ?? 'delivery'}`) }}</dd></div>
      <div v-if="order.pickup_name"><dt>{{ t('shop.pickupLocation') }}</dt>
        <dd>{{ shopName({ name_zh: order.pickup_name, name_en: order.pickup_name_en }, locale) }}{{ order.pickup_code ? ` · ${order.pickup_code}` : '' }}</dd>
      </div>
      <div><dt>{{ t(order.fulfilment && order.fulfilment !== 'delivery' ? 'shop.pickupAddress' : 'shop.deliveryAddress') }}</dt><dd>{{ order.address }}</dd></div>
      <div v-if="order.tracking"><dt>{{ t('shop.sfTracking') }}</dt><dd>{{ order.tracking }}</dd></div>
    </dl>
    <slot />
  </article>
</template>
