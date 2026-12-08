// Regression coverage for option selection and independent cart lines.
import { createPinia } from 'pinia';
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils';
import { createI18n } from 'vue-i18n';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { fetchShopProduct } from '@/httpapis/shop';
import shopMessages from '@/i18n/locales/en/shop';
import type { ShopProduct } from '@/model/shop';
import ShopProductPage from './ShopProductPage.vue';
import { useShopCart } from './shop_cart';

const productID = '01M89F0K07TQPX9R2NDT2AM0CT';
const blueID = '01M89F0K07TQPX9R2NDT2AM0CV';
const whiteID = '01M89F0K07TQPX9R2NDT2AM0CW';
const { push } = vi.hoisted(() => ({ push: vi.fn() }));
vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { id: productID }, query: {} }),
  useRouter: () => ({ replace: vi.fn(), push }),
}));
vi.mock('@/httpapis/shop', () => ({ fetchShopProduct: vi.fn(), recordShopProductView: vi.fn().mockResolvedValue(undefined), resolveShopLegacyProduct: vi.fn() }));

enableAutoUnmount(afterEach);
afterEach(() => window.localStorage.clear());

describe('Shop product options', () => {
  it('uses the selected option prices and preserves both lines independently', async () => {
    const product: ShopProduct = {
      id: productID, sku: 'FILTER', name_zh: '濾水壺', name_en: '', category_zh: '廚房', category_en: '',
      description_zh: '', description_en: '', price_cents: 995, image_url: '', stock: 4, published: true,
      revision: 1, has_variants: true,
      variants: [
        { id: blueID, sku: 'FILTER-BLUE', name_zh: '藍色', name_en: 'Blue', price_cents: 995, compare_at_price_cents: 0, stock: 1, active: true },
        { id: whiteID, sku: 'FILTER-WHITE', name_zh: '白色', name_en: 'White', price_cents: 1295, compare_at_price_cents: 1500, stock: 3, active: true },
      ],
    };
    vi.mocked(fetchShopProduct).mockResolvedValue(product);
    const pinia = createPinia();
    const wrapper = mount(ShopProductPage, {
      global: {
        plugins: [pinia, createI18n({ legacy: false, locale: 'en', messages: { en: { shop: shopMessages } } })],
        stubs: { RouterLink: RouterLinkStub },
      },
    });
    await flushPromises();
    expect(wrapper.get('h1').text()).toBe('濾水壺');
    expect(wrapper.get('button.shop-primary').attributes('disabled')).toBeDefined();
    await wrapper.get('select').setValue(blueID);
    await wrapper.get('button.shop-primary').trigger('click');
    await wrapper.get('button.shop-primary').trigger('click');
    await wrapper.get('select').setValue(whiteID);
    expect(wrapper.get('.shop-price').text()).toContain('12.95');
    await wrapper.get('button[aria-label="Increase quantity"]').trigger('click');
    await wrapper.findAll('button').find((button) => button.text() === 'Buy now')!.trigger('click');
    expect(push).toHaveBeenCalledWith({ path: '/shop/cart', query: { buy: productID, variant: whiteID, quantity: '2' } });
    const cart = useShopCart(pinia);
    expect(cart.lines).toEqual([{ id: productID, variantID: blueID, quantity: 1 }]);
    await wrapper.get('button.shop-primary').trigger('click');
    expect(wrapper.get('.shop-cart-confirmation').text()).toContain('Go to checkout');

    expect(cart.lines).toEqual([
      { id: productID, variantID: blueID, quantity: 1 },
      { id: productID, variantID: whiteID, quantity: 2 },
    ]);
    cart.remove(productID, whiteID);
    expect(cart.lines).toEqual([{ id: productID, variantID: blueID, quantity: 1 }]);
  });
});
