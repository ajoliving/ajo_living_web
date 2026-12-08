import { flushPromises, mount } from '@vue/test-utils';
import { createPinia } from 'pinia';
import { createI18n } from 'vue-i18n';
import { expect, it, vi } from 'vitest';
import { fetchShopPaymentOptions } from '@/httpapis/shop';
import shopMessages from '@/i18n/locales/en/shop';
import ShopCartPage from './ShopCartPage.vue';

const { productID, session } = vi.hoisted(() => ({
  productID: '01M89F0K07TQPX9R2NDT2AM0CT',
  session: { isAuthenticated: true, currentUser: { public_id: 'TEST_MEMBER' } },
}));

vi.mock('vue-router', () => ({
  useRoute: () => ({ query: { buy: productID, quantity: '1' }, fullPath: '/shop/cart' }),
  useRouter: () => ({ push: vi.fn() }),
}));
vi.mock('@/stores/session', () => ({
  useSessionStore: () => session,
}));
vi.mock('@/httpapis/shop', () => ({
  fetchShopProduct: vi.fn().mockResolvedValue({ id: productID, name_en: 'Test product', stock: 2, price_cents: 1000 }),
  fetchShopLoyalty: vi.fn().mockResolvedValue({ balance: 300, points_per_hkd: 100, reward_per_hkd: 10 }),
  fetchShopPaymentOptions: vi.fn().mockResolvedValue(['WX_H5']),
  fetchShopFulfilment: vi.fn().mockResolvedValue({ delivery_fee_cents: 300, free_shipping_min_cents: 5000 }),
}));

it('puts recipient details first and applies points only to merchandise at checkout', async () => {
  const wrapper = mount(ShopCartPage, {
    global: {
      plugins: [createPinia(), createI18n({ legacy: false, locale: 'en', messages: { en: { shop: shopMessages } } })],
      stubs: { RouterLink: true },
    },
  });
  try {
    await flushPromises();
    const form = wrapper.get('form');
    expect(form.findAll('label').slice(0, 3).map((label) => label.element.firstChild?.textContent?.trim())).toEqual([
      shopMessages.recipient, shopMessages.phone, shopMessages.fulfilmentLabel,
    ]);
    await form.findAll('button').find((button) => button.text() === shopMessages.useMaxPoints)!.trigger('click');
    const totals = form.get('dl');
    expect(totals.findAll('dd').map((amount) => amount.text().replace(/\u00a0/g, ' ')))
      .toEqual(['HKD 10.00', 'HKD 3.00', '−HKD 3.00', 'HKD 10.00', '70 points']);
  } finally {
    wrapper.unmount();
  }
});

it.each([
  { availability: 'disabled', channels: [] },
  { availability: 'enabled', channels: ['WX_H5'] },
])('shows guest checkout with online payment $availability', async ({ channels }) => {
  session.isAuthenticated = false;
  vi.mocked(fetchShopPaymentOptions).mockResolvedValueOnce(channels);
  const wrapper = mount(ShopCartPage, {
    global: {
      plugins: [createPinia(), createI18n({ legacy: false, locale: 'en', messages: { en: { shop: shopMessages } } })],
      stubs: { RouterLink: true },
    },
  });
  try {
    await flushPromises();
    const form = wrapper.get('form');
    if (channels.length) {
      expect(form.text()).toContain(shopMessages.paymentMethod);
      expect(form.find('select option[value="WX_H5"]').exists()).toBe(true);
      expect(form.text()).not.toContain(shopMessages.guestPaymentUnavailable);
    } else {
      expect(form.text()).toContain(shopMessages.guestPaymentUnavailable);
      expect(form.find('button[type="submit"]').exists()).toBe(false);
    }
  } finally {
    wrapper.unmount();
    session.isAuthenticated = true;
  }
});
