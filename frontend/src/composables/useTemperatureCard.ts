import { computed } from 'vue';

import { describeTemperature, formatDelta, temperatureStatus, temperatureTone, temperatureTrend, type TemperatureReading } from '../components/temperature/temperatureData';
import { EMPTY } from '../utils';

/** What the Outside and Hot Water cards show of a reading; min and max are the ends of the color scale. */
export function useTemperatureCard(getReading: () => TemperatureReading | undefined, name: string, min: number, max: number) {
  const value = computed(() => getReading()?.value);
  const temperature = computed(() => value.value?.toFixed(1) ?? EMPTY);
  const delta = computed(() => formatDelta(getReading()?.delta));
  const trend = computed(() => temperatureTrend(getReading()));
  const style = computed(() => (value.value === undefined ? {} : { backgroundColor: temperatureTone(value.value, min, max) }));
  const status = computed(() => temperatureStatus(getReading()));
  const description = computed(() => describeTemperature(name, status.value, getReading()));

  return { value, temperature, delta, trend, style, status, description };
}
