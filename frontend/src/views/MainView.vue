<script setup lang="ts">
  import { provide, ref } from 'vue';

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
  import ChartDialog from '../components/ui/ChartDialog.vue';
  import { liveAutomations, liveDevices, liveTags } from '../composables/liveData';
  import { useMobile } from '../composables/useMobile';
  import { usePolling } from '../composables/usePolling';

  const isMobile = useMobile();
  const chartDialog = ref<InstanceType<typeof ChartDialog>>();

  provide(openChartKey, (...args) => chartDialog.value?.show('line', ...args));
  provide(openChartTimeSeriesKey, (...args) => chartDialog.value?.show('scatter', ...args));

  // The latest value of every tag, for all the cards.
  usePolling(liveTags.refresh, 10000);
  usePolling(() => Promise.all([liveAutomations.refresh(), liveDevices.refresh()]), 30000);
</script>

<template>
  <div class="mainContainer">
    <div class="topBarContainer">
      <TopBar />
    </div>
    <div v-if="!isMobile" class="weatherContainer">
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

    <div v-if="!isMobile" class="powerConsumptionStatsContainer">
      <PowerConsumptionStats />
    </div>

    <ChartDialog ref="chartDialog" />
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

      @include mobile {
        order: 4;
        flex: 0 0 100%;
      }
    }
  }

  .powerConsumptionStatsContainer {
    flex: 1 1 0;
    min-height: 0;
    display: flex;
    gap: 0.25vw;
    margin: 0.5vh 0.5vw 0 0.5vw;
  }
</style>
