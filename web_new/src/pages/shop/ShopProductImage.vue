<script setup lang="ts">
import { ref, watch } from 'vue';
import AppIcon from '@/shared/components/base/AppIcon.vue';

const props = defineProps<{ src: string; alt: string; lazy?: boolean }>();
const failed = ref(false);
watch(() => props.src, () => { failed.value = false; });
</script>

<template>
  <div class="shop-product-image">
    <img v-if="src && !failed" :src="src" :alt="alt" :loading="lazy ? 'lazy' : 'eager'" referrerpolicy="no-referrer" @error="failed = true">
    <AppIcon v-else name="tag" :size="32" aria-hidden="true" />
  </div>
</template>
