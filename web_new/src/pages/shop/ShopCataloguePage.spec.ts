import { flushPromises, mount } from '@vue/test-utils';
import { createI18n } from 'vue-i18n';
import { expect, it, vi } from 'vitest';
import { fetchShopProducts } from '@/httpapis/shop';
import shopMessages from '@/i18n/locales/en/shop';
import ShopCataloguePage from './ShopCataloguePage.vue';

vi.mock('@/httpapis/shop', () => ({ fetchShopProducts: vi.fn() }));

it('introduces SmartClub and filters by top-level and nested categories in the sidebar', async () => {
  vi.mocked(fetchShopProducts).mockResolvedValue({
    items: [], total: 0,
    categories: [{ category_en: 'Legacy', category_zh: '舊分類' }],
    category_tree: [
      { id: 'kitchen', name_en: 'Kitchen', name_zh: '廚房', sort_order: 0 },
      { id: 'appliances', name_en: 'Appliances', name_zh: '家電', sort_order: 0, parent_id: 'kitchen' },
      { id: 'kettles', name_en: 'Kettles', name_zh: '水壺', sort_order: 0, parent_id: 'appliances' },
    ],
  });
  const wrapper = mount(ShopCataloguePage, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { shop: shopMessages } } })],
      stubs: { RouterLink: true },
    },
  });
  try {
    await flushPromises();
    expect(wrapper.find('.shop-intro h1').exists()).toBe(false);
    expect(wrapper.get('.shop-intro p').text()).toBe(shopMessages.storefrontIntro);
    const navigation = wrapper.get('aside nav');
    const root = navigation.get('ul > li:nth-child(2) > button');
    const toggle = wrapper.get('.shop-category-toggle');
    expect(root.text()).toBe('Kitchen');
    expect(wrapper.findAll('form select').map((select) => select.get('option:first-child').text())).toEqual(['All brands', 'Newest first']);

    await toggle.trigger('click');
    await root.trigger('click');
    await flushPromises();
    expect(fetchShopProducts).toHaveBeenLastCalledWith(expect.objectContaining({ category_id: 'kitchen', page: 1 }));
    expect(toggle.attributes('aria-expanded')).toBe('true');
    const leaf = navigation.get('.shop-subcategory-list > li:last-child > button');
    expect(leaf.text()).toBe('Appliances › Kettles');
    await leaf.trigger('click');
    await flushPromises();
    expect(root.attributes('aria-expanded')).toBe('true');
    expect(leaf.attributes('aria-pressed')).toBe('true');
    expect(toggle.attributes('aria-expanded')).toBe('false');
    expect(fetchShopProducts).toHaveBeenLastCalledWith(expect.objectContaining({ category_id: 'kettles', page: 1 }));

    await navigation.findAll('button').find((button) => button.text() === 'Legacy')!.trigger('click');
    await flushPromises();
    expect(fetchShopProducts).toHaveBeenLastCalledWith(expect.objectContaining({ category: 'Legacy', category_id: undefined }));
    expect(navigation.find('.shop-subcategory-list').exists()).toBe(false);
  } finally {
    wrapper.unmount();
  }
});
