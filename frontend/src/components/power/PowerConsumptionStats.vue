<script setup lang="ts">
  import { onBeforeUnmount, onMounted, ref } from 'vue';
  import { getTags, type Tag } from '../../services/api';
  import { TAG_ENERGY_TOTAL } from '../../constants/tagIds';
  import PowerConsumptionDaily from './PowerConsumptionDaily.vue';
  import { ENERGY_REFRESH, getKwh, startOfMonth } from './powerEnergy';

  const config = Config;

  const meters = ref<{ tag: Tag; scale: string }[]>([]);
  const homeMonthKwh = ref<number>();

  let intervalId: number | undefined;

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

  const fetchData = async () => {
    try {
      const tags = await getTags();
      meters.value = tags
        .filter((tag) => tag.displayIn.includes('PowerConsumptionStats'))
        .sort((a, b) => a.id - b.id)
        .flatMap((tag) => {
          const scale = scaleOf(tag);
          return scale ? [{ tag, scale }] : [];
        });

      const homeTag = tags.find((tag) => tag.id === TAG_ENERGY_TOTAL);
      const scale = homeTag && scaleOf(homeTag);
      if (scale) homeMonthKwh.value = await getKwh(TAG_ENERGY_TOTAL, scale, startOfMonth());
    } catch (error) {
      console.error('Error loading the energy meters:', error);
    }
  };

  onMounted(() => {
    void fetchData();
    intervalId = window.setInterval(fetchData, ENERGY_REFRESH);
  });

  onBeforeUnmount(() => clearInterval(intervalId));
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
