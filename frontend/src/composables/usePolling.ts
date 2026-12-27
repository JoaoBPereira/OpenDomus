import { onBeforeUnmount, onMounted } from 'vue';

/** Runs now and at every interval while the component is mounted; a run still going is not repeated. */
export function usePolling(run: () => unknown, interval: number) {
  let timer: number | undefined;
  let running = false;

  const tick = async () => {
    if (running) return;
    running = true;
    try {
      await run();
    } finally {
      running = false;
    }
  };

  onMounted(() => {
    void tick();
    timer = window.setInterval(tick, interval);
  });

  onBeforeUnmount(() => clearInterval(timer));
}
