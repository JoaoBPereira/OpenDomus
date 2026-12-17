import type { Automation, AutomationNode } from '../../services/api';

// The virtual component of the ST1820 that holds its target temperature
const TARGET_COMPONENT = 202;
const DAY = 24 * 60 * 60 * 1000;
const MONTHS = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec'];
const WEEKDAYS = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'];

interface Change {
  minute: number; // the last one of the hour
  hours: Set<number>;
  isOn: (day: Date) => boolean;
  target: number;
}

/** The target set by a Number.Set request to the thermostat, undefined for any other request. */
function targetOf(node: AutomationNode, host: string) {
  if (node.type !== 'http') return undefined;
  try {
    const url = new URL(node.url ?? '');
    if (url.host !== host || url.pathname.toLowerCase() !== '/rpc/number.set') return undefined;
    const { id, value } = node.body ? JSON.parse(node.body) : Object.fromEntries(url.searchParams);
    return Number(id) === TARGET_COMPONENT && Number.isFinite(parseFloat(value)) ? Number(value) : undefined;
  } catch {
    return undefined;
  }
}

/** The values of a cron field: "*", "7", "1-5", "0,30", "8-20/2", "mon-fri". */
function cronValues(field: string, first: number, last: number, names: string[] = []) {
  const number = (text: string) => {
    const index = names.indexOf(text.toLowerCase());
    return index < 0 ? Number(text) : index + first;
  };
  const values = new Set<number>();
  for (const part of field.split(',')) {
    const [range, step] = part.split('/');
    const [from, to] = range === '*' || range === '?' ? [first, last] : range.split('-').map(number);
    for (let value = from; value <= (to ?? (step ? last : from)); value += Number(step ?? 1)) values.add(value);
  }
  return values;
}

/** Same rules as the backend: 5 fields, or 6 when the first one is seconds. */
function parseCron(cron: string) {
  const fields = cron.trim().split(/\s+/).slice(-5);
  if (fields.length < 5) return undefined;
  const [minute, hour, dayOfMonth, month, weekday] = fields;
  const minutes = cronValues(minute, 0, 59);
  const months = cronValues(month, 1, 12, MONTHS);
  const daysOfMonth = cronValues(dayOfMonth, 1, 31);
  const weekdays = cronValues(weekday, 0, 6, WEEKDAYS);
  // With both days given, cron runs when either one matches.
  const either = ![dayOfMonth, weekday].some((field) => field === '*' || field === '?');
  return {
    minute: Math.max(...minutes),
    hours: cronValues(hour, 0, 23),
    isOn: (day: Date) => {
      const matches = [daysOfMonth.has(day.getUTCDate()), weekdays.has(day.getUTCDay())];
      return months.has(day.getUTCMonth() + 1) && (either ? matches.some(Boolean) : matches.every(Boolean));
    },
  };
}

/**
 * The target of each hour of the day (a date at midnight UTC), from the enabled automations with a
 * timer connected to a request that sets the target of the thermostat at host. A target holds until
 * the next one, so the days before are followed too. null: no automation set a target yet.
 *
 * shortcut: only timers connected straight to the request count, as conditions and sun triggers
 * cannot be known ahead. Upgrade when the schedule needs them.
 */
export function scheduleOf(automations: Automation[], host: string, today: Date) {
  const changes: Change[] = [];
  for (const { enabled, graph } of automations) {
    if (!enabled) continue;
    for (const { from, to } of graph.edges) {
      const timer = graph.nodes.find((node) => node.id === from && node.type === 'timer');
      const request = graph.nodes.find((node) => node.id === to);
      const cron = timer && parseCron(timer.cron ?? '');
      const target = request && targetOf(request, host);
      if (cron && target !== undefined) changes.push({ ...cron, target });
    }
  }
  changes.sort((a, b) => a.minute - b.minute);

  const hours = Array<number | null>(24).fill(null);
  let current: number | null = null;
  // A week back finds the last change of any weekly schedule.
  for (let daysAgo = 7; daysAgo >= 0; daysAgo--) {
    const day = new Date(today.getTime() - daysAgo * DAY);
    const ofDay = changes.filter((change) => change.isOn(day));
    for (let hour = 0; hour < 24; hour++) {
      current = ofDay.filter((change) => change.hours.has(hour)).at(-1)?.target ?? current;
      hours[hour] = current;
    }
  }
  return hours;
}

// ── Overrides ─────────────────────────────────────────────────────────────
// The hours changed by hand are one automation with one-time timers, which deletes itself after the last one.

export const HIGH = 23;
export const LOW = 13;
const HOUR = 60 * 60 * 1000;
const OVERRIDE_ID = 'boost-';

/** The target of the hours changed by hand, by hour of the day. */
export type Overrides = Record<number, number>;

/** A warm hour is lowered, any other is raised. */
export const overrideOf = (temperature: number) => (temperature >= HIGH ? LOW : HIGH);

/** The automation that holds the overrides of the thermostat at host. */
export function overrideAutomationOf(automations: Automation[], host: string) {
  return automations.find(({ graph }) => graph.nodes.some((node) => node.id.startsWith(OVERRIDE_ID) && node.at) && graph.nodes.some((node) => targetOf(node, host) !== undefined));
}

/** The overrides of today that are not over; hourNow is the hour of the day of now. */
export function readOverrides(automation: Automation | undefined, host: string, now: Date, hourNow: number) {
  const overrides: Overrides = {};
  if (!automation?.enabled) return overrides;
  const { nodes, edges } = automation.graph;
  for (const timer of nodes) {
    if (!timer.id.startsWith(OVERRIDE_ID) || !timer.at) continue;
    const request = nodes.find((node) => edges.some(({ from, to }) => from === timer.id && to === node.id));
    const target = request && targetOf(request, host);
    const hour = hourNow + Math.floor(Date.parse(timer.at) / HOUR) - Math.floor(now.getTime() / HOUR);
    if (target !== undefined && hour >= hourNow && hour < 24) overrides[hour] = target;
  }
  return overrides;
}

/**
 * The automation that sets the overrides, and goes back to the schedule after each one that is not
 * followed by another. schedule has the target of each hour, and of the first one of tomorrow.
 */
export function overrideAutomation(overrides: Overrides, schedule: (number | null)[], host: string, now: Date, hourNow: number): Omit<Automation, 'id'> {
  const hours = Object.keys(overrides).map(Number);
  const steps = hours.flatMap((hour) => {
    const start = { id: `${OVERRIDE_ID}${hour}`, hour, value: overrides[hour] };
    return hour + 1 in overrides ? [start] : [start, { id: `end-${hour + 1}`, hour: hour + 1, value: schedule[hour + 1]! }];
  });
  // One second into the hour, after the automations of the schedule that run on the hour.
  const at = (hour: number) => new Date((Math.floor(now.getTime() / HOUR) + hour - hourNow) * HOUR + 1000).toISOString();

  return {
    name: `Thermostat, once: ${hours.map((hour) => `${overrides[hour]}º at ${hour}:00`).join(', ')}`,
    enabled: true,
    graph: {
      nodes: steps.flatMap(({ id, hour, value }, index): AutomationNode[] => [
        { id, type: 'timer', at: at(hour), ui: { position: { x: 50, y: 50 + index * 100 } } },
        {
          id: `http-${id}`,
          type: 'http',
          method: 'POST',
          url: `http://${host}/rpc/Number.Set`,
          body: JSON.stringify({ id: TARGET_COMPONENT, value }),
          headers: { 'Content-Type': 'application/json' },
          ui: { position: { x: 350, y: 50 + index * 100 } },
        },
      ]),
      edges: steps.map(({ id }) => ({ from: id, to: `http-${id}` })),
    },
  };
}
