<script setup lang="ts">
import { useI18n } from 'vue-i18n';
import { useSessionStore } from '@/stores/session';
import { useShopCart } from './shop_cart';
import './styles.scss';

const { t } = useI18n();
const cart = useShopCart();
const session = useSessionStore();
</script>

<template>
  <div class="shop">
    <nav class="shop-nav" :aria-label="t('shop.title')">
      <RouterLink class="shop-brand" to="/shop">{{ t('shop.title') }}</RouterLink>
      <div class="shop-nav-links">
        <RouterLink to="/shop/cart">{{ t('shop.cart') }} ({{ cart.count }})</RouterLink>
        <RouterLink v-if="session.isAuthenticated" to="/shop/orders">{{ t('shop.orders') }}</RouterLink>
        <RouterLink to="/shop/guest-orders">{{ t('shop.guestOrders') }}</RouterLink>
        <RouterLink v-if="session.currentUser.is_staff" to="/shop/manage">{{ t('shop.manage') }}</RouterLink>
      </div>
    </nav>
    <RouterView />
  </div>
</template>
