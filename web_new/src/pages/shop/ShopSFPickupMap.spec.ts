// Select the same pickup code from the map and from the accessible list.
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils';
import { afterEach, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { fetchShopSFPickupPoints } from '@/httpapis/shop';
import shopMessages from '@/i18n/locales/en/shop';
import type { ShopSFPickupPoint } from '@/model/shop';
import ShopSFPickupMap from './ShopSFPickupMap.vue';

vi.mock('@/httpapis/shop', () => ({ fetchShopSFPickupPoints: vi.fn() }));
enableAutoUnmount(afterEach);
afterEach(() => vi.unstubAllGlobals());

function mountMap(modelValue = '') {
  vi.mocked(fetchShopSFPickupPoints).mockResolvedValue([
    { code: 'TESTSTATION', type: 'station', name_zh: '測試站', name_en: 'Test Station', district: '灣仔區', region: 'hong_kong_island',
      address_zh: '測試站地址', address_en: 'Test station address', latitude: 22.34, longitude: 114.16 },
    { code: 'TESTLOCKER', type: 'locker', name_zh: '測試櫃', name_en: 'Test Locker', district: '沙田區', district_en: 'Sha Tin District', region: 'new_territories', access: 'residents',
      address_zh: '測試櫃地址', address_en: 'Test locker address', latitude: 22.35, longitude: 114.17 },
  ] satisfies ShopSFPickupPoint[]);
  return mount(ShopSFPickupMap, {
    props: { modelValue },
    global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { shop: shopMessages } } })] },
  });
}

const positionNearLocker = { coords: { latitude: 22.349, longitude: 114.169 } } as GeolocationPosition;

it('filters and selects a point manually when location permission is denied', async () => {
  vi.stubGlobal('navigator', {
    geolocation: { getCurrentPosition: (_success: PositionCallback, fail: PositionErrorCallback) => fail({ code: 1 } as GeolocationPositionError) },
  });
  const wrapper = mountMap();
  await flushPromises();
  expect(wrapper.text()).toContain(shopMessages.pickupLocationUnavailable);
  expect(wrapper.emitted('update:modelValue')).toBeUndefined();
  await wrapper.get('button[aria-label="Test Station (TESTSTATION)"]').trigger('click');
  expect(wrapper.emitted('update:modelValue')?.[0]).toEqual(['TESTSTATION']);
  await wrapper.findAll('select')[1]!.setValue('new_territories');
  expect(wrapper.findAll('select')[2]!.text()).toContain('Sha Tin District');
  await wrapper.findAll('select')[2]!.setValue('沙田區');
  expect(wrapper.find('button[aria-label="Test Station (TESTSTATION)"]').exists()).toBe(false);
  const picker = wrapper.get('input[role="combobox"]');
  await picker.trigger('focus');
  await picker.setValue('testlocker');
  expect(wrapper.get('li[role="option"]').text()).toContain('Residents only');
  await picker.trigger('keydown', { key: 'ArrowDown' });
  await picker.trigger('keydown', { key: 'Enter' });
  expect(wrapper.emitted('update:modelValue')?.[1]).toEqual(['TESTLOCKER']);
  await wrapper.setProps({ modelValue: 'TESTLOCKER' });
  expect(wrapper.get('.shop-picked-point').text()).toContain('Residents only');
  expect(wrapper.get('.shop-picked-point').element.nextElementSibling).toBe(wrapper.get('.shop-pickup-map').element);
});

it('automatically selects the closest point and centres the map on it', async () => {
  const getCurrentPosition = vi.fn((success: PositionCallback) => success(positionNearLocker));
  vi.stubGlobal('navigator', { geolocation: { getCurrentPosition } });
  const wrapper = mountMap();
  await flushPromises();
  expect(getCurrentPosition).toHaveBeenCalledTimes(1);
  expect(wrapper.emitted('update:modelValue')).toEqual([['TESTLOCKER']]);
  await wrapper.setProps({ modelValue: 'TESTLOCKER' });
  expect(wrapper.get('.shop-picked-point').text()).toContain(shopMessages.nearestPickupSelected);
  const pin = wrapper.get('button[aria-label="Test Locker (TESTLOCKER)"]');
  expect(pin.attributes('aria-pressed')).toBe('true');
  expect((pin.element as HTMLElement).style.left).toBe('0px');
  expect((pin.element as HTMLElement).style.top).toBe('0px');
});

it('keeps an existing selection and ignores late location results after a manual choice', async () => {
  const getCurrentPosition = vi.fn<(success: PositionCallback) => void>();
  vi.stubGlobal('navigator', { geolocation: { getCurrentPosition } });
  const existing = mountMap('TESTSTATION');
  await flushPromises();
  expect(getCurrentPosition).not.toHaveBeenCalled();
  expect(existing.get('.shop-picked-point').text()).toContain('Test Station');

  const wrapper = mountMap();
  await flushPromises();
  expect(wrapper.text()).toContain(shopMessages.locatingPickup);
  await wrapper.get('button[aria-label="Test Station (TESTSTATION)"]').trigger('click');
  getCurrentPosition.mock.calls[0]![0](positionNearLocker);
  await flushPromises();
  expect(wrapper.emitted('update:modelValue')).toEqual([['TESTSTATION']]);
});
