<script setup lang="ts">
  import { ref, watchPostEffect } from 'vue';

  const props = defineProps<{
    open: boolean;
    title?: string;
  }>();

  const emit = defineEmits<{
    (e: 'close'): void;
  }>();

  // The native modal dialog traps the focus, gives it back on close and closes on Escape.
  const dialog = ref<HTMLDialogElement>();

  watchPostEffect(() => {
    if (props.open) dialog.value?.showModal();
    else dialog.value?.close();
  });

  // The event comes a moment after the dialog closes, when it may already be open again.
  function onNativeClose() {
    if (!dialog.value?.open) emit('close');
  }
</script>

<template>
  <dialog ref="dialog" class="modal-overlay" :aria-label="title" @close="onNativeClose" @click.self="emit('close')" @click.stop>
    <div v-if="open" class="modal-content">
      <div class="modal-header">
        <h3 class="modal-title">{{ title }}</h3>
        <button class="modal-close" type="button" aria-label="Close" @click="emit('close')">x</button>
      </div>
      <div class="modal-body">
        <slot />
      </div>
    </div>
  </dialog>
</template>

<style scoped>
  .modal-overlay {
    position: fixed;
    inset: 0;
    width: 100%;
    max-width: none;
    height: 100%;
    max-height: none;
    margin: 0;
    padding: 0;
    border: 0;
    background: rgba(0, 0, 0, 0.6);
    align-items: center;
    justify-content: center;
  }

  .modal-overlay[open] {
    display: flex;
  }

  .modal-overlay::backdrop {
    background: none;
  }

  .modal-content {
    width: 80%;
    height: 80%;
    background: #111111;
    color: #ffffff;
    border-radius: 8px;
    padding: 16px;
    box-shadow: 0 10px 30px rgba(0, 0, 0, 0.4);
  }

  .modal-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    margin-bottom: 12px;
  }

  .modal-title {
    margin: 0;
    font-size: 1.1rem;
  }

  .modal-close {
    background: transparent;
    border: 1px solid #444444;
    color: #ffffff;
    width: 28px;
    height: 28px;
    border-radius: 4px;
    cursor: pointer;
  }

  .modal-body {
    width: 100%;
    height: 90%;
  }
</style>
