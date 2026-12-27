interface AppConfig {
  serverURL: string;
  priceKwh: number;
  // Location for the sunrise/sunset times in the top bar; Lisbon when unset.
  sunLat?: number;
  sunLon?: number;
  // Google Maps JavaScript API key for the car route; without it the map shows only the latest position.
  googleMapsApiKey?: string;
}

// Only var adds the property to globalThis, which main.ts sets.
// eslint-disable-next-line no-var
declare var Config: AppConfig;

// Called by the Google Maps script when its API is ready.
interface Window {
  googleMapsReady?: () => void;
}

// Allow importing image and asset files in TypeScript
declare module '*.png' {
  const src: string;
  export default src;
}
declare module '*.jpg' {
  const src: string;
  export default src;
}
declare module '*.svg' {
  const src: string;
  export default src;
}
declare module '*.gif' {
  const src: string;
  export default src;
}
