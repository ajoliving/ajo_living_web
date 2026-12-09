<!-- 住戶門鈴列表、配對與授權後的視像對講。 -->
<script setup lang="ts">
import { ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { doorbellViewer, listDoorbells, type DoorbellDevice } from '@/httpapis/doorbell';

const props = defineProps<{ buildingID: string }>();
const { t } = useI18n();
const devices = ref<DoorbellDevice[]>([]);
const loading = ref(false);
const error = ref('');
const viewerURL = ref('');
const selectedName = ref('');
let revision = 0;

async function refresh() {
  const current = ++revision;
  viewerURL.value = '';
  devices.value = [];
  error.value = '';
  if (!props.buildingID) return;
  loading.value = true;
  try {
    const result = await listDoorbells(props.buildingID);
    if (current === revision) devices.value = result;
  } catch {
    if (current === revision) error.value = t('building.doorbell.loadError');
  } finally {
    if (current === revision) loading.value = false;
  }
}

async function open(device: DoorbellDevice) {
  loading.value = true;
  error.value = '';
  viewerURL.value = '';
  const building = props.buildingID;
  try {
    const url = await doorbellViewer(building, device.id);
    if (props.buildingID === building) { viewerURL.value = url; selectedName.value = device.name; }
  } catch { error.value = t('building.doorbell.openError'); }
  finally { loading.value = false; }
}
watch(() => props.buildingID, refresh, { immediate: true });
</script>

<template>
  <section class="doorbell-panel">
    <header><div><h2>{{ t('building.doorbell.title') }}</h2><p>{{ t('building.doorbell.description') }}</p></div><button type="button" :disabled="loading" @click="refresh">{{ t('building.doorbell.refresh') }}</button></header>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-if="loading" role="status">{{ t('building.doorbell.loading') }}</p>
    <p v-else-if="!devices.length" class="empty">{{ t('building.doorbell.empty') }}</p>
    <ul v-else class="devices">
      <li v-for="device in devices" :key="device.id">
        <div><strong>{{ device.name }}</strong><small>{{ device.online ? t('building.doorbell.online') : t('building.doorbell.offline') }}</small></div>
        <button type="button" :disabled="!device.online || loading" @click="open(device)">{{ t('building.doorbell.view') }}</button>
      </li>
    </ul>
    <div v-if="viewerURL" class="viewer">
      <div class="viewer-header"><strong>{{ selectedName }}</strong><button type="button" @click="viewerURL = ''">{{ t('building.doorbell.close') }}</button></div>
      <iframe :src="viewerURL" :title="`${selectedName} ${t('building.doorbell.frame')}`" allow="microphone; autoplay" referrerpolicy="no-referrer" />
    </div>
  </section>
</template>

<style scoped>
.doorbell-panel { display:grid; gap:18px; padding:24px; border:1px solid #d8e0e4; border-radius:16px; background:white; color:#213137; }
header,.viewer-header,.devices li { display:flex; align-items:center; justify-content:space-between; gap:12px; }
h2,h3,p { margin:0; } h2 { font-size:20px; } h3 { font-size:16px; } header p,small,.empty { color:#667981; font-size:14px; }
button { padding:9px 14px; border:1px solid #b7c9c8; border-radius:8px; background:#f1f7f5; color:#225d51; cursor:pointer; }
button:disabled { opacity:.5; cursor:not-allowed; } button:focus-visible,input:focus-visible { outline:3px solid #5a9e8c; outline-offset:2px; }
.error { color:#a32b32; } .devices { padding:0; margin:0; list-style:none; } .devices li { padding:14px 0; border-bottom:1px solid #e7eeee; }
.devices li div { display:grid; gap:4px; } .viewer { display:grid; gap:8px; } iframe { width:100%; min-height:420px; border:0; border-radius:12px; background:#111; }
.binding { display:grid; grid-template-columns:1fr 1fr auto; align-items:end; gap:12px; padding-top:12px; border-top:1px solid #e7eeee; }.binding h3 { grid-column:1 / -1; }
label { display:grid; gap:6px; font-size:14px; } input { min-width:0; padding:10px; border:1px solid #becdcc; border-radius:8px; }
@media(max-width:650px) { .doorbell-panel { padding:16px; } .binding { grid-template-columns:1fr; } iframe { min-height:340px; } }
</style>
