import type { PowerData } from '../../models';

export const UNKNOWN_TAG_ID = 0;

/** Adds what the total measures beyond the known devices */
export function withUnknown(devices: PowerData[], total: number): PowerData[] {
  const unknown = Math.round(total - devices.reduce((sum, device) => sum + device.power, 0));
  return unknown > 0 ? [...devices, { power: unknown, name: 'Unknown', tagId: UNKNOWN_TAG_ID }] : devices;
}
