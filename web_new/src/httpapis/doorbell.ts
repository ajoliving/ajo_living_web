/* 會員門鈴：資料與認領均由 AJO 後端驗證大廈與使用者。 */
import httpClient from '@/httpapis';
import type { ApiResponse } from '@/model/api';

export interface DoorbellDevice {
  id: string;
  name: string;
  building_id: string;
  unit_id: string;
  online: boolean;
}

export async function listDoorbells(buildingID: string): Promise<DoorbellDevice[]> {
  const { data } = await httpClient.get<ApiResponse<{ devices: DoorbellDevice[] }>>('/me/security/doorbell/list', { params: { building_id: buildingID } });
  return data.data.devices;
}

export async function bindDoorbell(buildingID: string, deviceID: string, pairingCode: string): Promise<void> {
  await httpClient.post('/me/security/doorbell/bind', { building_id: buildingID, device_id: deviceID, pairing_code: pairingCode });
}

export async function doorbellViewer(buildingID: string, deviceID: string): Promise<string> {
  const { data } = await httpClient.post<ApiResponse<{ viewer_url: string }>>('/me/security/doorbell/ticket', { building_id: buildingID, device_id: deviceID });
  return data.data.viewer_url;
}

export interface AdminDoorbell extends DoorbellDevice { enabled: boolean; work_mode: number; ring_duration: number; }
export interface DoorbellProvisioning { device: AdminDoorbell; device_secret: string; pairing_code: string; pairing_expires_in: number; }
export async function adminListDoorbells(): Promise<AdminDoorbell[]> {
  const { data } = await httpClient.get<ApiResponse<{ devices: AdminDoorbell[] }>>('/staff/doorbells');
  return data.data.devices;
}
export async function adminCreateDoorbell(input: { id: string; name: string; building_id: string; unit_id: string }): Promise<DoorbellProvisioning> {
  const { data } = await httpClient.post<ApiResponse<DoorbellProvisioning>>('/staff/doorbells', input);
  return data.data;
}
export async function adminUpdateDoorbell(id: string, input: { name: string; building_id: string; unit_id: string; enabled: boolean; work_mode: number; ring_duration: number }): Promise<void> {
  await httpClient.patch(`/staff/doorbells/${encodeURIComponent(id)}`, input);
}
export async function adminResetDoorbellPairing(id: string): Promise<string> {
  const { data } = await httpClient.post<ApiResponse<{ pairing_code: string }>>(`/staff/doorbells/${encodeURIComponent(id)}/pairing`);
  return data.data.pairing_code;
}
export async function unbindDoorbell(buildingID: string, deviceID: string): Promise<void> {
  await httpClient.post('/me/security/doorbell/unbind', { building_id: buildingID, device_id: deviceID });
}

export interface DoorbellGrantedUser { public_id: string; display_name: string; }
export async function adminDoorbellGrants(id: string): Promise<DoorbellGrantedUser[]> {
  const { data } = await httpClient.get<ApiResponse<{ users: DoorbellGrantedUser[] }>>(`/staff/doorbells/${encodeURIComponent(id)}/grants`);
  return data.data.users;
}
export async function adminChangeDoorbellGrant(id: string, buildingID: string, publicID: string, grant: boolean): Promise<void> {
  const url = `/staff/doorbells/${encodeURIComponent(id)}/grants`;
  const payload = { building_id: buildingID, public_id: publicID };
  if (grant) await httpClient.post(url, payload);
  else await httpClient.delete(url, { data: payload });
}

export async function adminDoorbellSecret(id: string): Promise<{ available: boolean; device_secret: string | null }> {
  const { data } = await httpClient.get<ApiResponse<{ available: boolean; device_secret: string | null }>>(`/staff/doorbells/${encodeURIComponent(id)}/secret`);
  return data.data;
}
