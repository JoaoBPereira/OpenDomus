<script setup lang="ts">
  import { computed, provide, ref } from 'vue';

  import { openChartKey, openChartTimeSeriesKey } from '../composables/useOpenChart';
  import PowerConsumptionStats from '../components/power/PowerConsumptionStats.vue';
  import {
    TAG_CAR_CAPTUR_BATTERY,
    TAG_CAR_CAPTUR_LOCATION,
    TAG_CAR_CAPTUR_PLUG,
    TAG_FIRST_FLOOR_THERMOSTAT_HEATING,
    TAG_FIRST_FLOOR_THERMOSTAT_CURRENT_TEMP,
    TAG_FIRST_FLOOR_THERMOSTAT_TARGET,
    TAG_FIRST_FLOOR_THERMOSTAT_ENABLED,
    TAG_GROUND_FLOOR_THERMOSTAT_TARGET,
    TAG_GROUND_FLOOR_THERMOSTAT_CURRENT_TEMP,
    TAG_GROUND_FLOOR_THERMOSTAT_HEATING,
    TAG_GROUND_FLOOR_THERMOSTAT_ENABLED,
    TAG_GROUND_FLOOR_OFFICE_THERMOSTAT_TARGET,
    TAG_GROUND_FLOOR_OFFICE_THERMOSTAT_CURRENT_TEMP,
    TAG_GROUND_FLOOR_OFFICE_THERMOSTAT_HEATING,
    TAG_GROUND_FLOOR_OFFICE_THERMOSTAT_ENABLED,
  } from '../constants/tagIds';

  import Car from '../components/car/Car.vue';
  import Gate from '../components/gate/Gate.vue';
  import PcStats from '../components/pc/PcStats.vue';
  import PowerConsumption from '../components/power/PowerConsumption.vue';
  import Temperature from '../components/temperature/Temperature.vue';
  import Thermostat from '../components/thermostat/Thermostat.vue';
  import TopBar from '../components/topbar/TopBar.vue';
  import Weather from '../components/weather/Weather.vue';
  import Modal from '../components/ui/Modal.vue';
  import LocationMap from '../components/car/LocationMap.vue';
  import { getTagValueFloat, getTagValueFloatTimeSeries } from '../services/api';
  import { formatDateTime } from '../utils';

  interface ChartPoint {
    value: number;
    date: Date;
  }

  const axisLabel = {
    color: '#ffffff',
    formatter: (value: number) => new Date(value).toLocaleTimeString('pt-PT', { timeZone: 'Europe/Lisbon' }),
  };

  const showDialog = ref(false);
  const chartType = ref(0);
  const dialogTitle = ref<string | undefined>();
  const lineData = ref<ChartPoint[]>([]);
  const scatterDataAvg = ref<ChartPoint[]>([]);
  const scatterDataMax = ref<ChartPoint[]>([]);
  const scatterDataMin = ref<ChartPoint[]>([]);
  const chartLowerLimit = ref(0);
  const chartUpperLimit = ref(30);

  // The chart modal turns into an accordion (chart | map) when it is opened with a location.
  const locationTagId = ref<number>();
  const expanded = ref<'chart' | 'map'>('chart');

  // The day picked in the accordion (yyyy-mm-dd); empty shows the last 24 hours.
  const selectedDay = ref('');
  const dayInput = ref<HTMLInputElement>();
  // Today as yyyy-mm-dd in local time (the Swedish locale formats dates that way).
  const today = () => new Date().toLocaleDateString('sv-SE');
  const chartTagId = ref('');
  // Shown instead of the chart when there is nothing to draw.
  const NO_DATA = 'No data in this period.';
  const LOAD_ERROR = 'Error loading the chart.';
  const chartMessage = ref('');
  const chartRange = ref<[string, string]>(['', '']);

  // Loads the line chart for the picked day (local midnight to midnight) or the last 24 hours.
  async function loadLine() {
    const to = selectedDay.value ? new Date(`${selectedDay.value}T00:00:00`) : new Date();
    const from = new Date(to);
    (selectedDay.value ? to : from).setDate(to.getDate() + (selectedDay.value ? 1 : -1));
    chartRange.value = [from.toISOString(), to.toISOString()];

    try {
      const json = await getTagValueFloat(chartTagId.value, ...chartRange.value);
      lineData.value = json.map((element) => ({ value: element.value, date: new Date(element.time) }));
      chartMessage.value = json.length ? '' : NO_DATA;
    } catch (error) {
      console.error('Error loading the chart:', error);
      lineData.value = [];
      chartMessage.value = LOAD_ERROR;
    }
  }

  const lineOption = computed(() => ({
    backgroundColor: 'transparent',
    grid: { left: 60, right: 20, top: 20, bottom: 30 },
    tooltip: {
      trigger: 'axis',
      position: [0, 0],
    },
    xAxis: {
      type: 'time',
      axisLabel,
      // Also the tooltip header of the axis trigger.
      axisPointer: { label: { formatter: ({ value }: { value: number }) => formatDateTime(new Date(value)) } },
      axisLine: { lineStyle: { color: '#888888' } },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      min: chartLowerLimit.value,
      max: chartUpperLimit.value,
      axisLabel: {
        color: '#ffffff',
        formatter: (value: number) => Math.trunc(value).toString(),
      },
      splitLine: { lineStyle: { color: '#222222' } },
    },
    series: [
      {
        type: 'line',
        showSymbol: false,
        data: lineData.value.map((v: ChartPoint) => [v.date, v.value]),
        lineStyle: { color: '#4ade80' },
      },
    ],
  }));

  const scatterOption = computed(() => ({
    backgroundColor: 'transparent',
    grid: { left: 60, right: 20, top: 30, bottom: 30 },
    tooltip: {
      trigger: 'axis',
      position: [0, 0],
    },
    legend: { textStyle: { color: '#ffffff' } },
    xAxis: {
      type: 'time',
      axisLabel,
      // Also the tooltip header of the axis trigger.
      axisPointer: { label: { formatter: ({ value }: { value: number }) => formatDateTime(new Date(value)) } },
      axisLine: { lineStyle: { color: '#888888' } },
      axisTick: { show: false },
    },
    yAxis: {
      type: 'value',
      min: chartLowerLimit.value,
      max: chartUpperLimit.value,
      axisLabel: {
        color: '#ffffff',
        formatter: (value: number) => Math.trunc(value).toString(),
      },
      splitLine: { lineStyle: { color: '#222222' } },
    },
    series: [
      {
        name: 'Avg',
        type: 'scatter',
        data: scatterDataAvg.value.map((v: ChartPoint) => [v.date, v.value]),
        itemStyle: { color: '#60a5fa' },
      },
      {
        name: 'Min',
        type: 'scatter',
        data: scatterDataMin.value.map((v: ChartPoint) => [v.date, v.value]),
        itemStyle: { color: '#facc15' },
      },
      {
        name: 'Max',
        type: 'scatter',
        data: scatterDataMax.value.map((v: ChartPoint) => [v.date, v.value]),
        itemStyle: { color: '#f97316' },
      },
    ],
  }));

  async function openChart(tagId: string, title: string, lowerLimit = 10, upperLimit = 30, withLocationTagId?: number) {
    locationTagId.value = withLocationTagId;
    expanded.value = 'chart';
    selectedDay.value = '';
    chartTagId.value = tagId;

    chartLowerLimit.value = lowerLimit;
    chartUpperLimit.value = upperLimit;

    await loadLine();
    const tempValues = lineData.value;

    dialogTitle.value = title;
    if (tempValues.length > 0) {
      dialogTitle.value = `${title} - Last Update: ${formatDateTime(tempValues[tempValues.length - 1].date)}`;
    }

    chartType.value = 0;
    showDialog.value = true;
  }

  async function openChartTimeSeries(tagId: string, title: string, lowerLimit = 10, upperLimit = 30) {
    const tempValuesAvg: ChartPoint[] = [];
    const tempValuesMax: ChartPoint[] = [];
    const tempValuesMin: ChartPoint[] = [];

    const now = new Date();
    const hoursPrevious24 = new Date();
    hoursPrevious24.setDate(hoursPrevious24.getDate() - 1);

    try {
      const json = await getTagValueFloatTimeSeries(tagId, hoursPrevious24.toISOString(), now.toISOString(), 5);
      json.forEach((element) => {
        tempValuesAvg.push({ value: element.avg_value, date: new Date(element.bucket) });
        tempValuesMax.push({ value: element.max_value, date: new Date(element.bucket) });
        tempValuesMin.push({ value: element.min_value, date: new Date(element.bucket) });
      });
      chartMessage.value = json.length ? '' : NO_DATA;
    } catch (error) {
      console.error('Error loading the chart:', error);
      chartMessage.value = LOAD_ERROR;
    }

    if (lowerLimit === 0 && upperLimit === 0 && tempValuesAvg.length) {
      const allValues = [...tempValuesAvg, ...tempValuesMax, ...tempValuesMin];
      const valuesOnly = allValues.map((v) => v.value);
      const calculatedLowerLimit = Math.min(...valuesOnly) * 0.9;
      const calculatedUpperLimit = Math.max(...valuesOnly) * 1.1;
      chartLowerLimit.value = calculatedLowerLimit;
      chartUpperLimit.value = calculatedUpperLimit;
    } else {
      chartLowerLimit.value = lowerLimit;
      chartUpperLimit.value = upperLimit;
    }

    scatterDataAvg.value = tempValuesAvg;
    scatterDataMax.value = tempValuesMax;
    scatterDataMin.value = tempValuesMin;

    dialogTitle.value = title;
    if (tempValuesAvg.length > 0) {
      dialogTitle.value = `${title} - Last Update: ${formatDateTime(tempValuesAvg[tempValuesAvg.length - 1].date)}`;
    }

    chartType.value = 1;
    showDialog.value = true;
  }

  function closeDialog() {
    showDialog.value = false;
  }

  provide(openChartKey, (...args) => void openChart(...args));
  provide(openChartTimeSeriesKey, (tagId, title, lowerLimit, upperLimit) => void openChartTimeSeries(tagId, title, lowerLimit, upperLimit));
</script>

<template>
  <div class="mainContainer">
    <div class="topBarContainer">
      <TopBar />
    </div>
    <div class="weatherContainer">
      <Weather />
    </div>
    <div class="powerConsumptionContainer">
      <PowerConsumption />
    </div>
    <div class="temperatureContainer">
      <Temperature />
    </div>

    <div class="outsideContainer">
      <div class="outsideThermostatContainer">
        <Thermostat
          name="Office"
          :target-tag-id="TAG_GROUND_FLOOR_OFFICE_THERMOSTAT_TARGET"
          :current-temp-tag-id="TAG_GROUND_FLOOR_OFFICE_THERMOSTAT_CURRENT_TEMP"
          :heating-tag-id="TAG_GROUND_FLOOR_OFFICE_THERMOSTAT_HEATING"
          :enabled-tag-id="TAG_GROUND_FLOOR_OFFICE_THERMOSTAT_ENABLED"
        />
      </div>
      <div class="outsideThermostatContainer">
        <Thermostat
          name="Ground Floor"
          :target-tag-id="TAG_GROUND_FLOOR_THERMOSTAT_TARGET"
          :current-temp-tag-id="TAG_GROUND_FLOOR_THERMOSTAT_CURRENT_TEMP"
          :heating-tag-id="TAG_GROUND_FLOOR_THERMOSTAT_HEATING"
          :enabled-tag-id="TAG_GROUND_FLOOR_THERMOSTAT_ENABLED"
        />
      </div>
      <div class="outsideThermostatContainer">
        <Thermostat
          name="First Floor"
          :target-tag-id="TAG_FIRST_FLOOR_THERMOSTAT_TARGET"
          :current-temp-tag-id="TAG_FIRST_FLOOR_THERMOSTAT_CURRENT_TEMP"
          :heating-tag-id="TAG_FIRST_FLOOR_THERMOSTAT_HEATING"
          :enabled-tag-id="TAG_FIRST_FLOOR_THERMOSTAT_ENABLED"
        />
      </div>
      <div class="outsideGateContainer">
        <Gate />
      </div>
      <div class="outsidePcContainer">
        <PcStats />
      </div>
      <div class="outsideCapturContainer">
        <Car label="Captur" :battery-tag-id="TAG_CAR_CAPTUR_BATTERY" :plug-tag-id="TAG_CAR_CAPTUR_PLUG" :location-tag-id="TAG_CAR_CAPTUR_LOCATION" />
      </div>
    </div>

    <div class="powerConsumptionStatsContainer">
      <PowerConsumptionStats />
    </div>

    <Modal :open="showDialog" :title="dialogTitle" @close="closeDialog">
      <div v-if="chartType === 0 && locationTagId !== undefined" class="accordion">
        <div class="dayPicker">
          Day
          <!-- The native input can't show dd-mm-yyyy, so this button shows it and opens the input's calendar (which also has Clear). -->
          <button type="button" @click="dayInput?.showPicker()">
            {{ selectedDay ? selectedDay.split('-').reverse().join('-') : '(last 24h)' }}
          </button>
          <input ref="dayInput" v-model="selectedDay" type="date" tabindex="-1" aria-hidden="true" @change="loadLine" />
        </div>
        <button type="button" :aria-expanded="expanded === 'chart'" @click="expanded = 'chart'">Battery</button>
        <p v-if="chartMessage && expanded === 'chart'" class="chartMessage" role="status">{{ chartMessage }}</p>
        <VChart v-else-if="expanded === 'chart'" class="accordionPanel" :option="lineOption" autoresize />
        <button type="button" :aria-expanded="expanded === 'map'" @click="expanded = 'map'">Location</button>
        <!-- The key remounts the map when the period changes. -->
        <LocationMap
          v-if="expanded === 'map'"
          :key="chartRange[0]"
          class="accordionPanel"
          :tag-id="locationTagId"
          :from="chartRange[0]"
          :to="chartRange[1]"
          :show-latest="!selectedDay || selectedDay === today()"
          :battery="lineData"
        />
      </div>
      <p v-else-if="chartMessage" class="chartMessage" role="status">{{ chartMessage }}</p>
      <VChart v-else-if="chartType === 0" :option="lineOption" autoresize />
      <VChart v-else :option="scatterOption" autoresize />
    </Modal>
  </div>
</template>

<style lang="scss" scoped>
  // On desktop the page is exactly one screen tall: the energy cards at the
  // bottom take whatever height the rows above leave. On mobile it scrolls.
  .mainContainer {
    display: flex;
    flex-direction: column;
    height: 100vh;

    @include mobile {
      height: auto;
    }
  }
  .topBarContainer {
    flex: 0 0 auto;
    margin-top: 0.5vh;
  }

  // Change the height here to resize the whole weather card.
  .weatherContainer {
    flex: 0 0 auto;
    height: 18vh;
    margin-top: 0.5vh;

    @include mobile {
      display: none;
    }
  }
  .powerConsumptionContainer {
    flex: 0 0 auto;
    margin-top: 0.5vh;
  }

  .temperatureContainer {
    flex: 0 0 auto;
    margin-top: 0.5vh;
  }

  // On mobile the gate and car share a row, and the PC card and the thermostat each get their own row below.
  .outsideContainer {
    display: flex;
    height: 16vh;
    gap: 0.25vw;
    margin: 0.5vh 0.5vw 0 0.5vw;

    @include mobile {
      flex-wrap: wrap;
      row-gap: 1vh;
      margin-top: 0.5vh;
    }

    .outsideThermostatContainer {
      flex: 1;
      display: flex;
      justify-content: center;
      min-width: 0;

      @include mobile {
        order: 1;
        flex: 0 0 100%;
      }
    }

    .outsideGateContainer {
      flex: 1;
      display: flex;
      justify-content: center;
      min-width: 0;

      @include mobile {
        order: 2;
        flex: 0 0 100%;
      }
    }

    .outsidePcContainer {
      flex: 1;
      display: flex;
      justify-content: center;
      min-width: 0;

      @include mobile {
        order: 3;
        flex: 0 0 100%;
      }
    }

    .outsideCapturContainer {
      flex: 1;
      display: flex;
      justify-content: center;
      min-width: 0;

      @include mobile {
        order: 4;
        flex: 0 0 100%;
      }
    }
  }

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

  .powerConsumptionStatsContainer {
    flex: 1 1 0;
    min-height: 0;
    display: flex;
    gap: 0.25vw;
    margin: 0.5vh 0.5vw 0 0.5vw;
    @include mobile {
      display: none;
    }
  }
</style>
