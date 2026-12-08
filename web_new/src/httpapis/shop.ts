// Shop requests use the shared AJO session and response envelope.
import httpClient from '@/httpapis';
import type { ApiResponse } from '@/model/api';
import type {
  ShopCatalogue, ShopCatalogueSort, ShopCategoryInput, ShopCategoryNode, ShopCheckout, ShopFulfilmentSettings, ShopOrder, ShopOrderStatus,
  ShopLoyalty, ShopLoyaltySettings, ShopPage, ShopProduct, ShopProductInput, ShopSFPickupPoint,
} from '@/model/shop';

export const fetchShopProducts = (params: {
  page: number;
  q?: string;
  category?: string;
  category_id?: string;
  brand?: string;
  min_price_cents?: number;
  max_price_cents?: number;
  in_stock?: boolean;
  sort?: ShopCatalogueSort;
}, staff = false) =>
  httpClient.get<ApiResponse<ShopCatalogue>>(staff ? '/staff/shop/products' : '/shop/products', { params })
    .then(({ data }) => data.data);

export const fetchShopProduct = (id: string) =>
  httpClient.get<ApiResponse<ShopProduct>>(`/shop/products/${encodeURIComponent(id)}`).then(({ data }) => data.data);

export const recordShopProductView = (id: string) => httpClient.post(`/shop/products/${encodeURIComponent(id)}/view`);

export const fetchShopLoyalty = () =>
  httpClient.get<ApiResponse<ShopLoyalty>>('/me/shop/loyalty').then(({ data }) => data.data);

export const fetchShopLoyaltySettings = () =>
  httpClient.get<ApiResponse<ShopLoyaltySettings>>('/staff/shop/loyalty').then(({ data }) => data.data);

export const saveShopLoyaltySettings = (input: ShopLoyaltySettings) =>
  httpClient.put<ApiResponse<ShopLoyaltySettings>>('/staff/shop/loyalty', input).then(({ data }) => data.data);

export const resolveShopLegacyProduct = (id: string) =>
  httpClient.get<ApiResponse<{ id: string }>>(`/shop/legacy-products/${encodeURIComponent(id)}`).then(({ data }) => data.data.id);

// 1. 取得商城目前提供的線上付款方式。
export const fetchShopPaymentOptions = () =>
  httpClient.get<ApiResponse<{ channels: string[] }>>('/shop/payment-options').then(({ data }) => data.data.channels);

export const fetchShopFulfilment = () =>
  httpClient.get<ApiResponse<ShopFulfilmentSettings>>('/shop/fulfilment').then(({ data }) => data.data);

export const saveShopFulfilment = (input: Omit<ShopFulfilmentSettings, 'sf_pickup_available'>) =>
  httpClient.put<ApiResponse<ShopFulfilmentSettings>>('/staff/shop/fulfilment', input).then(({ data }) => data.data);

export const fetchShopSFPickupPoints = () =>
  httpClient.get<ApiResponse<ShopSFPickupPoint[]>>('/shop/sf-pickup-points').then(({ data }) => data.data);

export const saveShopProduct = (input: ShopProductInput, id = '') =>
  (id
    ? httpClient.put<ApiResponse<ShopProduct>>(`/staff/shop/products/${encodeURIComponent(id)}`, input)
    : httpClient.post<ApiResponse<ShopProduct>>('/staff/shop/products', input)
  ).then(({ data }) => data.data);

export const saveShopCategory = (input: ShopCategoryInput, id = '') =>
  (id
    ? httpClient.put<ApiResponse<ShopCategoryNode>>(`/staff/shop/categories/${encodeURIComponent(id)}`, input)
    : httpClient.post<ApiResponse<ShopCategoryNode>>('/staff/shop/categories', input)
  ).then(({ data }) => data.data);

export const placeShopOrder = (input: ShopCheckout) =>
  httpClient.post<ApiResponse<ShopOrder>>('/me/shop/orders', input).then(({ data }) => data.data);

export const fetchShopOrders = (page: number, staff = false) =>
  httpClient.get<ApiResponse<ShopPage<ShopOrder>>>(staff ? '/staff/shop/orders' : '/me/shop/orders', { params: { page } })
    .then(({ data }) => data.data);

export const fetchShopOrder = (id: string) =>
  httpClient.get<ApiResponse<ShopOrder>>(`/me/shop/orders/${encodeURIComponent(id)}`).then(({ data }) => data.data);

// 2. 開始付款或核對目前付款狀態。
export const refreshShopPayment = (id: string) =>
  httpClient.post<ApiResponse<ShopOrder>>(`/me/shop/orders/${encodeURIComponent(id)}/payment`).then(({ data }) => data.data);

export const cancelShopOrder = (id: string) =>
  httpClient.post<ApiResponse<ShopOrder>>(`/me/shop/orders/${encodeURIComponent(id)}/cancel`).then(({ data }) => data.data);

export const updateShopOrder = (id: string, status: ShopOrderStatus, tracking = '') =>
  httpClient.patch<ApiResponse<ShopOrder>>(`/staff/shop/orders/${encodeURIComponent(id)}`, { status, tracking })
    .then(({ data }) => data.data);

export const recordShopRefund = (id: string, note: string) =>
  httpClient.post<ApiResponse<ShopOrder>>(`/staff/shop/orders/${encodeURIComponent(id)}/refund`, { completed: true, note })
    .then(({ data }) => data.data);

const guestAuth = (token: string) => ({ headers: { 'X-Shop-Guest-Token': token } });
const guestOrderPath = (id: string) => `/shop/guest-orders/${encodeURIComponent(id)}`;

export const placeGuestShopOrder = (input: ShopCheckout, token: string) =>
  httpClient.post<ApiResponse<ShopOrder>>('/shop/guest-orders', input, guestAuth(token)).then(({ data }) => data.data);

export const fetchGuestShopOrder = (id: string, token: string) =>
  httpClient.get<ApiResponse<ShopOrder>>(guestOrderPath(id), guestAuth(token)).then(({ data }) => data.data);

export const refreshGuestShopPayment = (id: string, token: string) =>
  httpClient.post<ApiResponse<ShopOrder>>(`${guestOrderPath(id)}/payment`, null, guestAuth(token)).then(({ data }) => data.data);

export const cancelGuestShopOrder = (id: string, token: string) =>
  httpClient.post<ApiResponse<ShopOrder>>(`${guestOrderPath(id)}/cancel`, null, guestAuth(token)).then(({ data }) => data.data);
