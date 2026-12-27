import { createApp } from 'vue';
import App from './App.vue';

import router from './router';
import { onUnauthorized } from './services/api';
import './index.css';

declare const __APP_VERSION__: string;

console.log(`OD v${__APP_VERSION__}`);

const isHttpUrl = (url?: string) => {
  try {
    return ['http:', 'https:'].includes(new URL(url ?? '').protocol);
  } catch {
    return false;
  }
};

// The backend URL comes from config.json, read at runtime
const loadRuntimeConfig = async (): Promise<Partial<AppConfig>> => {
  try {
    const response = await fetch('config.json', { cache: 'no-store' });
    return response.ok ? ((await response.json()) as Partial<AppConfig>) : {};
  } catch {
    return {};
  }
};

void loadRuntimeConfig().then((runtimeConfig) => {
  globalThis.Config = {
    priceKwh: 0,
    ...runtimeConfig,
    serverURL: isHttpUrl(runtimeConfig.serverURL)
      ? runtimeConfig.serverURL!
      : // no config.json or no valid URL in it: the API is on port 4000 of the same host
        `${location.protocol}//${location.hostname}:4000/`,
  };

  onUnauthorized(() => {
    if (router.currentRoute.value.path !== '/login') void router.push('/login');
  });

  const app = createApp(App);
  app.use(router);
  app.mount('#app');
});
