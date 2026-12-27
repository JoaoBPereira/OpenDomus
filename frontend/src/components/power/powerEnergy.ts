import { getPowerConsumption } from '../../services/api';

export const ENERGY_REFRESH = 5 * 60 * 1000;

// Energy meters report in watt-minutes (Wm), watt-hours (Wh) or kWh.
export function toKwh(value: number, scale: string) {
  if (scale === 'Wm') return value / 60 / 1000;
  if (scale === 'Wh') return value / 1000;
  return value;
}

/** The first day of the month of a yyyy-mm-dd day */
export const firstOfMonth = (day: string) => `${day.slice(0, 8)}01`;

export async function getKwh(tagId: number, scale: string, from: Date, to = new Date()) {
  const value = await getPowerConsumption(tagId, from.toISOString(), to.toISOString());
  return toKwh(Number(value), scale);
}
