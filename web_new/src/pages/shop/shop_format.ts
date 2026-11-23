// Display formatting and localized shop request feedback.
import { isAxiosError } from 'axios';

export function shopMoney(cents: number, locale: string): string {
  return new Intl.NumberFormat(locale, { style: 'currency', currency: 'HKD', currencyDisplay: 'code' }).format(cents / 100);
}

export function shopName(item: { name_zh: string; name_en: string }, locale: string): string {
  return locale === 'en' ? item.name_en : item.name_zh;
}

export function shopErrorKey(error: unknown): string {
  const data = isAxiosError<{ code?: string; message?: string }>(error) ? error.response?.data : undefined;
  if (data?.code === 'SHOP_CONFLICT') {
    switch (data.message) {
      case 'sku already exists': return 'shop.duplicateSku';
      case 'product has changed': return 'shop.productChanged';
      case 'product stock is insufficient': return 'shop.stockChanged';
      case 'product price has changed': return 'shop.priceChanged';
      default: return 'shop.orderChanged';
    }
  }
  switch (data?.code) {
    case 'RESOURCE_NOT_FOUND': return 'shop.notFound';
    case 'VALIDATION_ERROR': return 'shop.invalidInput';
    case 'AUTH_FORBIDDEN': return 'shop.accessDenied';
    case 'IDEMPOTENCY_CONFLICT': return 'shop.orderChanged';
    case 'RATE_LIMITED': return 'shop.rateLimited';
    default: return 'shop.requestFailed';
  }
}
