<script setup lang="ts">
  import { computed, ref } from 'vue';

  import VChart from '../../plugins/echarts';
  import { getTagValueFloat, getTagValueFloatTimeSeries } from '../../services/api';
  import { addDays, dayKey, formatDateTime, startOfDay, TIME_ZONE } from '../../utils';
  import LocationMap from '../car/LocationMap.vue';
  import Modal from './Modal.vue';

  interface ChartPoint {
    value: number;
    date: Date;
  }

  interface Series {
    name: string;
    color: string;
    // Oldest first
    points: ChartPoint[];
  }

  type ChartKind = 'line' | 'scatter';

  const LOADING = 'Loading...';
  const NO_DATA = 'No data in this period.';
  const LOAD_ERROR = 'Error loading the chart.';

  const open = ref(false);
  const kind = ref<ChartKind>('line');
  const tagId = ref(0);
  const title = ref('');
  const limits = ref<[number, number]>([0, 30]);
  const series = ref<Series[]>([]);
  // Shown instead of the chart when there is nothing to draw.
  const message = ref('');
  const range = ref<[string, string]>(['', '']);

  // The dialog turns into an accordion (chart | map) when it is opened with a location.
  const locationTagId = ref<number>();
  const expanded = ref<'chart' | 'map'>('chart');

  // The day picked in the accordion (yyyy-mm-dd); empty shows the last 24 hours.
  const selectedDay = ref('');
  const dayInput = ref<HTMLInputElement>();

  const lastDate = computed(() => series.value[0]?.points.at(-1)?.date);
  const fullTitle = computed(() => (lastDate.value && !selectedDay.value ? `${title.value} - Last Update: ${formatDateTime(lastDate.value)}` : title.value));

  function show(chartKind: ChartKind, chartTagId: number, chartTitle: string, lowerLimit = 10, upperLimit = 30, chartLocationTagId?: number) {
    kind.value = chartKind;
    tagId.value = chartTagId;
    title.value = chartTitle;
    limits.value = [lowerLimit, upperLimit];
    locationTagId.value = chartLocationTagId;
    expanded.value = 'chart';
    selectedDay.value = '';
    open.value = true;
    void load();
  }

  defineExpose({ show });

  let latestRequest = 0;

  // Loads the picked day or the last 24 hours. A slower answer to an older request is ignored.
  async function load() {
    const request = ++latestRequest;
    const now = new Date();
    const from = selectedDay.value ? startOfDay(selectedDay.value) : new Date(now.getTime() - 24 * 60 * 60 * 1000);
    const to = selectedDay.value ? startOfDay(addDays(selectedDay.value, 1)) : now;
    range.value = [from.toISOString(), to.toISOString()];
    series.value = [];
    message.value = LOADING;

    try {
      const loaded = await (kind.value === 'line' ? loadLine() : loadScatter());
      if (request !== latestRequest) return;
      series.value = loaded;
      message.value = loaded[0].points.length ? '' : NO_DATA;
    } catch (error) {
      if (request !== latestRequest) return;
      console.error('Error loading the chart:', error);
      message.value = LOAD_ERROR;
    }
  }

  async function loadLine(): Promise<Series[]> {
    const rows = await getTagValueFloat(tagId.value, ...range.value);
    return [{ name: '', color: '#4ade80', points: rows.map((row) => ({ value: row.value, date: new Date(row.time) })) }];
  }

  async function loadScatter(): Promise<Series[]> {
    // The server answers the newest bucket first.
    const rows = (await getTagValueFloatTimeSeries(tagId.value, ...range.value, 5)).reverse();
    const points = (key: 'avg_value' | 'min_value' | 'max_value') => rows.map((row) => ({ value: row[key], date: new Date(row.bucket) }));
    return [
      { name: 'Avg', color: '#60a5fa', points: points('avg_value') },
      { name: 'Min', color: '#facc15', points: points('min_value') },
      { name: 'Max', color: '#f97316', points: points('max_value') },
    ];
  }

  // Limits of 0 and 0 fit the scale to the data.
  const scale = computed(() => {
    const [lower, upper] = limits.value;
    const values = series.value.flatMap(({ points }) => points.map((point) => point.value));
    return lower === 0 && upper === 0 && values.length ? [Math.min(...values) * 0.9, Math.max(...values) * 1.1] : [lower, upper];
  });

  const option = computed(() => ({
    backgroundColor: 'transparent',
    grid: { left: 60, right: 20, top: kind.value === 'line' ? 20 : 30, bottom: 30 },
    tooltip: {
      trigger: 'axis',
      position: [0, 0],
    },
    legend: { show: kind.value === 'scatter', textStyle: { color: '#ffffff' } },
    xAxis: {
      type: 'time',
      axisLabel: {
        color: '#ffffff',
        formatter: (value: number) => new Date(value).toLocaleTimeString('pt-PT', { timeZone: TIME_ZONE }),
      },
      // Also the tooltip header of the axis trigger.
      axisPointer: { label: { formatter: ({ value }: { value: number }) => formatDateTime(new Date(value)) } },
      axisLine: { lineStyle: { color: '#888888' } },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      min: scale.value[0],
      max: scale.value[1],
      axisLabel: {
        color: '#ffffff',
        formatter: (value: number) => Math.trunc(value).toString(),
      },
      splitLine: { lineStyle: { color: '#222222' } },
    },
    series: series.value.map(({ name, color, points }) => ({
      name,
      type: kind.value,
      showSymbol: kind.value === 'scatter',
      data: points.map((point) => [point.date, point.value]),
      itemStyle: { color },
      lineStyle: { color },
    })),
  }));
</script>

<template>
  <Modal :open="open" :title="fullTitle" @close="open = false">
    <div v-if="locationTagId !== undefined" class="accordion">
      <div class="dayPicker">
        Day
        <!-- The native input can't show dd-mm-yyyy, so this button shows it and opens the input's calendar (which also has Clear). -->
        <button type="button" @click="dayInput?.showPicker()">
          {{ selectedDay ? selectedDay.split('-').reverse().join('-') : '(last 24h)' }}
        </button>
        <input ref="dayInput" v-model="selectedDay" type="date" tabindex="-1" aria-hidden="true" @change="load" />
      </div>
      <button type="button" :aria-expanded="expanded === 'chart'" @click="expanded = 'chart'">Battery</button>
      <p v-if="message && expanded === 'chart'" class="chartMessage" role="status">{{ message }}</p>
      <VChart v-else-if="expanded === 'chart'" class="accordionPanel" :option="option" autoresize />
      <button type="button" :aria-expanded="expanded === 'map'" @click="expanded = 'map'">Location</button>
      <!-- The key remounts the map when the period changes. -->
      <LocationMap
        v-if="expanded === 'map'"
        :key="range[0]"
        class="accordionPanel"
        :tag-id="locationTagId"
        :from="range[0]"
        :to="range[1]"
        :show-latest="!selectedDay || selectedDay === dayKey(new Date())"
        :battery="series[0]?.points ?? []"
      />
    </div>
    <p v-else-if="message" class="chartMessage" role="status">{{ message }}</p>
    <VChart v-else :option="option" autoresize />
  </Modal>
</template>

<style lang="scss" scoped>
  // The open panel takes the height the two headers leave.
  .accordion {
    display: flex;
    flex-direction: column;
    gap: 6px;
    height: 100%;

    .dayPicker {
      flex: 0 0 auto;
      display: flex;
      align-items: center;
      gap: 8px;
      position: relative;

      button {
        padding: 4px 8px;
        border: 1px solid #444444;
        border-radius: 4px;
        background: #1a1a1a;
        color: #ffffff;
        font: inherit;
        cursor: pointer;
      }

      // Kept rendered (not display: none) so the calendar opens anchored here.
      input {
        position: absolute;
        left: 0;
        bottom: 0;
        width: 0;
        height: 0;
        padding: 0;
        border: 0;
        opacity: 0;
        color-scheme: dark;
      }
    }

    > button {
      flex: 0 0 auto;
      padding: 8px 12px;
      border: 1px solid #444444;
      border-radius: 4px;
      background: #1a1a1a;
      color: #ffffff;
      font: inherit;
      text-align: left;
      cursor: pointer;

      &::before {
        content: '+ ';
      }

      &[aria-expanded='true'] {
        background: #2a2a2a;

        &::before {
          content: '- ';
        }
      }
    }

    .accordionPanel {
      flex: 1 1 0;
      min-height: 0;
      width: 100%;
      margin: 0;
      border: 0;
    }
  }

  .chartMessage {
    color: #ffffff;
  }
</style>
