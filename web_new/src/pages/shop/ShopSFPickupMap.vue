<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { fetchShopSFPickupPoints } from '@/httpapis/shop';
import type { ShopSFPickupPoint } from '@/model/shop';
import { haversineDistanceKm } from '@/utils/geolocation';
import { shopName } from './shop_format';

const props = defineProps<{ modelValue: string; disabled?: boolean }>();
const emit = defineEmits<{ 'update:modelValue': [code: string] }>();
const { locale, t } = useI18n();
const points = ref<ShopSFPickupPoint[]>([]);
const status = ref<'loading' | 'ready' | 'error'>('loading');
const locationStatus = ref<'idle' | 'locating' | 'unavailable' | 'automatic'>('idle');
let locationRequested = false;
const search = ref('');
const type = ref('');
const region = ref('');
const district = ref('');
const regions = ['hong_kong_island', 'kowloon', 'new_territories'] as const;
const listPageSize = 80;
const listSize = ref(listPageSize);
const listID = useId();
const expanded = ref(false);
const activeIndex = ref(-1);
const zoom = ref(11);
const center = ref({ latitude: 22.34, longitude: 114.16 });
const tileSize = 256;
let drag: { x: number; y: number; worldX: number; worldY: number } | undefined;

async function load() {
  status.value = 'loading';
  try {
    points.value = await fetchShopSFPickupPoints();
    status.value = 'ready';
  } catch {
    status.value = 'error';
  }
}
void load();

function project(latitude: number, longitude: number) {
  const size = tileSize * 2 ** zoom.value;
  const sin = Math.sin(latitude * Math.PI / 180);
  return {
    x: (longitude + 180) / 360 * size,
    y: (0.5 - Math.log((1 + sin) / (1 - sin)) / (4 * Math.PI)) * size,
  };
}

const world = computed(() => project(center.value.latitude, center.value.longitude));
const selected = computed(() => points.value.find((p) => p.code === props.modelValue));
const districts = computed(() => {
  const names = new Map<string, string>();
  for (const point of points.value) {
    if (region.value && point.region !== region.value) continue;
    const name = locale.value === 'en' ? point.district_en || names.get(point.district) || point.district : point.district;
    names.set(point.district, name);
  }
  return [...names].sort((a, b) => a[1].localeCompare(b[1], locale.value));
});
const matching = computed(() => {
  const keyword = search.value.trim().toLocaleLowerCase();
  return points.value.filter((point) => (!type.value || point.type === type.value) &&
    (!region.value || point.region === region.value) && (!district.value || point.district === district.value) && (
    !keyword || [point.code, point.district, point.district_en, point.name_zh, point.name_en, point.address_zh, point.address_en]
      .some((text) => text?.toLocaleLowerCase().includes(keyword))
  ));
});
const visibleList = computed(() => matching.value.slice(0, listSize.value));
const nearbyPins = computed(() => matching.value.map((point) => {
  const p = project(point.latitude, point.longitude);
  return { point, x: p.x - world.value.x, y: p.y - world.value.y };
}).filter((pin) => Math.abs(pin.x) < 270 && Math.abs(pin.y) < 150).slice(0, 140));

const tiles = computed(() => {
  const tiles = [];
  const current = world.value;
  for (let row = -1; row <= 1; row += 1) {
    for (let column = -1; column <= 1; column += 1) {
      const x = Math.floor(current.x / tileSize) + column;
      const y = Math.floor(current.y / tileSize) + row;
      tiles.push({
        url: `https://tile.openstreetmap.org/${zoom.value}/${x}/${y}.png`,
        x: x * tileSize - current.x,
        y: y * tileSize - current.y,
      });
    }
  }
  return tiles;
});

watch([search, type, region, district], () => {
  listSize.value = listPageSize;
  activeIndex.value = -1;
  const first = matching.value[0];
  if (first && (search.value.trim() || type.value || region.value || district.value)) {
    center.value = first;
    zoom.value = search.value.trim() ? 14 : 12;
  }
});

function pointLabel(point: ShopSFPickupPoint) {
  const name = `${shopName(point, locale.value)} · ${point.code}`;
  return point.access ? `${name} · ${t(`shop.pickupAccess.${point.access}`)}` : name;
}

function select(point?: ShopSFPickupPoint, automatic = false) {
  if (!point || props.disabled) return;
  locationStatus.value = automatic ? 'automatic' : 'idle';
  center.value = point;
  zoom.value = Math.max(zoom.value, 14);
  expanded.value = false;
  emit('update:modelValue', point.code);
}

watch([status, () => props.modelValue, () => props.disabled], ([state, currentCode, disabled], _, onCleanup) => {
  if (state !== 'ready' || currentCode || disabled || locationRequested || !points.value.length) return;
  locationRequested = true;
  if (!navigator.geolocation) {
    locationStatus.value = 'unavailable';
    return;
  }

  locationStatus.value = 'locating';
  onCleanup(() => {
    if (locationStatus.value === 'locating') locationStatus.value = 'idle';
  });
  navigator.geolocation.getCurrentPosition(({ coords }) => {
    if (locationStatus.value !== 'locating' || props.modelValue || props.disabled) return;
    let nearest: ShopSFPickupPoint | undefined;
    let shortest = Infinity;
    for (const point of matching.value) {
      const distance = haversineDistanceKm(coords.latitude, coords.longitude, point.latitude, point.longitude);
      if (distance < shortest) {
        shortest = distance;
        nearest = point;
      }
    }
    if (nearest) select(nearest, true);
    else locationStatus.value = 'idle';
  }, () => {
    if (locationStatus.value === 'locating') locationStatus.value = 'unavailable';
  }, { enableHighAccuracy: true, timeout: 8000, maximumAge: 60_000 });
});

function handlePickerKey(event: KeyboardEvent) {
  if (event.key === 'Escape' && expanded.value) {
    event.preventDefault();
    expanded.value = false;
    return;
  }
  if (event.key === 'Enter' && expanded.value) {
    event.preventDefault();
    select(visibleList.value[activeIndex.value]);
    return;
  }
  if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
  event.preventDefault();
  expanded.value = true;
  const next = activeIndex.value + (event.key === 'ArrowDown' ? 1 : -1);
  activeIndex.value = Math.min(visibleList.value.length - 1, Math.max(next, 0));
  const active = visibleList.value[activeIndex.value];
  if (active) requestAnimationFrame(() => document.getElementById(`${listID}-${active.code}`)?.scrollIntoView?.({ block: 'nearest' }));
}

function closePicker(event: FocusEvent) {
  if (!(event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null)) expanded.value = false;
}

function setWorld(x: number, y: number) {
  const size = tileSize * 2 ** zoom.value;
  const latitude = Math.atan(Math.sinh(Math.PI * (1 - 2 * y / size))) * 180 / Math.PI;
  center.value = {
    latitude: Math.max(22.12, Math.min(22.58, latitude)),
    longitude: Math.max(113.82, Math.min(114.52, x / size * 360 - 180)),
  };
}

function startDrag(event: PointerEvent) {
  if ((event.target as HTMLElement).closest('button,a') || event.button !== 0) return;
  drag = { x: event.clientX, y: event.clientY, worldX: world.value.x, worldY: world.value.y };
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
}

function moveDrag(event: PointerEvent) {
  if (drag) setWorld(drag.worldX + drag.x - event.clientX, drag.worldY + drag.y - event.clientY);
}
</script>

<template>
  <div class="shop-pickup">
    <p v-if="status === 'loading'" role="status">{{ t('shop.loading') }}</p>
    <div v-else-if="status === 'error'" role="alert" class="shop-message">
      {{ t('shop.sfPointsUnavailable') }}
      <button type="button" class="shop-secondary" @click="load">{{ t('shop.retry') }}</button>
    </div>
    <template v-else>
      <label>{{ t('shop.pickupType') }}
        <select v-model="type" :disabled="disabled">
          <option value="">{{ t('shop.allPickupTypes') }}</option>
          <option value="station">{{ t('shop.sfStation') }}</option>
          <option value="locker">{{ t('shop.sfLocker') }}</option>
        </select>
      </label>
      <div class="shop-pickup-areas">
        <label>{{ t('shop.pickupRegion') }}
          <select v-model="region" :disabled="disabled" @change="district = ''">
            <option value="">{{ t('shop.allPickupRegions') }}</option>
            <option v-for="area in regions" :key="area" :value="area">{{ t(`shop.pickupRegions.${area}`) }}</option>
          </select>
        </label>
        <label>{{ t('shop.pickupDistrict') }}
          <select v-model="district" :disabled="disabled">
            <option value="">{{ t('shop.allPickupDistricts') }}</option>
            <option v-for="[code, name] in districts" :key="code" :value="code">{{ name }}</option>
          </select>
        </label>
      </div>
      <div class="shop-pickup-picker" @focusout="closePicker">
        <label :for="`${listID}-search`">{{ t('shop.searchPickup') }}</label>
        <input :id="`${listID}-search`" v-model="search" role="combobox" type="search" autocomplete="off" maxlength="80"
          aria-autocomplete="list" :aria-expanded="expanded" :aria-controls="listID"
          :aria-activedescendant="expanded && visibleList[activeIndex] ? `${listID}-${visibleList[activeIndex]?.code}` : undefined"
          :placeholder="t('shop.pickupSearchHint')" :disabled="disabled" @focus="expanded = true" @click="expanded = true"
          @input="expanded = true" @keydown="handlePickerKey">
        <div v-show="expanded" class="shop-pickup-results">
          <ul :id="listID" role="listbox" :aria-label="t('shop.pickupList')">
            <li v-for="(point, index) in visibleList" :id="`${listID}-${point.code}`" :key="point.code" role="option"
              :aria-selected="modelValue === point.code" :class="{ 'is-active': activeIndex === index }"
              @mousedown.prevent @click="select(point)">
              {{ pointLabel(point) }}
            </li>
          </ul>
          <p v-if="!matching.length" class="shop-muted" role="status">{{ t('shop.noPickupPoints') }}</p>
          <button v-else-if="visibleList.length < matching.length" class="shop-secondary" type="button" :disabled="disabled" @click="listSize += listPageSize">
            {{ t('shop.showMorePickupPoints', { shown: visibleList.length, total: matching.length }) }}
          </button>
        </div>
      </div>
      <p v-if="locationStatus === 'locating'" class="shop-muted" role="status">{{ t('shop.locatingPickup') }}</p>
      <p v-else-if="locationStatus === 'unavailable' && !selected" class="shop-muted" role="status">{{ t('shop.pickupLocationUnavailable') }}</p>
      <div v-if="selected" class="shop-picked-point" aria-live="polite">
        <p v-if="locationStatus === 'automatic'" class="shop-muted">{{ t('shop.nearestPickupSelected') }}</p>
        <strong>{{ shopName(selected, locale) }} · {{ selected.code }}</strong>
        <p>{{ shopName({ name_zh: selected.address_zh, name_en: selected.address_en }, locale) }}</p>
        <p v-if="selected.access" class="shop-pickup-access">
          <strong>{{ t(`shop.pickupAccess.${selected.access}`) }}</strong> {{ t('shop.pickupAccessHint') }}
        </p>
      </div>
      <div v-if="points.length" class="shop-pickup-map" role="group" :aria-label="t('shop.pickupMap')"
        @pointerdown="startDrag" @pointermove="moveDrag" @pointerup="drag = undefined" @pointercancel="drag = undefined">
        <div class="shop-map-layer">
          <img v-for="tile in tiles" :key="tile.url" draggable="false" alt="" decoding="async"
            referrerpolicy="strict-origin-when-cross-origin" :src="tile.url" :style="{ left: `${tile.x}px`, top: `${tile.y}px` }">
          <button v-for="pin in nearbyPins" :key="pin.point.code" class="shop-map-pin" :class="pin.point.type" type="button"
            :aria-label="`${shopName(pin.point, locale)} (${pin.point.code})`" :aria-pressed="modelValue === pin.point.code"
            :disabled="disabled" :style="{ left: `${pin.x}px`, top: `${pin.y}px` }" @click="select(pin.point)"></button>
        </div>
        <div class="shop-map-zoom">
          <button type="button" class="shop-secondary" :aria-label="t('shop.zoomIn')" :disabled="zoom >= 18" @click="zoom += 1">+</button>
          <button type="button" class="shop-secondary" :aria-label="t('shop.zoomOut')" :disabled="zoom <= 10" @click="zoom -= 1">−</button>
        </div>
        <a class="shop-map-credit" href="https://www.openstreetmap.org/copyright" target="_blank" rel="noopener">© OpenStreetMap</a>
      </div>
    </template>
  </div>
</template>
