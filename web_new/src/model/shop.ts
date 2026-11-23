// Shop API models for the catalogue, checkout and fulfilment.
export const SHOP_PAGE_SIZE = 24;

export interface ShopCategory {
  category_zh: string;
  category_en: string;
}

export interface ShopProductInput extends ShopCategory {
  sku: string;
  name_zh: string;
  name_en: string;
  description_zh: string;
  description_en: string;
  image_url: string;
  price_cents: number;
  stock: number;
  published: boolean;
  revision: number;
}

export interface ShopProduct extends ShopProductInput {
  id: string;
}

export interface ShopPage<T> {
  items: T[];
  total: number;
}

export interface ShopCatalogue extends ShopPage<ShopProduct> {
  categories: ShopCategory[];
}

export interface ShopCheckoutItem {
  product_id: string;
  quantity: number;
  unit_price_cents: number;
}

export interface ShopDelivery {
  recipient: string;
  phone: string;
  address: string;
}

export interface ShopCheckout extends ShopDelivery {
  request_key: string;
  items: ShopCheckoutItem[];
}

export type ShopOrderStatus = 'placed' | 'shipped' | 'delivered' | 'cancelled';

export interface ShopOrderItem {
  sku: string;
  name_zh: string;
  name_en: string;
  unit_price_cents: number;
  quantity: number;
}

export interface ShopOrder extends ShopDelivery {
  id: string;
  status: ShopOrderStatus;
  payment_method: 'cash_on_delivery';
  total_cents: number;
  tracking: string;
  paid_at?: string;
  created_at: string;
  items: ShopOrderItem[];
}
