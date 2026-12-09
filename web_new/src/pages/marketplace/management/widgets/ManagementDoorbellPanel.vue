<!-- 門鈴設備依大廈管理；列表沿用廣告列表樣式。 -->
<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { adminCreateDoorbell, adminListDoorbells, adminUpdateDoorbell, adminDoorbellSecret, type AdminDoorbell } from '@/httpapis/doorbell';
import { fetchPosBuildings } from '@/httpapis/building';
import type { PosBuilding } from '@/model/community';
import AppIcon from '@/shared/components/base/AppIcon.vue';
import ManagementPagination from './ManagementPagination.vue';
import '../styles.scss';

const { t } = useI18n();
const devices = ref<AdminDoorbell[]>([]);
const buildings = ref<PosBuilding[]>([]);
const busy = ref(false);
const error = ref('');
const credentials = ref<{ id: string; secret: string } | null>(null);
const editing = ref('');
const showForm = ref(false);
const keyword = ref('');
const status = ref('');
const page = ref(1);
const pageSize = 10;
const form = reactive({ id: '', name: '', building_id: '', enabled: true, work_mode: 0, ring_duration: 30 });
const buildingID = (b: PosBuilding) => String(b.building_id || b.id || '').trim();
const buildingName = (b: PosBuilding) => b.buildname_chi || b.buildname || b.name || buildingID(b);
const buildingLabel = (id: string) => {
  if (id === 'UNASSIGNED') return t('marketplace.management.doorbell.unassigned');
  const found = buildings.value.find(b => buildingID(b) === id);
  return found ? buildingName(found) : id;
};
const filtered = computed(() => devices.value.filter(item => {
  const key = keyword.value.trim().toLowerCase();
  return (!status.value || (status.value === 'enabled' ? item.enabled : !item.enabled)) &&
    [item.id, item.name, item.building_id, buildingLabel(item.building_id)].some(value => value.toLowerCase().includes(key));
}));
const rows = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize));
watch([keyword, status], () => { page.value = 1; });
function clear() { Object.assign(form, { id: '', name: '', building_id: '', enabled: true, work_mode: 0, ring_duration: 30 }); editing.value = ''; showForm.value = false; }
async function reload() {
  busy.value = true; error.value = '';
  try { devices.value = await adminListDoorbells(); }
  catch { error.value = t('marketplace.management.doorbell.error'); }
  finally { busy.value = false; }
}
function edit(item: AdminDoorbell) { credentials.value = null; editing.value = item.id; showForm.value = true; Object.assign(form, item); }
async function save() {
  if (busy.value || !form.id.trim() || !form.name.trim() || !form.building_id.trim()) return;
  const existing = devices.value.find(item => item.id === editing.value);
  if (existing && existing.building_id !== form.building_id && !window.confirm(t('marketplace.management.doorbell.rebindBuildingConfirm'))) return;
  busy.value = true; error.value = ''; credentials.value = null;
  try {
    const input = { name: form.name.trim(), building_id: form.building_id, unit_id: '', enabled: form.enabled, work_mode: Number(form.work_mode), ring_duration: Number(form.ring_duration) };
    if (editing.value) await adminUpdateDoorbell(editing.value, input);
    else {
      const created = await adminCreateDoorbell({ id: form.id.trim(), name: input.name, building_id: input.building_id, unit_id: '' });
      credentials.value = { id: created.device.id, secret: created.device_secret };
    }
    clear(); await reload();
  } catch { error.value = t('marketplace.management.doorbell.saveError'); }
  finally { busy.value = false; }
}
async function showSecret(item: AdminDoorbell) {
  busy.value = true; error.value = ''; credentials.value = null;
  try {
    const result = await adminDoorbellSecret(item.id);
    if (!result.available || !result.device_secret) { error.value = t('marketplace.management.doorbell.oldSecretUnavailable'); return; }
    credentials.value = { id: item.id, secret: result.device_secret };
  } catch { error.value = t('marketplace.management.doorbell.secretLoadError'); }
  finally { busy.value = false; }
}
async function toggle(item: AdminDoorbell) {
  busy.value = true; error.value = '';
  try { await adminUpdateDoorbell(item.id, { name:item.name, building_id:item.building_id, unit_id:item.unit_id, enabled:!item.enabled, work_mode:item.work_mode, ring_duration:item.ring_duration }); await reload(); }
  catch { error.value = t('marketplace.management.doorbell.saveError'); }
  finally { busy.value = false; }
}
onMounted(() => { void reload(); void fetchPosBuildings().then(items => { buildings.value = items; }).catch(() => {}); });
</script>
<template>
  <section class="management-list-page">
    <header class="management-list-header"><div><p class="management-list-kicker">{{ t('marketplace.management.title') }}</p><h1>{{ t('marketplace.management.doorbell.title') }}</h1><p>{{ t('marketplace.management.doorbell.buildingDescription') }}</p></div><button class="management-list-button" type="button" @click="clear(); showForm = true"><AppIcon name="plus-square" :size="16" />{{ t('marketplace.management.doorbell.add') }}</button></header>
    <p v-if="error" class="doorbell-error" role="alert">{{ error }}</p>
    <div v-if="credentials" class="doorbell-form" role="status"><strong>{{ t('marketplace.management.doorbell.credentials') }} — {{ credentials.id }}</strong><p>{{ t('marketplace.management.doorbell.secretHint') }}</p><label>{{ t('marketplace.management.doorbell.deviceSecret') }}<input :value="credentials.secret" readonly></label><button class="management-list-action" type="button" @click="credentials = null">{{ t('marketplace.management.doorbell.close') }}</button></div>
    <article class="management-list-panel"><div class="management-list-toolbar"><label class="management-list-search"><AppIcon name="search" :size="16" /><input v-model="keyword" type="search" :placeholder="t('marketplace.management.doorbell.search')" :aria-label="t('marketplace.management.doorbell.search')"></label><select v-model="status" class="management-list-select" :aria-label="t('marketplace.management.doorbell.status')"><option value="">{{ t('marketplace.management.allStatuses') }}</option><option value="enabled">{{ t('marketplace.management.doorbell.enabled') }}</option><option value="disabled">{{ t('marketplace.management.doorbell.disabled') }}</option></select><button class="management-list-button" type="button" :disabled="busy" @click="reload">{{ t('marketplace.management.doorbell.refresh') }}</button></div>
      <div v-if="busy && !devices.length" class="management-list-loading">{{ t('marketplace.management.doorbell.loading') }}</div><div v-else-if="!rows.length" class="management-list-empty">{{ t('marketplace.management.doorbell.empty') }}</div>
      <div v-else class="management-table-wrap"><table class="management-table"><thead><tr><th>{{ t('marketplace.management.doorbell.name') }}</th><th>{{ t('marketplace.management.doorbell.building') }}</th><th>{{ t('marketplace.management.doorbell.status') }}</th><th>{{ t('marketplace.management.doorbell.mode') }}</th><th class="management-table-actions">{{ t('marketplace.management.doorbell.actions') }}</th></tr></thead><tbody><tr v-for="item in rows" :key="item.id"><td><strong>{{ item.name }}</strong><small>{{ item.id }}</small></td><td>{{ buildingLabel(item.building_id) }}<small>{{ item.building_id }}</small></td><td><span class="management-status-pill">{{ !item.enabled ? t('marketplace.management.doorbell.disabled') : item.online ? t('marketplace.management.doorbell.online') : t('marketplace.management.doorbell.offline') }}</span></td><td>{{ item.work_mode === 0 ? t('marketplace.management.doorbell.alwaysOn') : t('marketplace.management.doorbell.onDemand') }}</td><td class="management-table-actions"><div class="management-action-group"><button class="management-list-action" type="button" :disabled="busy" @click="showSecret(item)">{{ t('marketplace.management.doorbell.showSecret') }}</button><button class="management-list-action" type="button" :disabled="busy" @click="edit(item)">{{ t('marketplace.management.doorbell.edit') }}</button><button class="management-list-action" type="button" :disabled="busy" @click="toggle(item)">{{ item.enabled ? t('marketplace.management.doorbell.disableAction') : t('marketplace.management.doorbell.enableAction') }}</button></div></td></tr></tbody></table></div>
      <ManagementPagination :page="page" :page-size="pageSize" :total="filtered.length" :has-previous="page > 1" :has-next="page * pageSize < filtered.length" :loading="busy" :t="t" @previous="page--" @next="page++" />
    </article>
    <form v-if="showForm" class="doorbell-form" @submit.prevent="save"><h2>{{ t(editing ? 'marketplace.management.doorbell.editDevice' : 'marketplace.management.doorbell.add') }}</h2><div class="fields"><label>{{ t('marketplace.management.doorbell.id') }}<input v-model="form.id" :disabled="!!editing" maxlength="128" required></label><label>{{ t('marketplace.management.doorbell.name') }}<input v-model="form.name" maxlength="128" required></label><label>{{ t('marketplace.management.doorbell.building') }}<select v-model="form.building_id" required><option value="" disabled>{{ t('marketplace.management.doorbell.chooseBuilding') }}</option><option v-if="form.building_id === 'UNASSIGNED'" value="UNASSIGNED" disabled>{{ t('marketplace.management.doorbell.unassigned') }}</option><option v-if="form.building_id && form.building_id !== 'UNASSIGNED' && !buildings.some(b => buildingID(b) === form.building_id)" :value="form.building_id">{{ form.building_id }}</option><option v-for="building in buildings" :key="buildingID(building)" :value="buildingID(building)">{{ buildingName(building) }}（{{ buildingID(building) }}）</option></select></label><label v-if="editing">{{ t('marketplace.management.doorbell.mode') }}<select v-model.number="form.work_mode"><option :value="0">{{ t('marketplace.management.doorbell.alwaysOn') }}</option><option :value="1">{{ t('marketplace.management.doorbell.onDemand') }}</option></select></label><label v-if="editing">{{ t('marketplace.management.doorbell.duration') }}<input v-model.number="form.ring_duration" type="number" min="5" max="120" required></label></div><p v-if="editing">{{ t('marketplace.management.doorbell.configHint') }}</p><div class="actions"><button class="management-list-button" :disabled="busy || form.building_id === 'UNASSIGNED'" type="submit">{{ t('marketplace.management.doorbell.save') }}</button><button class="management-list-action" type="button" @click="clear">{{ t('marketplace.management.doorbell.cancel') }}</button></div></form>
  </section>
</template>
<style scoped>
.doorbell-form { display:grid; gap:14px; padding:20px; border:1px solid rgb(var(--color-border)); border-radius:8px; background:rgb(var(--color-surface-raised)); } .doorbell-form h2,.doorbell-form p { margin:0; } .fields { display:grid; grid-template-columns:repeat(2,minmax(0,1fr)); gap:12px; } label { display:grid; gap:6px; } .management-list-search { display:flex; } .doorbell-form input,.doorbell-form select { width:100%; min-width:0; padding:10px; border:1px solid rgb(var(--color-border)); border-radius:7px; background:rgb(var(--color-surface)); color:rgb(var(--color-text)); } .actions { display:flex; gap:8px; } .doorbell-error { color:#af3030; } @media(max-width:650px){.fields{grid-template-columns:1fr}}
</style>
