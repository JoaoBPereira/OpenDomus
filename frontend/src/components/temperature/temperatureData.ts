import { mix, ramp, rgb } from '../../colors';
import type { TagValueFloat } from '../../services/api';
import { formatDateTime } from '../../utils';
import { TAG_TEMP_EDUARDO_ROOM, TAG_TEMP_FILIPE_ROOM, TAG_TEMP_HALLWAY, TAG_TEMP_KIDS_OFFICE, TAG_TEMP_LIVING_ROOM, TAG_TEMP_MAIN_ROOM, TAG_TEMP_MEN_CAVE } from '../../constants/tagIds';

export interface Room {
  area: string;
  name: string;
  tagId?: number;
  shared?: boolean;
}

export interface TemperatureReading {
  value?: number;
  timestamp?: Date;
  delta?: number;
  stale?: boolean;
  error?: string;
  historyError?: string;
}

export type TemperatureReadings = Partial<Record<number, TemperatureReading>>;

export const groundRooms: Room[] = [
  { area: 'office', name: 'Kids Office', tagId: TAG_TEMP_KIDS_OFFICE },
  { area: 'living', name: 'Living Room', tagId: TAG_TEMP_LIVING_ROOM },
  { area: 'kitchen', name: 'Kitchen', tagId: TAG_TEMP_LIVING_ROOM, shared: true },
];

export const firstRooms: Room[] = [
  { area: 'main', name: 'Main Room', tagId: TAG_TEMP_MAIN_ROOM },
  { area: 'eduardo', name: 'Eduardo Room', tagId: TAG_TEMP_EDUARDO_ROOM },
  { area: 'filipe', name: 'Filipe Room', tagId: TAG_TEMP_FILIPE_ROOM },
  { area: 'wc', name: 'WC' },
  { area: 'cave', name: 'ManCave', tagId: TAG_TEMP_MEN_CAVE },
  { area: 'hallway', name: 'Hallway', tagId: TAG_TEMP_HALLWAY },
];

const HOUR = 60 * 60 * 1000;
/** How far back the hourly history has to go */
export const HISTORY_SPAN = HOUR + 15 * 60 * 1000;
const TOLERANCE = 15 * 60 * 1000;

const COOL_RGB = [107, 140, 255];
const NEUTRAL_RGB = [128, 128, 136];
const WARM_RGB = [255, 146, 58];
const BASE_RGB = [40, 40, 44];
const TONE_STRENGTH = 0.3;

const scaleRgb = (value: number, min: number, max: number) => ramp(value, [min, (min + max) / 2, max], [COOL_RGB, NEUTRAL_RGB, WARM_RGB]);

// The dashboard's temperature scale at full strength, for text, lines and dots.
export function temperatureColor(value: number, min: number, max: number) {
  return rgb(scaleRgb(value, min, max));
}

// Blue at min, neutral grey halfway, orange at max, blended into a dark base.
// Solid colors keep overlapping tiles, like Kitchen over Living Room, the same shade.
export function temperatureTone(value: number, min: number, max: number) {
  return rgb(mix(BASE_RGB, scaleRgb(value, min, max), TONE_STRENGTH));
}

export function hourlyDelta(value: number, timestamp: Date, history: TagValueFloat[], now: number): number | undefined {
  // An old "latest" reading must not look like a live hourly trend.
  if (Math.abs(now - timestamp.getTime()) > TOLERANCE) return undefined;
  const target = now - HOUR;
  let nearest: { value: number; distance: number } | undefined;
  for (const raw of history) {
    const time = Date.parse(raw.time);
    const distance = Math.abs(time - target);
    if (Number.isFinite(raw.value) && distance <= TOLERANCE && (!nearest || distance < nearest.distance)) {
      nearest = { value: raw.value, distance };
    }
  }
  return nearest ? Math.round((value - nearest.value) * 10) / 10 : undefined;
}

export function formatDelta(delta?: number) {
  if (delta === undefined) return '\u2014';
  return `${delta > 0 ? '+' : ''}${delta.toFixed(1)}\u00b0`;
}

/** history: undefined while it loads, null when it failed */
export function readTemperature(latest: TagValueFloat | undefined, history: TagValueFloat[] | null | undefined, now: number): TemperatureReading {
  if (!latest) return { error: 'No temperature received yet.' };
  const timestamp = new Date(latest.time);
  return {
    value: latest.value,
    timestamp,
    stale: now - timestamp.getTime() > 24 * HOUR,
    delta: history ? hourlyDelta(latest.value, timestamp, history, now) : undefined,
    historyError: history === null ? 'Hourly history unavailable. Retrying every minute.' : undefined,
  };
}

/** Empty when there is nothing wrong with the reading */
export function temperatureStatus(reading?: TemperatureReading) {
  if (!reading) return 'Loading';
  if (reading.error) return 'Unavailable';
  if (reading.stale) return 'Stale reading';
  if (reading.historyError) return 'History unavailable';
  return '';
}

export const temperatureTrend = (reading?: TemperatureReading) => ({ warming: (reading?.delta ?? 0) > 0, cooling: (reading?.delta ?? 0) < 0 });

export function describeTemperature(name: string, status: string, reading?: TemperatureReading, note = '') {
  return [
    name,
    reading?.value !== undefined ? `${reading.value.toFixed(1)} degrees Celsius` : status,
    `Last hour: ${formatDelta(reading?.delta)}`,
    reading?.timestamp ? `Updated ${formatDateTime(reading.timestamp)}` : '',
    note,
    reading?.error ?? reading?.historyError ?? '',
    reading?.stale ? 'Reading is more than 24 hours old' : '',
  ]
    .filter(Boolean)
    .join('. ');
}
