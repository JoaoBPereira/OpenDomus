<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, ref } from 'vue';

  import { createAutomation, deleteAutomation, getAutomations, getDevices, getLatestTagValueFloat, getTags, setTargetTemperature, updateAutomation } from '../../services/api';
  import { overrideAutomation, overrideAutomationOf, overrideOf, readOverrides, scheduleOf, type Overrides } from './schedule';

  const props = defineProps<{ name: string; targetTagId: number; currentTempTagId: number; heatingTagId: number; enabledTagId: number }>();

  const EMPTY = '—';
  const TIME_ZONE = 'Europe/Lisbon';
  const STEP = 0.5;
  const BLUE = [123, 123, 255];
  const GREY = [152, 152, 162];
  const RED = [240, 96, 44];
  // Temperatures of the three colors above
  const COOL = 10;
  const NEUTRAL = 19.5;
  const HOT = 25;

  const current = ref<number>();
  const target = ref<number>();
  const heating = ref(false);
  const disabled = ref(false);
  // Locked until asked otherwise, so a stray tap changes nothing.
  const locked = ref(true);
  const blocked = computed(() => disabled.value || locked.value);
  const hourNow = ref<number>();
  // The target of each hour of today, and of the first one of tomorrow
  const schedule = ref<(number | null)[]>(Array(25).fill(null));
  const overrides = ref<Overrides>({});
  const valuesFailed = ref(false);
  const scheduleFailed = ref(false);
  const saveFailed = ref(false);

  // The thermostat is the device of the target tag, and its temperature is the temperature tag of that device.
  const deviceId = ref<number>();
  let deviceHost = '';
  // The backend reads the thermostat again a few seconds after a change.
  const REFRESH_AFTER_SAVE = 6000;
  const LOCK_AFTER = 30000;
  let lockTimer: number | undefined;
  let intervalId: number | undefined;
  let targetTimer: number | undefined;
  let refreshTimer: number | undefined;
  let queue = Promise.resolve();
  let saving = 0;
  let sliding = false;
  let edits = 0;

  // ── Scale ───────────────────────────────────────────────────────────────
  const min = COOL;
  const max = HOT;
  const ticks = Array.from({ length: 6 }, (_, index) => min + (index * (max - min)) / 5);

  const percent = (temperature: number) => Math.min(Math.max(((temperature - min) / (max - min)) * 100, 0), 100);

  function tempColor(temperature: number) {
    const [from, to, amount] = temperature < NEUTRAL ? [BLUE, GREY, (temperature - COOL) / (NEUTRAL - COOL)] : [GREY, RED, (temperature - NEUTRAL) / (HOT - NEUTRAL)];
    const share = Math.min(Math.max(amount, 0), 1);
    return `rgb(${from.map((channel, index) => Math.round(channel + (to[index] - channel) * share)).join(', ')})`;
  }

  // ── Readings ────────────────────────────────────────────────────────────
  const format = (temperature?: number) => temperature?.toFixed(1) ?? EMPTY;
  const colorStyle = (temperature?: number) => (temperature === undefined ? {} : { color: tempColor(temperature) });

  const difference = computed(() => {
    if (current.value === undefined || target.value === undefined) return undefined;
    const value = Math.round((current.value - target.value) * 10) / 10;
    const sign = value < 0 ? '−' : value > 0 ? '+' : '';
    return { text: `${sign}${Math.abs(value).toFixed(1)}° vs target`, below: value < 0, above: value > 0 };
  });

  // The gradient spans the whole bar, so the fill only uncovers it up to the target.
  const fillStyle = computed(() => {
    const width = target.value === undefined ? 0 : percent(target.value);
    return {
      width: `${width}%`,
      backgroundImage: `linear-gradient(90deg, ${tempColor(min)}, ${tempColor(NEUTRAL)} ${percent(NEUTRAL)}%, ${tempColor(max)})`,
      backgroundSize: `${width ? 10000 / width : 100}% 100%`,
    };
  });

  const hours = computed(() => schedule.value.slice(0, 24).map((temperature, hour) => overrides.value[hour] ?? temperature));
  const canToggle = (hour: number) => !blocked.value && hourNow.value !== undefined && hour >= hourNow.value && schedule.value[hour] !== null;
  const hourLabel = (hour: number, temperature: number | null) => `${pad(hour)}:00 -> ${pad(hour + 1)}:00\n${temperature === null ? 'not set' : `${temperature}°`}${hour in overrides.value ? ', changed by hand' : ''}`;
  const pad = (hour: number) => hour.toString().padStart(2, '0');

  // ── Loading and saving ──────────────────────────────────────────────────
  // A tag without a value yet answers 0 in 1970.
  async function latestValue(tagId: number) {
    const json = await getLatestTagValueFloat(tagId);
    return Date.parse(json.time) > 0 ? json.value : undefined;
  }

  async function findDevice() {
    if (deviceId.value !== undefined) return;
    const [tags, devices] = await Promise.all([getTags(), getDevices()]);
    const id = tags.find((tag) => tag.id === props.targetTagId)?.deviceId;
    deviceHost = devices.find((device) => device.id === id)?.url ?? '';
    deviceId.value = id;
  }

  // An answer older than the last edit would undo it on screen.
  const outdated = (editsBefore: number) => editsBefore !== edits || saving > 0 || sliding || targetTimer !== undefined;

  async function loadValues() {
    const editsBefore = edits;
    try {
      const [latestTarget, latestHeating, latestTemperature, latestEnabled] = await Promise.all([
        latestValue(props.targetTagId),
        latestValue(props.heatingTagId),
        latestValue(props.currentTempTagId),
        latestValue(props.enabledTagId),
      ]);
      valuesFailed.value = false;
      heating.value = Boolean(latestHeating);
      current.value = latestTemperature;
      // Without a value yet the card keeps its normal look.
      disabled.value = latestEnabled !== undefined && !latestEnabled;
      // A blocked slider no longer reports its release.
      if (disabled.value) sliding = false;
      if (!outdated(editsBefore)) target.value = latestTarget;
    } catch {
      valuesFailed.value = true;
    }
  }

  // The schedule is the one of the automations that set the target.
  async function loadSchedule() {
    const editsBefore = edits;
    try {
      const automations = await getAutomations();
      scheduleFailed.value = false;
      if (outdated(editsBefore)) return;
      const now = new Date();
      const today = new Date(now.toLocaleDateString('en-CA', { timeZone: TIME_ZONE }));
      const tomorrow = new Date(today.getTime() + 24 * 60 * 60 * 1000);
      schedule.value = [...scheduleOf(automations, deviceHost, today), scheduleOf(automations, deviceHost, tomorrow)[0]];
      overrides.value = readOverrides(overrideAutomationOf(automations, deviceHost), deviceHost, now, hourOf(now));
    } catch {
      scheduleFailed.value = true;
    }
  }

  const hourOf = (date: Date) => Number(date.toLocaleTimeString('en-GB', { hour: '2-digit', timeZone: TIME_ZONE }));

  async function load() {
    hourNow.value = hourOf(new Date());
    try {
      await findDevice();
    } catch {
      valuesFailed.value = true;
      return;
    }
    await Promise.all([loadValues(), loadSchedule()]);
  }

  // Sends the edits one after the other, then shows what the thermostat really has.
  function save(request: () => Promise<unknown>) {
    saving++;
    queue = queue
      .then(request)
      .then(() => {
        clearTimeout(refreshTimer);
        refreshTimer = window.setTimeout(load, REFRESH_AFTER_SAVE);
      })
      .catch(() => {
        saveFailed.value = true;
      })
      .then(() => {
        saving--;
        if (!saving) return load();
      });
  }

  function saveTarget() {
    if (!targetTimer) return;
    clearTimeout(targetTimer);
    targetTimer = undefined;
    const temperature = target.value!;
    save(() => setTargetTemperature(deviceId.value!, temperature));
  }

  // Every change starts the wait again, and a slide is never cut short.
  function unlock() {
    locked.value = false;
    clearTimeout(lockTimer);
    lockTimer = window.setTimeout(() => (sliding ? unlock() : lock()), LOCK_AFTER);
  }

  function lock() {
    locked.value = true;
    clearTimeout(lockTimer);
  }

  function editTarget(temperature: number) {
    unlock();
    edits++;
    saveFailed.value = false;
    target.value = Math.min(Math.max(temperature, min), max);
    clearTimeout(targetTimer);
    targetTimer = undefined;
  }

  // Quick taps are sent as one change.
  function saveTargetSoon() {
    clearTimeout(targetTimer);
    targetTimer = window.setTimeout(saveTarget, 600);
  }

  function changeTarget(step: number) {
    if (deviceId.value === undefined || target.value === undefined) return;
    editTarget(target.value + step);
    saveTargetSoon();
  }

  // Sliding only changes the target on screen; it is sent after the release.
  function slideTarget(event: Event) {
    sliding = true;
    editTarget(Number((event.target as HTMLInputElement).value));
  }

  function endSlide() {
    if (!sliding) return;
    sliding = false;
    saveTargetSoon();
  }

  // Overrides the hour, or gives it back to the schedule when there is no target. The automations are
  // read again first, as another screen may have changed the overrides or one may have just ended.
  async function saveOverride(hour: number, override?: number) {
    const now = new Date();
    const thisHour = hourOf(now);
    if (hour < thisHour) return;
    const saved = overrideAutomationOf(await getAutomations(), deviceHost);
    const wanted = readOverrides(saved, deviceHost, now, thisHour);
    if (override === undefined) delete wanted[hour];
    else wanted[hour] = override;
    if (Object.keys(wanted).length) {
      const automation = overrideAutomation(wanted, schedule.value, deviceHost, now, thisHour);
      await (saved ? updateAutomation(saved.id, automation) : createAutomation(automation));
    } else if (saved) {
      await deleteAutomation(saved.id);
    }
    // The automation only starts the override; this also ends it, and shows the new target at once.
    if (hour === thisHour) await setTargetTemperature(deviceId.value!, override ?? schedule.value[hour]!);
  }

  function toggleHour(hour: number) {
    if (!canToggle(hour)) return;
    unlock();
    saveTarget();
    edits++;
    saveFailed.value = false;
    const override = hour in overrides.value ? undefined : overrideOf(schedule.value[hour]!);
    if (override === undefined) delete overrides.value[hour];
    else overrides.value[hour] = override;
    save(() => saveOverride(hour, override));
  }

  onMounted(() => {
    load();
    intervalId = window.setInterval(load, 30000);
  });

  onBeforeUnmount(() => {
    clearInterval(intervalId);
    clearTimeout(refreshTimer);
    clearTimeout(lockTimer);
    saveTarget();
  });
</script>

<template>
  <section class="thermostat" :class="{ disabled }" :aria-label="disabled ? 'Thermostat, disabled' : 'Thermostat'">
    <header>
      <div>
        <h2>{{ name }}</h2>
        <p class="message" role="status">
          <template v-if="saveFailed">Change not saved</template>
          <template v-else-if="valuesFailed || scheduleFailed">Offline</template>
        </p>
      </div>

      <svg class="flame" :class="{ heating }" viewBox="0 0 24 24" role="img" :aria-label="heating ? 'Heating' : 'Not heating'">
        <path d="M8.5 14.5A2.5 2.5 0 0 0 11 12c0-1.38-.5-2-1-3-1.072-2.143-.224-4.054 2-6 .5 2.5 2 4.9 4 6.5 2 1.6 3 3.5 3 5.5a7 7 0 1 1-14 0c0-1.153.433-2.294 1-3a2.5 2.5 0 0 0 2.5 2.5z" />
      </svg>

      <div class="current">
        <span class="label">Current</span>
        <span class="reading" :style="colorStyle(current)">{{ format(current) }}<sup>°</sup></span>
        <span v-if="difference" class="difference" :class="{ below: difference.below, above: difference.above }">{{ difference.text }}</span>
      </div>

      <button type="button" class="lock" :class="{ unlocked: !locked }" :disabled="disabled" :title="locked ? 'Unlock' : 'Lock'" :aria-label="locked ? 'Unlock the controls' : 'Lock the controls'" @click="locked ? unlock() : lock()">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <rect x="5" y="11" width="14" height="10" rx="2" />
          <path :d="locked ? 'M8 11V7a4 4 0 0 1 8 0v4' : 'M8 11V7a4 4 0 0 1 7.8-1.2'" />
        </svg>
      </button>
    </header>

    <div class="target">
      <button type="button" class="step" aria-label="Lower the target" :disabled="blocked || deviceId === undefined || target === undefined || target <= min" @click="changeTarget(-STEP)">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12h14" /></svg>
      </button>

      <div class="gauge">
        <span class="reading" aria-live="polite" aria-label="Target" :style="colorStyle(target)">{{ format(target) }}<sup>°</sup></span>
        <div class="bar">
          <div class="fill" :style="fillStyle" />
          <!-- There is no change event when the slide ends where it started, so the release counts too. -->
          <input
            type="range"
            class="slider"
            aria-label="Target temperature"
            :min="min"
            :max="max"
            :step="STEP"
            :value="target ?? min"
            :disabled="blocked || deviceId === undefined || target === undefined"
            @input="slideTarget"
            @change="endSlide"
            @pointerup="endSlide"
            @pointercancel="endSlide"
          />
          <div v-if="target !== undefined" class="marker" :style="{ left: `${percent(target)}%`, background: tempColor(target) }" />
        </div>
        <div class="ticks" aria-hidden="true">
          <span v-for="tick in ticks" :key="tick">{{ tick }}</span>
        </div>
      </div>

      <button type="button" class="step" aria-label="Raise the target" :disabled="blocked || deviceId === undefined || target === undefined || target >= max" @click="changeTarget(STEP)">
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 12h14M12 5v14" /></svg>
      </button>
    </div>

    <div>
      <div class="schedule" role="group" aria-label="Today's schedule">
        <button
          v-for="(temperature, hour) in hours"
          :key="hour"
          type="button"
          class="hour"
          :class="{ now: hour === hourNow, overridden: hour in overrides }"
          :disabled="!canToggle(hour)"
          :title="hourLabel(hour, temperature)"
          :aria-label="hourLabel(hour, temperature)"
          :aria-pressed="hour in overrides"
          :aria-current="hour === hourNow ? 'time' : undefined"
          @click="toggleHour(hour)"
        >
          <span v-if="temperature !== null" class="active" :style="{ height: `${percent(temperature)}%`, color: tempColor(temperature) }" />
          <span v-else class="off" />
        </button>
        <div class="levelArea" aria-hidden="true">
          <div v-if="target !== undefined" class="level" :style="{ bottom: `${percent(target)}%` }" />
        </div>
      </div>
      <div class="ticks" aria-hidden="true">
        <span v-for="index in 9" :key="index">{{ pad((index - 1) * 3) }}</span>
      </div>
    </div>
  </section>
</template>

<style lang="scss" scoped>
  $card-bg: #101013;
  $card-bg-disabled: #2b2b31;
  $text: #f4f4f8;
  $muted: #8c93a6;
  $track: #1f2027;
  $slot: #18181d;
  $border: #34343c;
  $blue: #9a9aff;
  $orange: #f0803c;

  // ── Card ──────────────────────────────────────────────────────────────
  // On desktop everything scales with the height of the row. On mobile the card takes the height it needs.
  .thermostat {
    display: flex;
    flex-direction: column;
    justify-content: space-between;
    width: 24.4vw;
    min-height: 0;
    padding: 1vh 1.2vw;
    border: 0.08vw solid #25252b;
    border-radius: 0.8vw;
    background: $card-bg;
    color: $text;
    font-family: 'Seven Segment', sans-serif;
    container-type: size;
    box-sizing: border-box;
    user-select: none;
    transition: background 0.4s ease;

    &.disabled {
      background: $card-bg-disabled;

      > * {
        filter: grayscale(1);
        opacity: 0.45;
      }
    }

    @include mobile {
      gap: 20px;
      width: 96vw;
      padding: 16px;
      border-width: 0.1vh;
      border-radius: 1vh;
      container-type: inline-size;
    }
  }

  header {
    display: grid;
    grid-template-columns: 1fr auto 1fr auto;
    align-items: start;
    gap: 8px;
  }

  h2 {
    margin: 0;
    font-size: 1.4vh;
    letter-spacing: 0.25em;
    text-transform: uppercase;
  }

  .message {
    margin: 3cqh 0 0;
    color: $orange;
    font-size: 7cqh;

    @include mobile {
      margin-top: 6px;
      font-size: 12px;
    }
  }

  .flame {
    height: 20cqh;
    fill: none;
    stroke: #4a4b55;
    stroke-width: 2;
    stroke-linecap: round;
    stroke-linejoin: round;
    transition:
      stroke 0.4s ease,
      filter 0.4s ease;

    @include mobile {
      height: 36px;
      margin-top: 8px;
    }

    &.heating {
      fill: rgba($orange, 0.25);
      stroke: $orange;
      filter: drop-shadow(0 0 8px rgba($orange, 0.8));
    }
  }

  .reading {
    line-height: 1;
    white-space: nowrap;

    sup {
      color: $text;
      font-size: 0.4em;
      vertical-align: top;
    }
  }

  .current {
    // Desktop: label and difference stacked beside the reading. Mobile: one column.
    display: grid;
    grid-template-columns: auto auto;
    justify-content: end;
    justify-items: end;
    align-items: center;
    column-gap: 2cqw;

    .reading {
      grid-area: 1 / 2 / 3 / 3;
      font-size: 20cqh;
    }

    @include mobile {
      grid-template-columns: auto;
      row-gap: 6px;

      .reading {
        grid-area: auto;
        font-size: 32px;
      }
    }
  }

  .label {
    color: $muted;
    font-size: 7cqh;
    letter-spacing: 0.2em;
    text-transform: uppercase;

    @include mobile {
      font-size: 11px;
    }
  }

  .difference {
    color: $muted;
    font-size: 7.5cqh;
    white-space: nowrap;

    @include mobile {
      font-size: 13px;
    }

    &.below {
      color: $blue;
    }

    &.above {
      color: $orange;
    }
  }

  // ── Target ────────────────────────────────────────────────────────────
  .target {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 4cqw;
  }

  button {
    margin: 0;
    padding: 0;
    color: inherit;
    font: inherit;
    cursor: pointer;
    touch-action: manipulation;

    &:disabled {
      cursor: default;
    }

    &:focus-visible {
      outline: 2px solid #ffffff;
      outline-offset: 2px;
    }
  }

  .lock {
    position: relative;
    border: 0;
    background: none;
    color: $muted;

    &.unlocked {
      color: $orange;
    }

    // A larger touch area than the icon.
    &::after {
      content: '';
      position: absolute;
      inset: -10px;
    }

    svg {
      display: block;
      height: 16cqh;
      fill: none;
      stroke: currentColor;
      stroke-width: 2;
      stroke-linecap: round;

      @include mobile {
        height: 24px;
      }
    }
  }

  .step {
    // 56px is a comfortable touch target; a short row leaves less.
    flex: 0 0 auto;
    width: min(56px, 42cqh);
    height: min(56px, 42cqh);
    border: 1px solid $border;
    border-radius: 25%;
    background: $slot;

    @include mobile {
      width: 56px;
      height: 56px;
    }

    &:active:not(:disabled) {
      background: $track;
    }

    &:disabled {
      opacity: 0.4;
    }

    svg {
      display: block;
      width: 40%;
      margin: auto;
      fill: none;
      stroke: currentColor;
      stroke-width: 2;
      stroke-linecap: round;
    }
  }

  .gauge {
    flex: 1;
    min-width: 0;
    text-align: center;

    .reading {
      display: block;
      font-size: 22cqh;

      @include mobile {
        font-size: 44px;
      }
    }
  }

  .bar {
    position: relative;
    height: 6cqh;
    margin-top: 2.5cqh;
    border-radius: 99px;
    background: $track;

    @include mobile {
      height: 14px;
      margin-top: 12px;
    }
  }

  .fill {
    height: 100%;
    border-radius: 99px;
    background-repeat: no-repeat;
    box-shadow: 0 0 8px rgba($muted, 0.35);
  }

  // Invisible slider over the bar. It is one thumb wider than the bar, so the thumb is centered on the marker.
  .slider {
    $thumb: 28px;

    position: absolute;
    top: 50%;
    left: calc(#{$thumb} / -2);
    width: calc(100% + #{$thumb});
    height: 32px;
    margin: 0;
    opacity: 0;
    transform: translateY(-50%);
    cursor: pointer;
    touch-action: pan-y;

    &:disabled {
      cursor: default;
    }

    &:focus-visible + .marker {
      outline: 2px solid #ffffff;
    }

    @mixin thumb {
      width: $thumb;
      height: 32px;
      border: 0;
      appearance: none;
    }

    &,
    &::-webkit-slider-runnable-track {
      appearance: none;
    }

    &::-webkit-slider-thumb {
      @include thumb;
    }

    &::-moz-range-thumb {
      @include thumb;
    }
  }

  .marker {
    pointer-events: none;
    position: absolute;
    top: 50%;
    height: 130%;
    aspect-ratio: 1;
    border: 3px solid $card-bg;
    border-radius: 50%;
    transform: translate(-50%, -50%);
  }

  .ticks {
    display: flex;
    justify-content: space-between;
    margin-top: 2cqh;
    color: $muted;
    font-size: 7cqh;
    line-height: 1;

    @include mobile {
      margin-top: 8px;
      font-size: 11px;
    }
  }

  // ── Schedule ──────────────────────────────────────────────────────────
  .schedule {
    position: relative;
    display: flex;
    gap: 0.5cqw;
    height: 25cqh;

    @include mobile {
      height: 72px;
    }
  }

  .hour {
    position: relative;
    flex: 1;
    display: flex;
    align-items: flex-end;
    justify-content: center;
    min-width: 0;
    padding: 2px;
    border: 1px solid transparent;
    border-radius: 4px;
    background: $slot;

    &.now {
      border-color: #b9bac2;
      background: $track;
    }
  }

  .active {
    width: 100%;
    min-height: 3px;
    border-radius: 2px;
    background: currentColor;
    box-shadow: 0 0 5px -1px currentColor;
  }

  // A dot over the hours set by hand
  .overridden::before {
    content: '';
    position: absolute;
    top: 3px;
    left: 50%;
    width: 4px;
    height: 4px;
    border-radius: 50%;
    background: $text;
    transform: translateX(-50%);
  }

  .off {
    width: 100%;
    height: 2px;
    border-radius: 1px;
    background: #2b2c34;
  }

  // Same inner height as the bars (border and padding of an hour), so the line meets their tops.
  .levelArea {
    position: absolute;
    inset: 3px 0;
    pointer-events: none;
  }

  .level {
    position: absolute;
    left: 0;
    right: 0;
    border-top: 1px dashed rgba($text, 0.45);
  }
</style>
