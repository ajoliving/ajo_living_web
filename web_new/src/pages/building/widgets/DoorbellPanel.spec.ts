import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import DoorbellPanel from './DoorbellPanel.vue';

const api = vi.hoisted(() => ({
  listDoorbells: vi.fn(), bindDoorbell: vi.fn(), doorbellViewer: vi.fn(),
}));
vi.mock('@/httpapis/doorbell', () => api);
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }));

describe('DoorbellPanel', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    api.listDoorbells.mockResolvedValue([{ id: 'one', name: 'Front', building_id: 'A', unit_id: '', online: true }]);
    api.doorbellViewer.mockResolvedValue('https://doorbell.example/viewer/one?ticket=example');
  });
  it('loads only the selected building and uses a ticket to open a device', async () => {
    const wrapper = mount(DoorbellPanel, { props: { buildingID: 'A' } });
    await flushPromises();
    expect(api.listDoorbells).toHaveBeenCalledWith('A');
    expect(wrapper.text()).toContain('Front');
    expect(wrapper.find('form').exists()).toBe(false);
    expect(wrapper.text()).not.toContain('building.doorbell.unbind');
    await wrapper.findAll('button').find(button => button.text().includes('building.doorbell.view'))!.trigger('click');
    await flushPromises();
    expect(api.doorbellViewer).toHaveBeenCalledWith('A', 'one');
    expect(wrapper.find('iframe').attributes('src')).toContain('/viewer/one');
    await wrapper.setProps({ buildingID: 'B' });
    await flushPromises();
    expect(api.listDoorbells).toHaveBeenCalledWith('B');
    expect(wrapper.find('iframe').exists()).toBe(false);
  });
});
