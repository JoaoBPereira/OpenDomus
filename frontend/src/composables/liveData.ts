import { ref, shallowRef } from 'vue';

import { getAutomations, getDevices, getTags, type TagValueBoolean, type TagValueFloat } from '../services/api';

// Data that several cards show, so one request answers them all. MainView keeps it fresh.
function shared<T>(name: string, load: () => Promise<T>) {
  /** The last good answer */
  const data = shallowRef<T>();
  /** Whether the last request failed */
  const failed = ref(false);
  /** When the last finished request was sent; changes after every request, failed or not */
  const requestedAt = ref(0);
  let running: Promise<void> | undefined;

  const run = async () => {
    const sentAt = Date.now();
    try {
      data.value = await load();
      failed.value = false;
    } catch (error) {
      console.error(`Error loading the ${name}:`, error);
      failed.value = true;
    }
    requestedAt.value = sentAt;
    running = undefined;
  };

  /** Never rejects; joins the request that is already going */
  const refresh = () => (running ??= run());

  return { data, failed, requestedAt, refresh };
}

export const liveTags = shared('tags', getTags);
export const liveAutomations = shared('automations', getAutomations);
export const liveDevices = shared('devices', getDevices);

// Older readings mean the device is off or out of reach.
const MAX_READING_AGE = 5 * 60 * 1000;

const latestValue = (tagId: number) => liveTags.data.value?.find((tag) => tag.id === tagId)?.latestTagValue ?? undefined;

/** undefined when the tag never had a value */
export const latestFloat = (tagId: number) => latestValue(tagId) as TagValueFloat | undefined;
export const latestBoolean = (tagId: number) => latestValue(tagId) as TagValueBoolean | undefined;

/** The latest value, unless it is more than 5 minutes old */
export function recentFloat(tagId: number) {
  const latest = latestFloat(tagId);
  return latest && liveTags.requestedAt.value - Date.parse(latest.time) < MAX_READING_AGE ? latest : undefined;
}
