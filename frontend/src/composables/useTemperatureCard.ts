import { computed } from 'vue';

import { formatDelta, temperatureTone, type TemperatureReading } from '../components/temperature/temperatureData';
import { formatDateTime } from '../utils';

const EMPTY = '\u2014';

/** What the Outside and Hot Water cards show of a reading; min and max are the ends of the color scale. */
export function useTemperatureCard(getReading: () => TemperatureReading | undefined, name: string, min: number, max: number) {
  const value = computed(() => (getReading()?.error ? undefined : getReading()?.value));
  const temperature = computed(() => (value.value === undefined ? EMPTY : value.value.toFixed(1)));
  const delta = computed(() => formatDelta(getReading()?.delta));
  const trend = computed(() => {
    const change = getReading()?.delta ?? 0;
    return { warming: change > 0, cooling: change < 0 };
  });
  const style = computed(() => (value.value === undefined ? {} : { backgroundColor: temperatureTone(value.value, min, max) }));

  const status = computed(() => {
    const reading = getReading();
    if (!reading) return 'Loading';
    if (reading.error) return 'Unavailable';
    if (reading.stale) return 'Stale reading';
    if (reading.historyError) return 'History unavailable';
    return '';
  });

  const description = computed(() => {
    const reading = getReading();
    return [
      name,
      value.value !== undefined ? `${temperature.value} degrees Celsius` : status.value,
      `Last hour: ${delta.value}`,
      reading?.timestamp ? `Updated ${formatDateTime(reading.timestamp)}` : '',
      reading?.error ?? reading?.historyError ?? '',
      reading?.stale ? 'Reading is more than 24 hours old' : '',
    ]
      .filter(Boolean)
      .join('. ');
  });

  return { value, temperature, delta, trend, style, status, description };
}
