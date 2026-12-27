<script setup lang="ts">
  import { computed, ref, watch } from 'vue';

  import { getTagValueFloatChanges } from '../../services/api';
  import { addDays, dayKey, formatDate, formatDateTime, TIME_ZONE } from '../../utils';
  import Modal from './Modal.vue';

  const props = defineProps<{
    open: boolean;
    title: string;
    tagId: number;
    // The two lines of each entry.
    describe: (value: number) => { title: string; subtitle: string };
  }>();

  const emit = defineEmits<{
    (e: 'close'): void;
  }>();

  interface HistoryItem {
    value: number;
    date: Date;
  }

  const formatTime = (d: Date) => d.toLocaleTimeString('en-US', { timeZone: TIME_ZONE, hour: '2-digit', minute: '2-digit', second: '2-digit', hourCycle: 'h23' });

  const range = ref(24);
  const items = ref<HistoryItem[]>([]);
  const lastUpdate = ref<Date>();
  const failed = ref(false);

  let latestRequest = 0;

  // A slower answer to an older request is ignored.
  const load = async () => {
    const request = ++latestRequest;
    const to = new Date();
    const from = new Date();
    from.setHours(from.getHours() - range.value);

    try {
      const json = await getTagValueFloatChanges(props.tagId, from.toISOString(), to.toISOString());
      if (request !== latestRequest) return;
      const values = json.map((element) => ({ value: element.value, date: new Date(element.time) })).sort((a, b) => a.date.getTime() - b.date.getTime());
      // The last reading comes even when it repeats the state: it is only for the title.
      items.value = values.filter((item, index) => index === 0 || item.value !== values[index - 1].value);
      lastUpdate.value = values.at(-1)?.date;
      failed.value = false;
    } catch (error) {
      if (request !== latestRequest) return;
      console.error('Error loading the state history:', error);
      items.value = [];
      lastUpdate.value = undefined;
      failed.value = true;
    }
  };

  watch(
    () => props.open,
    (open) => {
      if (open) void load();
    },
  );

  const fullTitle = computed(() => (lastUpdate.value ? `${props.title} - Last Update: ${formatDateTime(lastUpdate.value)}` : props.title));

  // Newest first, one group per day.
  const groups = computed(() => {
    const todayKey = dayKey(new Date());
    const yesterdayKey = addDays(todayKey, -1);

    const list: { key: string; label: string; items: HistoryItem[] }[] = [];
    for (const item of [...items.value].reverse()) {
      const key = dayKey(item.date);
      let group = list.at(-1);
      if (group?.key !== key) {
        const prefix = key === todayKey ? 'Today' : key === yesterdayKey ? 'Yesterday' : item.date.toLocaleDateString('en-US', { timeZone: TIME_ZONE, weekday: 'long' });
        group = { key, label: `${prefix} · ${formatDate(item.date)}`, items: [] };
        list.push(group);
      }
      group.items.push(item);
    }
    return list;
  });
</script>

<template>
  <!-- Teleported so the dialog does not take the font and size containment of the card that opens it. -->
  <Teleport to="body">
    <Modal :open="open" :title="fullTitle" @close="emit('close')">
      <div class="history">
        <label class="range-label">
          Time Range
          <select v-model.number="range" class="range-select" @change="load">
            <option :value="24">24 Hours</option>
            <option :value="48">48 Hours</option>
            <option :value="168">7 Days</option>
            <option :value="720">1 Month</option>
          </select>
        </label>
        <p v-if="failed" class="message" role="alert">Error loading the history.</p>
        <div class="timeline">
          <div v-for="group in groups" :key="group.key" class="timeline-group">
            <div class="timeline-day">{{ group.label }}</div>
            <div v-for="item in group.items" :key="item.date.toISOString()" class="timeline-item">
              <div class="timeline-time">{{ formatTime(item.date) }}</div>
              <div class="timeline-marker">
                <div class="timeline-icon"><slot name="icon" :value="item.value" /></div>
              </div>
              <div class="timeline-content">
                <div class="timeline-title">{{ describe(item.value).title }}</div>
                <div class="timeline-subtitle">{{ describe(item.value).subtitle }}</div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </Modal>
  </Teleport>
</template>

<style lang="scss" scoped>
  .range-label {
    display: inline-flex;
    flex-direction: column;
    gap: 6px;
    color: #ffffff;
    font-size: 0.85rem;
    align-self: flex-start;
    padding-left: 1vw;
  }

  .range-select {
    background: #111111;
    color: #ffffff;
    border: 1px solid #444444;
    border-radius: 4px;
    padding: 6px 8px;
  }

  .history {
    display: flex;
    flex-direction: column;
    height: 100%;
  }

  .timeline {
    flex: 1;
    min-height: 0;
    padding: 12px 1vw;
    color: #ffffff;
    overflow-y: auto;
  }

  .timeline-group {
    margin-bottom: 16px;
  }

  .timeline-day {
    font-size: 0.95rem;
    color: #dddddd;
    margin-bottom: 12px;
  }

  .timeline-item {
    display: flex;
    align-items: flex-start;
    gap: 12px;
    position: relative;
    min-height: 56px;
  }

  .timeline-time {
    width: 90px;
    text-align: right;
    font-size: 0.8rem;
    color: #aaaaaa;
    padding-top: 10px;
  }

  .timeline-marker {
    position: relative;
    display: flex;
    justify-content: center;
    width: 36px;
    align-self: stretch;
  }

  .timeline-item:not(:last-child) .timeline-marker::after {
    content: '';
    position: absolute;
    top: 36px;
    bottom: 0;
    left: 50%;
    width: 1px;
    background: #444444;
  }

  .timeline-icon {
    width: 36px;
    height: 36px;
    border-radius: 50%;
    display: flex;
    align-items: center;
    justify-content: center;
    background: #2a2a30;
  }

  .timeline-content {
    padding-top: 4px;
  }

  .timeline-title {
    font-size: 0.95rem;
  }

  .timeline-subtitle {
    font-size: 0.75rem;
    color: #aaaaaa;
    margin-top: 2px;
  }

  .message {
    padding: 0 1vw;
    color: #ffffff;
  }
</style>
