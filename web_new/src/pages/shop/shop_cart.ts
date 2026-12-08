// Browser cart state stores product identifiers and quantities only.
import { defineStore } from 'pinia';
import { computed, ref, watch } from 'vue';

interface CartLine {
  id: string;
  variantID?: string;
  quantity: number;
}

export function shopCartKey(id: string, variantID?: string): string {
  return variantID ? `${id}/${variantID}` : id;
}

const STORAGE_KEY = 'ajo.shop.cart.v1';
const ID_PATTERN = /^[0-9A-HJKMNP-TV-Z]{26}$/;
const MAX_LINES = 24;

export function readShopPurchaseLine(id: unknown, variantID: unknown, quantity: unknown): CartLine | undefined {
  if (typeof id !== 'string' || !ID_PATTERN.test(id) ||
    (variantID !== undefined && (typeof variantID !== 'string' || !ID_PATTERN.test(variantID))) ||
    typeof quantity !== 'string' || !/^[1-9][0-9]?$/.test(quantity)) return undefined;
  return { id, variantID, quantity: Number(quantity) };
}

function readCart(): CartLine[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? '[]');
    if (!Array.isArray(value)) return [];
    const seen = new Set<string>();
    return value.filter((line): line is CartLine => {
      if (!line || typeof line.id !== 'string' || !ID_PATTERN.test(line.id)
        || (line.variantID !== undefined && (typeof line.variantID !== 'string' || !ID_PATTERN.test(line.variantID)))
        || !Number.isInteger(line.quantity) || line.quantity < 1 || line.quantity > 99) return false;
      const key = shopCartKey(line.id, line.variantID);
      if (seen.has(key)) return false;
      seen.add(key);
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

  function add(id: string, stock: number, variantID?: string, quantity = 1): boolean {
    const line = lines.value.find((entry) => entry.id === id && entry.variantID === variantID);
    if (!Number.isInteger(quantity) || quantity < 1 || (line?.quantity ?? 0) + quantity > Math.min(stock, 99)) return false;
    if (line) {
      line.quantity += quantity;
      return true;
    }
    if (lines.value.length >= MAX_LINES) return false;
    lines.value.push({ id, variantID, quantity });
    return true;
  }

  function setQuantity(id: string, quantity: number, stock: number, variantID?: string) {
    const line = lines.value.find((entry) => entry.id === id && entry.variantID === variantID);
    if (line && Number.isInteger(quantity) && quantity >= 1 && quantity <= Math.min(stock, 99)) {
      line.quantity = quantity;
    }
  }

  function remove(id: string, variantID?: string) {
    lines.value = lines.value.filter((entry) => entry.id !== id || entry.variantID !== variantID);
  }

  return { lines, count, add, setQuantity, remove };
});
