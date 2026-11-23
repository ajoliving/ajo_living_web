// Shop requests use the shared AJO session and response envelope.
import httpClient from '@/httpapis';
import type { ApiResponse } from '@/model/api';
import type {
  ShopCatalogue, ShopCheckout, ShopOrder, ShopOrderStatus, ShopPage, ShopProduct, ShopProductInput,
} from '@/model/shop';

export const fetchShopProducts = (params: { page: number; q?: string; category?: string }, staff = false) =>
  httpClient.get<ApiResponse<ShopCatalogue>>(staff ? '/staff/shop/products' : '/shop/products', { params })
    .then(({ data }) => data.data);

export const fetchShopProduct = (id: string) =>
  httpClient.get<ApiResponse<ShopProduct>>(`/shop/products/${encodeURIComponent(id)}`).then(({ data }) => data.data);

export const saveShopProduct = (input: ShopProductInput, id = '') =>
  (id
    ? httpClient.put<ApiResponse<ShopProduct>>(`/staff/shop/products/${encodeURIComponent(id)}`, input)
    : httpClient.post<ApiResponse<ShopProduct>>('/staff/shop/products', input)
  ).then(({ data }) => data.data);

export const placeShopOrder = (input: ShopCheckout) =>
  httpClient.post<ApiResponse<ShopOrder>>('/me/shop/orders', input).then(({ data }) => data.data);

export const fetchShopOrders = (page: number, staff = false) =>
  httpClient.get<ApiResponse<ShopPage<ShopOrder>>>(staff ? '/staff/shop/orders' : '/me/shop/orders', { params: { page } })
    .then(({ data }) => data.data);

export const fetchShopOrder = (id: string) =>
  httpClient.get<ApiResponse<ShopOrder>>(`/me/shop/orders/${encodeURIComponent(id)}`).then(({ data }) => data.data);

export const cancelShopOrder = (id: string) =>
  httpClient.post<ApiResponse<ShopOrder>>(`/me/shop/orders/${encodeURIComponent(id)}/cancel`).then(({ data }) => data.data);

export const updateShopOrder = (id: string, status: ShopOrderStatus, tracking = '') =>
  httpClient.patch<ApiResponse<ShopOrder>>(`/staff/shop/orders/${encodeURIComponent(id)}`, { status, tracking })
    .then(({ data }) => data.data);
