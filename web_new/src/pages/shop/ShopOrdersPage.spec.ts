/*
 * 商城訂單付款測試。
 * 1. 驗證手動開始付款及安全的外部付款連結。
 * 2. 驗證返回後只查詢已開始的付款。
 */
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { fetchGuestShopOrder, fetchShopOrder, refreshShopPayment } from '@/httpapis/shop';
import shopMessages from '@/i18n/locales/en/shop';
import type { ShopOrder, ShopPayment } from '@/model/shop';
import ShopOrdersPage from './ShopOrdersPage.vue';

const route = vi.hoisted(() => ({ path: '/shop/orders/order-1', params: { id: 'order-1' }, query: { payment: '' } }));
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ push: vi.fn() }) }));
vi.mock('@/httpapis/shop', () => ({
  cancelGuestShopOrder: vi.fn(),
  cancelShopOrder: vi.fn(),
  fetchGuestShopOrder: vi.fn(),
  fetchShopOrder: vi.fn(),
  fetchShopOrders: vi.fn(),
  refreshShopPayment: vi.fn(),
  refreshGuestShopPayment: vi.fn(),
}));

enableAutoUnmount(afterEach);
beforeEach(() => {
  vi.resetAllMocks();
  route.query.payment = '';
  route.path = '/shop/orders/order-1';
  route.params.id = 'order-1';
});

// 1. 建立測試訂單。
function makeOrder(payment: ShopPayment): ShopOrder {
  return {
    id: route.params.id,
    status: 'placed',
    payment_method: 'easylink',
    payment,
    total_cents: 8000,
    created_at: '2026-11-25T00:00:00Z',
    tracking: '',
    recipient: 'Test recipient',
    phone: '20000000',
    address: 'Test address',
    items: [],
  };
}

// 2. 掛載訂單頁並保留付款操作。
function mountOrders() {
  return mount(ShopOrdersPage, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { shop: shopMessages } } })],
      stubs: { RouterLink: true, QrCodeImage: true },
    },
  });
}

describe('Shop order payment', () => {
  it('only starts a new payment on click and does not render an unsafe hosted URL', async () => {
    route.query.payment = 'return';
    vi.mocked(fetchShopOrder).mockResolvedValue(makeOrder({ channel: 'WX_H5', status: 'pending', started: false }));
    vi.mocked(refreshShopPayment).mockResolvedValue(makeOrder({
      channel: 'WX_H5', status: 'pending', started: true, pay_data_type: 'payUrl', pay_data: 'http://payment.example.test',
    }));
    const wrapper = mountOrders();
    await flushPromises();
    expect(refreshShopPayment).not.toHaveBeenCalled();
    await wrapper.get('button').trigger('click');
    await flushPromises();
    expect(refreshShopPayment).toHaveBeenCalledExactlyOnceWith('order-1');
    expect(wrapper.find('a.shop-primary').exists()).toBe(false);
    expect(wrapper.text()).toContain('Check payment status');
  });

  it('reconciles a started payment on return and removes payment and cancellation controls after payment', async () => {
    route.query.payment = 'return';
    vi.mocked(fetchShopOrder).mockResolvedValue(makeOrder({
      channel: 'ALI_H5', status: 'pending', started: true, pay_data_type: 'payUrl', pay_data: 'https://payment.example.test',
    }));
    vi.mocked(refreshShopPayment).mockResolvedValue(makeOrder({ channel: 'ALI_H5', status: 'paid', started: true }));
    const wrapper = mountOrders();
    await flushPromises();
    expect(refreshShopPayment).toHaveBeenCalledExactlyOnceWith('order-1');
    expect(wrapper.text()).toContain('Paid');
    expect(wrapper.find('a.shop-primary').exists()).toBe(false);
    expect(wrapper.text()).not.toContain('Cancel order');
  });

  it('looks up a guest order only with its separate key', async () => {
    const id = '01M89F0K07TQPX9R2NDT2AM0CT';
    const key = 'ab'.repeat(32);
    route.path = `/shop/guest-orders/${id}`;
    route.params.id = id;
    vi.mocked(fetchGuestShopOrder).mockResolvedValue(makeOrder({ channel: 'ALI_H5', status: 'paid' }));
    const wrapper = mountOrders();
    await flushPromises();
    expect(fetchGuestShopOrder).not.toHaveBeenCalled();
    await wrapper.get('input[type="password"]').setValue(key);
    await wrapper.get('form').trigger('submit');
    await flushPromises();
    expect(fetchGuestShopOrder).toHaveBeenCalledExactlyOnceWith(id, key);
    expect(fetchShopOrder).not.toHaveBeenCalled();
    expect(wrapper.text()).toContain('Show order key');
    expect(wrapper.html()).not.toContain(key);
  });
});
