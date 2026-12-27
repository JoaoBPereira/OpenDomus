<script setup lang="ts">
  import { computed, ref } from 'vue';

  import Boiler from '../boiler/Boiler.vue';
  import TemperatureFloor from './TemperatureFloor.vue';
  import TemperatureHotWater from './TemperatureHotWater.vue';
  import TemperatureOutside from './TemperatureOutside.vue';
  import { firstRooms, groundRooms, HISTORY_SPAN, readTemperature, type TemperatureReadings } from './temperatureData';
  import { latestFloat, liveTags } from '../../composables/liveData';
  import { usePolling } from '../../composables/usePolling';
  import { getTagValueFloat, type TagValueFloat } from '../../services/api';
  import { TAG_BOILER_WATER_TEMP, TAG_TEMP_HOT_WATER, TAG_TEMP_OUTSIDE } from '../../constants/tagIds';

  const roomSensorIds = [...groundRooms, ...firstRooms].flatMap((room) => (room.tagId ? [room.tagId] : []));
  const sensorIds = [...new Set([...roomSensorIds, TAG_TEMP_OUTSIDE, TAG_TEMP_HOT_WATER, TAG_BOILER_WATER_TEMP])];

  // The last hour of each sensor; null when it failed to load.
  const histories = ref<Record<number, TagValueFloat[] | null>>({});

  usePolling(async () => {
    const now = Date.now();
    const range: [string, string] = [new Date(now - HISTORY_SPAN).toISOString(), new Date(now).toISOString()];
    const results = await Promise.allSettled(sensorIds.map((tagId) => getTagValueFloat(tagId, ...range)));
    histories.value = Object.fromEntries(results.map((result, index) => [sensorIds[index], result.status === 'fulfilled' ? result.value : null]));
  }, 60000);

  const readings = computed<TemperatureReadings>(() => {
    if (liveTags.failed.value) return Object.fromEntries(sensorIds.map((tagId) => [tagId, { error: 'Temperature unavailable. Retrying.' }]));
    if (!liveTags.data.value) return {};
    const now = liveTags.requestedAt.value;
    return Object.fromEntries(sensorIds.map((tagId) => [tagId, readTemperature(latestFloat(tagId), histories.value[tagId], now)]));
  });
</script>

<template>
  <div class="temperatureMain">
    <div class="temperatureFloor">
      <TemperatureFloor :floor="0" :rooms="groundRooms" :readings="readings" />
    </div>
    <div class="temperatureFloor">
      <TemperatureFloor :floor="1" :rooms="firstRooms" :readings="readings" />
    </div>
    <div class="temperatureOutside">
      <TemperatureOutside :reading="readings[TAG_TEMP_OUTSIDE]" />
    </div>
    <div class="temperatureBoiler">
      <Boiler :reading="readings[TAG_BOILER_WATER_TEMP]" />
    </div>
    <div class="temperatureHotWater">
      <TemperatureHotWater :reading="readings[TAG_TEMP_HOT_WATER]" />
    </div>
  </div>
</template>

<style lang="scss" scoped>
  // Desktop: one row. Mobile: floors stacked, then Outside and hot water, then the boiler.
  .temperatureMain {
    display: flex;
    gap: 0.5vw;
    height: 23.5vh;
    margin-left: 0.5vw;
    width: 99vw;
    -webkit-user-select: none;
    -moz-user-select: none;
    -ms-user-select: none;
    user-select: none;

    @include mobile {
      flex-wrap: wrap;
      gap: 0.5vh 0.5vw;
      height: auto;
      margin-left: 2vw;
      width: 96vw;
    }
  }

  .temperatureFloor {
    flex: 3;
    min-width: 0;

    @include mobile {
      flex: 0 0 100%;
    }
  }

  .temperatureOutside {
    flex: 1;
    min-width: 0;
  }

  .temperatureBoiler {
    flex: 4;
    min-width: 0;

    @include mobile {
      order: 3;
      flex: 0 0 100%;
      height: 30vh;
    }
  }

  .temperatureHotWater {
    flex: 1;
    display: flex;
    justify-content: center;
    align-items: center;
    min-width: 0;
  }
</style>
