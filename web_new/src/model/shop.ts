// Shop API models for the catalogue, checkout and fulfilment.
export const SHOP_PAGE_SIZE = 24;
export const SHOP_PAYMENT_CHANNELS = ['WX_H5', 'WX_QR', 'ALI_H5', 'ALI_QR', 'YSF_QR'] as const;

export type ShopPaymentChannel = typeof SHOP_PAYMENT_CHANNELS[number];

export interface ShopCategory {
  category_zh: string;
  category_en: string;
}

export interface ShopCategoryInput {
  name_zh: string;
  name_en: string;
  parent_id?: string;
  sort_order: number;
  smartclub_category_id?: string;
}

export interface ShopCategoryNode extends ShopCategoryInput {
  id: string;
}

export interface ShopVariantInput {
  id?: string;
  sku: string;
  name_zh: string;
  name_en: string;
  barcode?: string;
  price_cents: number;
  compare_at_price_cents: number;
  stock: number;
  active: boolean;
  smartclub_variant_id?: string;
}

export interface ShopVariant extends ShopVariantInput {
  id: string;
}

export interface ShopProductDetails {
  brand: string;
  model_number: string;
  compare_at_price_cents: number;
  warranty_zh: string;
  warranty_en: string;
  gallery_urls: string[] | null;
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
  details?: ShopProductDetails;
  smartclub_product_id?: string;
  category_ids?: string[];
  variants?: ShopVariantInput[];
}

export interface ShopProduct extends ShopProductInput {
  id: string;
  categories?: ShopCategoryNode[];
  variants?: ShopVariant[];
  has_variants?: boolean;
  view_count?: number;
  sold_count?: number;
}

export interface ShopPage<T> {
  items: T[];
  total: number;
}

export interface ShopCatalogue extends ShopPage<ShopProduct> {
  categories: ShopCategory[];
  category_tree?: ShopCategoryNode[];
  brands?: string[];
}

export type ShopCatalogueSort = 'newest' | 'price_asc' | 'price_desc' | 'sold_desc';

export interface ShopLoyaltySettings {
  points_per_hkd: number;
  reward_per_hkd: number;
}

export interface ShopLoyalty extends ShopLoyaltySettings {
  balance: number;
}

export interface ShopCheckoutItem {
  product_id: string;
  variant_id?: string;
  quantity: number;
  unit_price_cents: number;
}

export interface ShopDelivery {
  recipient: string;
  phone: string;
  address: string;
}

export type ShopFulfilment = 'delivery' | 'store_pickup' | 'sf_pickup';

export interface ShopFulfilmentSettings {
  delivery_fee_cents: number;
  free_shipping_min_cents: number;
  store_pickup_name: string;
  store_pickup_address: string;
  sf_pickup_available: boolean;
}

export interface ShopSFPickupPoint {
  code: string;
  type: 'station' | 'locker';
  name_zh: string;
  name_en: string;
  district: string;
  district_en?: string;
  region?: 'hong_kong_island' | 'kowloon' | 'new_territories';
  access?: 'residents' | 'restricted';
  address_zh: string;
  address_en: string;
  latitude: number;
  longitude: number;
}

export interface ShopCheckout extends ShopDelivery {
  request_key: string;
  items: ShopCheckoutItem[];
  payment_channel?: ShopPaymentChannel;
  fulfilment?: ShopFulfilment;
  pickup_code?: string;
  shipping_fee_cents?: number;
  points_used?: number;
  points_discount_cents?: number;
  reward_points?: number;
}

export type ShopOrderStatus = 'placed' | 'shipped' | 'delivered' | 'cancelled' | 'ready_for_pickup' | 'collected';

export interface ShopPayment {
  channel: ShopPaymentChannel;
  status: 'pending' | 'paid' | 'failed' | 'closed' | 'refunded';
  started?: boolean;
  pay_data_type?: string;
  pay_data?: string;
}

export interface ShopRefund {
  amount_cents: number;
  status: 'pending' | 'succeeded' | 'failed' | 'closed';
  created_at: string;
  completed_at?: string;
  note?: string;
}

export interface ShopOrderItem {
  sku: string;
  name_zh: string;
  name_en: string;
  variant_name_zh?: string;
  variant_name_en?: string;
  unit_price_cents: number;
  quantity: number;
}

export interface ShopOrder extends ShopDelivery {
  id: string;
  status: ShopOrderStatus;
  payment_method: 'cash_on_delivery' | 'easylink' | 'ajo_points';
  payment?: ShopPayment;
  payment_merchant_ref?: string;
  refunds?: ShopRefund[];
  total_cents: number;
  points_used?: number;
  points_discount_cents?: number;
  reward_points?: number;
  reward_granted_at?: string;
  fulfilment?: ShopFulfilment;
  shipping_fee_cents?: number;
  pickup_code?: string;
  pickup_name?: string;
  pickup_name_en?: string;
  tracking: string;
  paid_at?: string;
  created_at: string;
  items: ShopOrderItem[];
}
