import { onBeforeUnmount, ref } from 'vue';

/** Same edge as the mobile mixin in styles/mixins.scss */
export function useMobile() {
  const media = window.matchMedia('(max-width: 600px)');
  const isMobile = ref(media.matches);
  const update = () => (isMobile.value = media.matches);
  media.addEventListener('change', update);
  onBeforeUnmount(() => media.removeEventListener('change', update));
  return isMobile;
}
