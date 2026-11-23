// Browser cart state stores product identifiers and quantities only.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';

interface CartLine {
  id: string;
  quantity: number;
}

const STORAGE_KEY = 'ajo.shop.cart.v1';
const ID_PATTERN = /^[0-9A-HJKMNP-TV-Z]{26}$/;
const MAX_LINES = 24;

function readCart(): CartLine[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '[]');
    if (!Array.isArray(value)) return [];
    const seen = new Set<string>();
    return value.filter((line): line is CartLine => {
      if (!line || typeof line.id !== 'string' || !ID_PATTERN.test(line.id) || seen.has(line.id)
        || !Number.isInteger(line.quantity) || line.quantity < 1 || line.quantity > 99) return false;
      seen.add(line.id);
      return true;
    }).slice(0, MAX_LINES);
  } catch {
    return [];
  }
}

export const useShopCart = defineStore('shop-cart', () => {
  const lines = ref<CartLine[]>(readCart());
  const count = computed(() => lines.value.reduce((sum, line) => sum + line.quantity, 0));

  watch(lines, (value) => {
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(value));
    } catch {
      // Keep the current tab usable when storage is unavailable.
    }
  }, { deep: true, flush: 'sync' });

  function add(id: string, stock: number): boolean {
    const line = lines.value.find((entry) => entry.id === id);
    if (line) {
      if (line.quantity >= Math.min(stock, 99)) return false;
      line.quantity += 1;
      return true;
    }
    if (stock < 1 || lines.value.length >= MAX_LINES) return false;
    lines.value.push({ id, quantity: 1 });
    return true;
  }

  function setQuantity(id: string, quantity: number, stock: number) {
    const line = lines.value.find((entry) => entry.id === id);
    if (line && Number.isInteger(quantity) && quantity >= 1 && quantity <= Math.min(stock, 99)) {
      line.quantity = quantity;
    }
  }

  function remove(id: string) {
    lines.value = lines.value.filter((entry) => entry.id !== id);
  }

  return { lines, count, add, setQuantity, remove };
});
