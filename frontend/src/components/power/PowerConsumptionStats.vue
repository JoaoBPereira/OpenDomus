<script setup lang="ts">
  import { ref } from 'vue';
  import { liveTags } from '../../composables/liveData';
  import { usePolling } from '../../composables/usePolling';
  import type { Tag } from '../../services/api';
  import { dayKey, startOfDay } from '../../utils';
  import { TAG_ENERGY_TOTAL } from '../../constants/tagIds';
  import PowerConsumptionDaily from './PowerConsumptionDaily.vue';
  import { ENERGY_REFRESH, firstOfMonth, getKwh } from './powerEnergy';

  const config = Config;

  const meters = ref<{ tag: Tag; scale: string }[]>([]);
  const homeMonthKwh = ref<number>();

  // Tag configs arrive as JSON strings. undefined: not an energy meter, or a broken config.
  function scaleOf(tag: Tag) {
    try {
      const emeter = (JSON.parse(tag.config) as { Emeter?: { scale?: string } } | null)?.Emeter;
      return emeter && (emeter.scale ?? 'kWh');
    } catch (error) {
      console.error('Failed to parse tag config for tag:', tag, error);
      return undefined;
    }
  }

  usePolling(async () => {
    try {
      if (!liveTags.data.value) await liveTags.refresh();
      const tags = liveTags.data.value ?? [];
      meters.value = tags
        .filter((tag) => tag.displayIn.includes('PowerConsumptionStats'))
        .sort((a, b) => a.id - b.id)
        .flatMap((tag) => {
          const scale = scaleOf(tag);
          return scale ? [{ tag, scale }] : [];
        });

      const homeTag = tags.find((tag) => tag.id === TAG_ENERGY_TOTAL);
      const scale = homeTag && scaleOf(homeTag);
      if (scale) homeMonthKwh.value = await getKwh(TAG_ENERGY_TOTAL, scale, startOfDay(firstOfMonth(dayKey(new Date()))));
    } catch (error) {
      console.error('Error loading the energy meters:', error);
    }
  }, ENERGY_REFRESH);
</script>

<template>
  <div v-for="{ tag, scale } in meters" :key="tag.id" class="meter">
    <PowerConsumptionDaily :name="tag.name" :tag-id="tag.id" :price-kwh="config.priceKwh" :scale="scale" :home-month-kwh="tag.id === TAG_ENERGY_TOTAL ? undefined : homeMonthKwh" />
  </div>
</template>

<style lang="scss" scoped>
  .meter {
    flex: 1;
    min-width: 0;
  }
</style>
