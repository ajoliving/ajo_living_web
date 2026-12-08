import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils';
import { afterEach, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { fetchShopOrders, fetchShopProducts, recordShopRefund } from '@/httpapis/shop';
import shopMessages from '@/i18n/locales/en/shop';
import type { ShopOrder } from '@/model/shop';
import ShopManagePage from './ShopManagePage.vue';

vi.mock('@/httpapis/shop', () => ({
  fetchShopFulfilment: vi.fn(), fetchShopOrders: vi.fn(), fetchShopProducts: vi.fn(),
  recordShopRefund: vi.fn(), saveShopCategory: vi.fn(), saveShopFulfilment: vi.fn(),
  saveShopProduct: vi.fn(), updateShopOrder: vi.fn(),
}));

enableAutoUnmount(afterEach);
afterEach(() => vi.restoreAllMocks());

it('lets staff record a completed manual refund for a legacy pending order', async () => {
  const createdAt = '2026-12-02T12:34:00Z';
  const order: ShopOrder = {
    id: 'test-refund', status: 'placed', payment_method: 'easylink', payment: { channel: 'WX_QR', status: 'paid' },
    total_cents: 100, created_at: createdAt, paid_at: createdAt, tracking: '',
    recipient: 'Test buyer', phone: '20000000', address: 'Test address', items: [],
    refunds: [{ status: 'pending', amount_cents: 100, created_at: createdAt }],
  };
  vi.mocked(fetchShopProducts).mockResolvedValue({ items: [], total: 0, categories: [] });
  vi.mocked(fetchShopOrders).mockResolvedValue({ items: [order], total: 1 });
  vi.mocked(recordShopRefund).mockResolvedValue({
    ...order, status: 'cancelled', payment: { channel: 'WX_QR', status: 'refunded' },
    refunds: [{ status: 'succeeded', amount_cents: 100, created_at: createdAt, completed_at: createdAt, note: 'Receipt 42' }],
  });
  const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true);
  const wrapper = mount(ShopManagePage, {
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { shop: shopMessages } } })] },
  });
  await wrapper.get('button[aria-pressed]:nth-child(3)').trigger('click');
  await flushPromises();
  await wrapper.get('.shop-order button').trigger('click');
  await wrapper.get('.shop-order input').setValue('Receipt 42');
  await wrapper.get('.shop-order form').trigger('submit');
  expect(confirm).toHaveBeenCalledOnce();
  expect(recordShopRefund).not.toHaveBeenCalled();
  await wrapper.get('.shop-order form').trigger('submit');
  await flushPromises();
  expect(recordShopRefund).toHaveBeenCalledExactlyOnceWith('test-refund', 'Receipt 42');
  expect(wrapper.text()).toContain('Refund recorded.');
  expect(wrapper.get('.shop-order').text()).toContain('Receipt 42');
  expect(wrapper.find('.shop-order button').exists()).toBe(false);
});
