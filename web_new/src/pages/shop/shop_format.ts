// Display formatting and localized shop request feedback.
import { isAxiosError } from 'axios';
import type { ShopCategoryNode, ShopOrder } from '@/model/shop';

export function shopMoney(cents: number, locale: string): string {
  return new Intl.NumberFormat(locale, { style: 'currency', currency: 'HKD', currencyDisplay: 'code' }).format(cents / 100);
}

export function shopName(item: { name_zh?: string; name_en?: string }, locale: string): string {
  return (locale === 'en' ? item.name_en || item.name_zh : item.name_zh || item.name_en) || '';
}

export function shopRefundStatus(order: ShopOrder) {
  const refunds = order.refunds ?? [];
  return refunds[refunds.length - 1]?.status;
}

export function shopCategoryOptions(categories: ShopCategoryNode[], locale: string) {
  const children = new Map<string, ShopCategoryNode[]>();
  for (const category of categories) {
    const parent = category.parent_id ?? '';
    const siblings = children.get(parent) ?? [];
    siblings.push(category);
    children.set(parent, siblings);
  }
  const result: Array<{ category: ShopCategoryNode; label: string; rootID: string; branchLabel: string }> = [];
  const seen = new Set<string>();
  function append(parent: string, ancestors: string[], rootID: string) {
    for (const category of children.get(parent) ?? []) {
      if (seen.has(category.id)) continue;
      seen.add(category.id);
      const names = [...ancestors, shopName(category, locale)];
      const root = rootID || category.id;
      result.push({ category, label: names.join(' › '), rootID: root, branchLabel: names.slice(1).join(' › ') });
      append(category.id, names, root);
    }
  }
  append('', [], '');
  return result;
}

export function shopErrorKey(error: unknown): string {
  const data = isAxiosError<{ code?: string; message?: string }>(error) ? error.response?.data : undefined;
  if (data?.code === 'SHOP_CONFLICT') {
    switch (data.message) {
      case 'sku already exists': return 'shop.duplicateSku';
      case 'smartclub product id is already assigned': return 'shop.duplicateSmartClubProductID';
      case 'smartclub category id is already assigned':
      case 'smartclub variant id is already assigned': return 'shop.duplicateSourceID';
      case 'category parent creates a cycle': return 'shop.invalidCategoryParent';
      case 'product has unfulfilled orders': return 'shop.variantsOpenOrders';
      case 'product option is required': return 'shop.optionUnavailable';
      case 'shop order cannot be refunded': return 'shop.refundUnavailable';
      case 'shop order refund is pending': return 'shop.refundStates.pending';
      case 'shipping fee has changed': return 'shop.shippingChanged';
      case 'shop points amount has changed': return 'shop.pointsChanged';
      case 'shop pickup is unavailable': return 'shop.pickupUnavailable';
      case 'sf pickup point is unavailable': return 'shop.sfPointsUnavailable';
      case 'product has changed': return 'shop.productChanged';
      case 'product stock is insufficient': return 'shop.stockChanged';
      case 'product price has changed': return 'shop.priceChanged';
      default: return 'shop.orderChanged';
    }
  }
  switch (data?.code) {
    case 'RESOURCE_NOT_FOUND': return 'shop.notFound';
    case 'POINTS_INSUFFICIENT': return 'shop.insufficientPoints';
    case 'VALIDATION_ERROR': return 'shop.invalidInput';
    case 'AUTH_FORBIDDEN': return 'shop.accessDenied';
    case 'IDEMPOTENCY_CONFLICT': return 'shop.orderChanged';
    case 'RATE_LIMITED': return 'shop.rateLimited';
    default: return 'shop.requestFailed';
  }
}
