/** Power and energy use: teal, amber, orange-red */
export const LOAD_COLORS = [
  [79, 195, 161],
  [224, 163, 58],
  [240, 100, 60],
];

export function mix(from: number[], to: number[], amount: number) {
  return from.map((channel, index) => Math.round(channel + (to[index] - channel) * amount));
}

export const rgb = (color: number[]) => `rgb(${color.join(', ')})`;

// The first color up to the low stop, the second at the middle one and the third from the high one, blended in between.
export function ramp(value: number, [low, middle, high]: number[], [from, via, to]: number[][]) {
  if (value <= low) return from;
  if (value >= high) return to;
  return value < middle ? mix(from, via, (value - low) / (middle - low)) : mix(via, to, (value - middle) / (high - middle));
}
