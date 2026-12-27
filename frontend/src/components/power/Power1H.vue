<script setup lang="ts">
  import { computed, ref } from 'vue';

  import { getPowerConsumptionNearTimestamp, getTagValueFloatTimeSeries, type TagValueTimeSeries } from '../../services/api';
  import { TAG_POWER_TOTAL } from '../../constants/tagIds';
  import { liveTags, recentFloat } from '../../composables/liveData';
  import { usePolling } from '../../composables/usePolling';
  import { EMPTY, formatTime } from '../../utils';

  import { LOAD_COLORS, ramp, rgb } from '../../colors';
  import Modal from '../ui/Modal.vue';
  import type { PowerData } from '../../models';

  import PowerBarChartKHH from './PowerBarChartKHH.vue';
  import { withUnknown } from './powerDevices';

  const MINUTE = 60 * 1000;
  const BAR_COUNT = 60;
  const MIN_SCALE_W = 1000;

  interface MinuteBar {
    time: number;
    power?: number;
  }

  const series = ref<TagValueTimeSeries[]>([]);
  const current = computed(() => (liveTags.failed.value ? undefined : recentFloat(TAG_POWER_TOTAL)?.value));
  const windowEnd = ref(Date.now());

  const showDialog = ref(false);
  const dialogTitle = ref<string | undefined>();
  const dataPower = ref<PowerData[]>([]);

  // ── Load colours ──────────────────────────────────────────────────────
  // Teal up to 600 W, blending to amber at 1.2 kW, then to orange-red at 2 kW and above.
  const loadColor = (power: number) => rgb(ramp(power, [600, 1200, 2000], LOAD_COLORS));

  // ── Last-hour data ────────────────────────────────────────────────────
  const minuteStart = (time: number) => Math.floor(time / MINUTE) * MINUTE;

  // One bar per minute; the rightmost "now" bar shows the latest reading.
  const bars = computed<MinuteBar[]>(() => {
    const byMinute = new Map(series.value.map((row) => [minuteStart(Date.parse(row.bucket)), Number(row.avg_value)]));
    const lastMinute = minuteStart(windowEnd.value);

    return Array.from({ length: BAR_COUNT }, (_, index) => {
      const time = lastMinute - (BAR_COUNT - 1 - index) * MINUTE;
      const isNow = index === BAR_COUNT - 1;
      return { time, power: (isNow ? current.value : undefined) ?? byMinute.get(time) };
    });
  });

  const stats = computed(() => {
    const rows = series.value;
    if (!rows.length) return undefined;

    const averages = rows.map((row) => Number(row.avg_value));
    const average = averages.reduce((sum, value) => sum + value, 0) / averages.length;
    return {
      min: Math.min(...rows.map((row) => Number(row.min_value))),
      average,
      peak: Math.max(...rows.map((row) => Number(row.max_value))),
      // Each bucket is one minute, so its average watts × 1/60 h is that minute's energy.
      energyKwh: averages.reduce((sum, value) => sum + value, 0) / 60 / 1000,
    };
  });

  const scaleMax = computed(() => Math.max(stats.value?.peak ?? 0, current.value ?? 0, MIN_SCALE_W));

  const currentText = computed(() => current.value?.toFixed(2) ?? EMPTY);
  const currentStyle = computed(() => (current.value === undefined ? {} : { color: loadColor(current.value) }));

  const nowVsAverage = computed(() => {
    if (current.value === undefined || !stats.value || stats.value.average === 0) return EMPTY;
    const percent = Math.round(((current.value - stats.value.average) / stats.value.average) * 100);
    return `${percent > 0 ? '+' : ''}${percent}%`;
  });

  const averageLineStyle = computed(() => (stats.value ? { bottom: `${(stats.value.average / scaleMax.value) * 100}%` } : undefined));

  function barStyle(bar: MinuteBar) {
    if (bar.power === undefined) return { height: '0' };
    const color = loadColor(bar.power);
    return { height: `${Math.max((bar.power / scaleMax.value) * 100, 1)}%`, background: color, color };
  }

  function formatWatts(value?: number) {
    return value === undefined ? EMPTY : `${Math.round(value)}`;
  }

  usePolling(async () => {
    const now = Date.now();
    const start = minuteStart(now) - (BAR_COUNT - 1) * MINUTE;
    try {
      series.value = await getTagValueFloatTimeSeries(TAG_POWER_TOTAL, new Date(start).toISOString(), new Date(now).toISOString(), 1);
    } catch (error) {
      console.error('Error loading the last hour of power:', error);
    }
    windowEnd.value = now;
  }, 30000);

  // ── Per-device breakdown for a clicked minute ─────────────────────────
  let latestRequest = 0;

  const clickOnBar = async (bar: MinuteBar) => {
    if (bar.power === undefined) return;
    const request = ++latestRequest;
    try {
      const readings = (await getPowerConsumptionNearTimestamp(new Date(bar.time).toISOString())).flatMap(({ tag, value }) =>
        value !== null && value > 0 ? [{ power: Math.round(value), name: tag.name, tagId: tag.id }] : [],
      );
      const total = readings.find((reading) => reading.tagId === TAG_POWER_TOTAL);
      // A slower answer to an older click is ignored.
      if (request !== latestRequest || !total) return;

      dialogTitle.value = `Power Consumption - ${formatTime(new Date(bar.time))}`;
      dataPower.value = withUnknown(
        readings.filter((reading) => reading !== total),
        total.power,
      );
      showDialog.value = true;
    } catch (error) {
      console.error('Error loading the power of the devices:', error);
    }
  };

  const closeDialog = () => {
    showDialog.value = false;
  };
</script>

<template>
  <div class="Power1HMain">
    <header class="header">
      <h2>Power</h2>
      <span class="energy">
        last hour &middot; <strong>{{ stats ? stats.energyKwh.toFixed(2) : EMPTY }}</strong> kWh
      </span>
    </header>

    <div class="current" :style="currentStyle">
      <span class="currentValue">{{ currentText }}</span>
      <span class="unit">W</span>
    </div>

    <div class="stats">
      <span class="stat">
        <span class="statLabel">Min</span>
        <span :style="{ color: stats ? loadColor(stats.min) : undefined }">{{ formatWatts(stats?.min) }} W</span>
      </span>
      <span class="stat">
        <span class="statLabel">Avg</span>
        <span :style="{ color: stats ? loadColor(stats.average) : undefined }">{{ formatWatts(stats?.average) }} W</span>
      </span>
      <span class="stat">
        <span class="statLabel">Peak</span>
        <span :style="{ color: stats ? loadColor(stats.peak) : undefined }">{{ formatWatts(stats?.peak) }} W</span>
      </span>
      <span class="stat">
        <span class="statLabel">Now vs avg</span>
        <span class="nowVsAvg">{{ nowVsAverage }}</span>
      </span>
    </div>

    <div class="chart">
      <span v-if="averageLineStyle" class="averageLine" :style="averageLineStyle" />
      <button
        v-for="(bar, index) in bars"
        :key="bar.time"
        type="button"
        class="bar"
        :class="{ now: index === BAR_COUNT - 1 }"
        :style="barStyle(bar)"
        :aria-label="`${formatTime(new Date(bar.time))}: ${formatWatts(bar.power)} W`"
        @click="clickOnBar(bar)"
      />
    </div>

    <div class="timeLabels">
      <span>-60 min</span>
      <span>-45</span>
      <span>-30</span>
      <span>-15</span>
      <span class="nowLabel">now</span>
    </div>

    <Modal :open="showDialog" :title="dialogTitle" @close="closeDialog">
      <PowerBarChartKHH :data="dataPower" />
    </Modal>
  </div>
</template>

<style lang="scss" scoped>
  $unit: #b9b4e6;

  // ── Card ──────────────────────────────────────────────────────────────
  .Power1HMain {
    display: flex;
    flex-direction: column;
    gap: 0.6vh;
    height: 100%;
    margin: 0 0.5vw;
    padding: 1.2vh 1.2vw 0.8vh;
    border: 0.08vw solid #25252b;
    border-radius: 0.8vw;
    background: $card-bg;
    color: $text;
    font-family: 'Seven Segment', sans-serif;
    box-sizing: border-box;
    -webkit-user-select: none;
    user-select: none;

    @include mobile {
      margin: 0 2vw;
      padding: 1vh 3vw 0.6vh;
      border-width: 0.1vh;
      border-radius: 1vh;
    }
  }

  // ── Header ────────────────────────────────────────────────────────────
  .header {
    display: flex;
    align-items: baseline;
    justify-content: space-between;

    h2 {
      margin: 0;
      font-size: 1.4vh;
      letter-spacing: 0.25em;
      text-transform: uppercase;
    }
  }

  .energy {
    color: $muted;
    font-size: 1.3vh;

    strong {
      color: $text;
      font-size: 1.6vh;
      font-weight: normal;
    }
  }

  // ── Current usage ─────────────────────────────────────────────────────
  // The glow uses the load colour set on this element.
  .current {
    display: flex;
    align-items: flex-end;
    justify-content: center;
    gap: 0.4vw;
    margin-top: -1vh;
    color: $text;
    line-height: 1;

    @include mobile {
      margin-top: 0;
    }
  }

  .currentValue {
    font-size: 5.5vh;
    letter-spacing: 0.06em;
    text-shadow: 0 0 1.5vh currentColor;
  }

  .unit {
    color: $unit;
    font-size: 2vh;
  }

  // ── Stats ─────────────────────────────────────────────────────────────
  .stats {
    display: flex;
    justify-content: center;
    gap: 1.6vw;
    font-size: 1.3vh;
    white-space: nowrap;

    @include mobile {
      gap: 3vw;
    }
  }

  .statLabel {
    margin-right: 0.4vw;
    color: $muted;
    font-size: 0.85em;
    letter-spacing: 0.12em;
    text-transform: uppercase;

    @include mobile {
      margin-right: 1vw;
    }
  }

  .nowVsAvg {
    color: $text;
  }

  // ── Chart ─────────────────────────────────────────────────────────────
  .chart {
    position: relative;
    display: flex;
    flex: 1;
    align-items: flex-end;
    gap: 0.15vw;
    min-height: 0;

    @include mobile {
      gap: 0.4vw;
    }
  }

  .averageLine {
    position: absolute;
    left: 0;
    right: 0;
    border-top: 0.1vh dashed rgba(200, 200, 210, 0.35);
    pointer-events: none;
  }

  .bar {
    flex: 1;
    min-width: 0;
    margin: 0;
    padding: 0;
    border: 0;
    border-radius: 0.2vw 0.2vw 0 0;
    opacity: 0.8;
    cursor: pointer;

    &:hover {
      opacity: 1;
    }

    &:focus-visible {
      outline: 0.15vw solid #ffffff;
      outline-offset: 0.1vw;
    }

    // The bar's text colour is its load colour, used for the glow.
    &.now {
      opacity: 1;
      box-shadow: 0 0 1vh currentColor;
      filter: brightness(1.2);
    }
  }

  .timeLabels {
    display: flex;
    justify-content: space-between;
    color: $muted;
    font-size: 1.1vh;
  }

  .nowLabel {
    color: $text;
  }
</style>
