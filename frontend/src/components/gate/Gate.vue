<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue';

  import { getLatestTagValueFloat } from '../../services/api';
  import StateHistory from '../ui/StateHistory.vue';
  import { formatDateTime } from '../../utils';
  import { TAG_GATE } from '../../constants/tagIds';

  const gateOpen = ref<{ value: number; timestamp: string }>();
  // Transitions are enabled only after the first reading, so the page doesn't load with the gate swinging.
  const animated = ref(false);
  const historyOpen = ref(false);

  let intervalId: number | undefined;

  const isOpen = computed(() => gateOpen.value !== undefined && gateOpen.value.value !== 0);
  const statusText = computed(() => {
    if (!gateOpen.value) return '\u2014';
    return isOpen.value ? 'Open' : 'Closed';
  });
  const lastChange = computed(() => {
    if (!gateOpen.value) return 'Gate';
    return `Gate ${statusText.value.toLowerCase()} since ${formatDateTime(new Date(gateOpen.value.timestamp))}`;
  });

  const fetchData = async () => {
    try {
      const json = await getLatestTagValueFloat(TAG_GATE);
      if (!json) return;
      gateOpen.value = { value: json.value, timestamp: json.timestamp ?? json.time };
    } catch (error) {
      console.error('Error loading the gate state:', error);
      return;
    }
    if (!animated.value) {
      await nextTick();
      requestAnimationFrame(() => {
        animated.value = true;
      });
    }
  };

  const describeState = (value: number) => ({ title: `Door \u2192 ${value === 0 ? 'Closed' : 'Open'}`, subtitle: 'Gate Sensor' });

  onMounted(() => {
    void fetchData();
    intervalId = window.setInterval(fetchData, 10000);
  });

  onBeforeUnmount(() => {
    if (intervalId) {
      clearInterval(intervalId);
    }
  });
</script>

<template>
  <div class="gateMain">
    <button type="button" class="gateCard" :class="{ open: isOpen, animated }" :title="lastChange" :aria-label="`${lastChange}. Show gate history`" @click="historyOpen = true">
      <h2>Gate</h2>

      <span class="display">
        <span class="scene">
          <span class="floor">
            <span class="road" />
            <span class="glow closedGlow" />
            <span class="glow openGlow" />
          </span>

          <span class="pillar left">
            <span class="lamp" />
            <span class="cap" />
          </span>
          <span class="pillar right">
            <span class="lamp" />
            <span class="cap" />
          </span>

          <span class="gate">
            <span class="leaf left" />
            <span class="leaf right" />
            <span class="lock">
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <rect x="5" y="11" width="14" height="10" rx="2" />
                <path d="M8 11V8a4 4 0 0 1 8 0v3" />
              </svg>
            </span>
          </span>

          <span class="status">
            <span class="statusDot" />
            {{ statusText }}
          </span>
        </span>
      </span>
    </button>

    <StateHistory :open="historyOpen" title="Gate" :tag-id="TAG_GATE" :describe="describeState" @close="historyOpen = false">
      <template #icon="{ value }"><span class="historyIcon" :class="value === 0 ? 'closed' : 'open'" /></template>
    </StateHistory>
  </div>
</template>

<style lang="scss" scoped>
  .historyIcon {
    display: flex;
    align-items: center;
    justify-content: center;
    width: 100%;
    height: 100%;
    border-radius: 50%;

    &::before {
      content: '';
      width: 14px;
      height: 14px;
      box-sizing: border-box;
    }

    &.closed {
      background: #3a3a3a;

      &::before {
        background: #d0d0d0;
      }
    }

    &.open {
      background: #4a3d10;

      &::before {
        border: 2px solid #f5c518;
      }
    }
  }

  // ── Gate card ─────────────────────────────────────────────────────────
  $card-bg: #101013;
  $text: #f4f4f8;
  $closed: #6b9bff;
  $closed-lamp: #b3c0ff;
  $open: #f0a04b;
  $open-lamp: #f7c867;
  $stone: #2a2b31;
  $stone-light: #3c3d45;
  $swing: 1.6s cubic-bezier(0.45, 0, 0.25, 1);

  .gateMain {
    position: relative;
    width: 24.4vw;
    min-height: 0;

    @include mobile {
      width: 96vw;
    }
  }

  // Same padding and title style as the Power and Devices cards.
  .gateCard {
    display: flex;
    flex-direction: column;
    gap: 0.6vh;
    width: 100%;
    height: 100%;
    min-height: 0;
    margin: 0;
    padding: 1.2vh 1.2vw;
    border: 0.08vw solid #25252b;
    border-radius: 0.8vw;
    background: $card-bg;
    color: $text;
    font-family: 'Seven Segment', sans-serif;
    container-type: inline-size;
    box-sizing: border-box;
    cursor: pointer;

    @include mobile {
      padding: 1vh 3vw;
      border-width: 0.1vh;
      border-radius: 1vh;
    }

    &:focus-visible {
      outline: 0.15vw solid #ffffff;
      outline-offset: 0.2vw;
    }

    h2 {
      align-self: flex-start;
      flex-shrink: 0;
      margin: 0;
      font-size: 1.4vh;
      letter-spacing: 0.25em;
      text-transform: uppercase;
    }
  }

  // ── Scene ─────────────────────────────────────────────────────────────
  .display {
    display: flex;
    flex: 1;
    align-items: center;
    justify-content: center;
    width: 100%;
    min-height: 0;
    aspect-ratio: 480 / 286;
    container-type: size;
  }

  // Keep the complete scene inside the available space in both dimensions.
  .scene {
    position: relative;
    width: min(88cqw, calc(100cqh * 480 / 325));
    aspect-ratio: 480 / 325;
    container-type: inline-size;

    @include mobile {
      width: min(96cqw, calc(100cqh * 480 / 325));
    }
  }

  .floor {
    position: absolute;
    top: 80%;
    bottom: 0;
    left: 0.5%;
    right: 0.5%;
    overflow: hidden;
    background: #16171c;
    border-top: 0.1cqw solid #2c2d34;
  }

  .road {
    position: absolute;
    inset: 0;
    background: #1d1f27;
    clip-path: polygon(19% 0, 81% 0, 86% 100%, 14% 100%);
  }

  // Two glows cross-fade, since gradients can't transition between colours.
  .glow {
    position: absolute;
    inset: 0;
    transition: opacity $swing;
  }

  .closedGlow {
    background: radial-gradient(ellipse 45% 100% at 50% 0, rgba(107, 155, 255, 0.35), transparent);
  }

  .openGlow {
    background: radial-gradient(ellipse 45% 100% at 50% 0, rgba(240, 160, 75, 0.4), transparent);
    opacity: 0;
  }

  .open {
    .closedGlow {
      opacity: 0;
    }
    .openGlow {
      opacity: 1;
    }
  }

  // ── Pillars ───────────────────────────────────────────────────────────
  .pillar {
    position: absolute;
    top: 11%;
    bottom: 20%;
    width: 7.5%;
    border: 0.1cqw solid #55565f;
    background: linear-gradient(90deg, $stone-light, $stone 60%);
    box-sizing: border-box;

    &.left {
      left: 5%;
    }
    &.right {
      right: 5%;
    }

    // The joint line halfway down.
    &::after {
      content: '';
      position: absolute;
      top: 61%;
      left: 0;
      right: 0;
      border-top: 0.1cqw solid #55565f;
    }
  }

  .cap {
    position: absolute;
    bottom: 100%;
    left: -22%;
    right: -22%;
    height: 4.6%;
    min-height: 1.4cqw;
    border: 0.1cqw solid #6a6b75;
    border-radius: 0.3cqw;
    background: linear-gradient($stone-light, $stone);
  }

  .lamp {
    position: absolute;
    bottom: calc(100% + 1.6cqw);
    left: 22%;
    right: 22%;
    aspect-ratio: 1;
    border-radius: 50% 50% 15% 15%;
    background: $closed-lamp;
    box-shadow: 0 0 2.5cqw rgba(107, 155, 255, 0.7);
  }

  .open .lamp {
    background: $open-lamp;
    box-shadow: 0 0 2.5cqw rgba(240, 160, 75, 0.8);
  }

  // ── Gate leaves ───────────────────────────────────────────────────────
  .gate {
    position: absolute;
    top: 24%;
    bottom: 28%;
    left: 12.5%;
    right: 12.5%;
    // Weak perspective: an open leaf's free edge looks only slightly taller than its hinge.
    perspective: 300cqw;
  }

  .leaf {
    position: absolute;
    top: 0;
    bottom: 0;
    width: 50%;
    border: 0.45cqw solid $closed;
    background-color: rgba(28, 32, 58, 0.75);
    background-image: repeating-linear-gradient(90deg, transparent 0 9.5%, rgba(220, 226, 255, 0.6) 9.5% 11.5%);
    box-shadow:
      0 0 2cqw rgba(107, 155, 255, 0.45),
      inset 0 0 1.5cqw rgba(107, 155, 255, 0.25);
    box-sizing: border-box;

    // Hinged at the pillar; open leaves swing out towards the viewer.
    &.left {
      left: 0;
      border-radius: 18% 0 0 0 / 14% 0 0 0;
      transform-origin: left center;
    }
    &.right {
      right: 0;
      border-radius: 0 18% 0 0 / 0 14% 0 0;
      transform-origin: right center;
    }
  }

  .open .leaf {
    border-color: $open;
    background-color: rgba(58, 40, 18, 0.75);
    background-image: repeating-linear-gradient(90deg, transparent 0 9.5%, rgba(255, 236, 210, 0.6) 9.5% 11.5%);
    box-shadow:
      0 0 2cqw rgba(240, 160, 75, 0.5),
      inset 0 0 1.5cqw rgba(240, 160, 75, 0.25);

    &.left {
      transform: rotateY(-72deg);
    }
    &.right {
      transform: rotateY(72deg);
    }
  }

  .lock {
    position: absolute;
    top: 50%;
    left: 50%;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 10%;
    aspect-ratio: 1;
    border: 0.2cqw solid $closed;
    border-radius: 50%;
    background: #101013;
    transform: translate(-50%, -50%);

    svg {
      width: 50%;
      fill: none;
      stroke: #d6dcff;
      stroke-width: 2;
    }
  }

  .open .lock {
    opacity: 0;
    transform: translate(-50%, -50%) scale(0.6);
  }

  // ── Status pill ───────────────────────────────────────────────────────
  .status {
    position: absolute;
    top: 91%;
    left: 50%;
    display: flex;
    align-items: center;
    gap: 1cqw;
    padding: 0.6cqw 2cqw;
    border: 0.15cqw solid rgba(107, 155, 255, 0.7);
    border-radius: 3cqw;
    background: rgba(107, 155, 255, 0.12);
    color: $closed-lamp;
    font-size: 3.2cqw;
    letter-spacing: 0.2em;
    text-transform: uppercase;
    white-space: nowrap;
    transform: translate(-50%, -50%);

    @include mobile {
      font-size: 4.5cqw;
      letter-spacing: 0.1em;
    }
  }

  .statusDot {
    width: 1.3cqw;
    aspect-ratio: 1;
    border-radius: 50%;
    background: currentColor;
  }

  .open .status {
    border-color: rgba(240, 160, 75, 0.7);
    background: rgba(240, 160, 75, 0.12);
    color: $open;
  }

  // ── Transitions ───────────────────────────────────────────────────────
  // Leaves swing while colours fade; the lock fades out first when opening.
  .animated {
    .leaf {
      transition:
        transform $swing,
        border-color $swing,
        background-color $swing,
        box-shadow $swing;
    }

    .lamp,
    .status {
      transition:
        background $swing,
        box-shadow $swing,
        border-color $swing,
        color $swing;
    }

    .lock {
      transition:
        opacity 0.4s ease,
        transform 0.4s ease;
    }
  }

  // Closing: the lock comes back only once the leaves have met.
  .animated:not(.open) .lock {
    transition-delay: 1.3s;
  }
</style>
