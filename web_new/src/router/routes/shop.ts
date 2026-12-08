// Public storefront, member purchases and staff fulfilment routes.
import type { RouteRecordRaw } from 'vue-router';

export const shopRoutes: RouteRecordRaw[] = [{
  path: '/shop',
  meta: { brandTitleKey: 'shop.title' },
  component: () => import('@/pages/shop/ShopLayout.vue'),
  children: [
    { path: '', component: () => import('@/pages/shop/ShopCataloguePage.vue'), meta: { titleKey: 'shop.title' } },
    { path: 'products/:id', component: () => import('@/pages/shop/ShopProductPage.vue'), meta: { titleKey: 'shop.title' } },
    {
      path: 'legacy-products/:legacyID/:slug?',
      alias: ['/product/:legacyID/:slug?', '/index.php/product/:legacyID/:slug?'],
      component: () => import('@/pages/shop/ShopProductPage.vue'),
      meta: { titleKey: 'shop.title' },
    },
    { path: 'cart', component: () => import('@/pages/shop/ShopCartPage.vue'), meta: { titleKey: 'shop.cart' } },
    { path: 'orders/:id?', component: () => import('@/pages/shop/ShopOrdersPage.vue'), meta: { titleKey: 'shop.orders', requiresAuth: true } },
    { path: 'guest-orders/:id?', component: () => import('@/pages/shop/ShopOrdersPage.vue'), meta: { titleKey: 'shop.guestOrders' } },
    { path: 'manage', component: () => import('@/pages/shop/ShopManagePage.vue'), meta: { titleKey: 'shop.manage', requiresAuth: true, requiresStaff: true } },
  ],
}];
