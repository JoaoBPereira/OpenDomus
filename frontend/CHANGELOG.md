# Changelog

All notable changes to the frontend dashboard are listed here.

## Unreleased

### Added

- **Thermostat card** (`components/thermostat/Thermostat.vue`) for the Starlight ST1820, placed after the gate. The four cards of that row are now 24.4vw wide:
  - Current temperature and its difference from the target, and a flame that is lit while the heating relay is on.
  - Target with − / + in 0.5° steps, and a bar from 10° to 25°. Drag the bar to change the target; it is sent after the release.
  - 24-hour schedule of today, read from the automations: a timer connected to an HTTP request that calls `Number.Set` (id 202) on the thermostat. Tap an hour to change it once: to 23° (high), or to 13° (low) when it is already at 23° or more. Tap it again to cancel. The change is an automation that deletes itself.
  - The whole card is grayed out, and its buttons blocked, while the thermostat is disabled.
  - The target and the schedule are locked against stray taps. The padlock in the top right unlocks them, and they lock again 30 seconds after the last change.
  - Click Enabled / Disabled under the name to see when it changed, in the same window as the gate's history (now shared, `components/ui/StateHistory.vue`).
- **PC card** (`components/pc/PcStats.vue`), placed after the gate. One panel per chip, CPU and GPU:
  - Circular temperature gauge (20–100 °C) with the reading in the middle.
  - Load as a large % above a 20-segment bar that lights left to right (teal → amber → orange-red); the last lit segment glows.
  - Colours: load turns amber around 70% and orange-red from 90%; temperature warms from 60° and is hot from 85°.
  - Clicking the temperature or load opens its chart. Readings refresh every 10 seconds; readings older than 5 minutes show the card as "offline".
  - New tags in `constants/tagIds.ts`: CPU load 40, CPU temperature 41, GPU load 42, GPU temperature 43.

### Changed

- **Power (last hour)** (`components/power/Power1H.vue`), redesigned:
  - Current usage in large digits, coloured by load with a soft glow.
  - Last hour's minimum, average and peak, "now vs average", and energy used in kWh.
  - 60 per-minute bars coloured by load (teal → amber at 1.2 kW → orange-red at 2 kW), a dashed average line, a highlighted "now" bar and time labels.
  - Bars now show per-minute averages instead of the last 119 raw readings. Clicking a bar still opens that minute's per-device breakdown.
- **Devices** (`components/power/PowerBarChartKHH.vue`), redesigned:
  - One row per device: icon, a green → yellow → orange bar with the watts at its end, and the share of the total.
  - "Unknown" (total minus known devices) is drawn hatched.
  - Rows are sorted largest first. Bars grow and shrink smoothly, rows slide when the order changes, and devices fade in and out.
  - The device name was removed from rows; it's still in the tooltip.
  - Replaces the ECharts bar chart.
- **Gate** (`components/gate/Gate.vue`), redesigned:
  - The gate is drawn in code instead of using the open/closed PNG pictures.
  - Closed: blue lamps, shut leaves and a lock. Open: amber lamps and swung-open leaves.
  - Changes animate over about 1.6 s with a 3D swing; the first reading after page load isn't animated.
  - The title sits in the top-left corner like the other cards, and the card is wider (26% of the screen width, 46% on phones).
- **Weather** (`components/weather/Weather.vue`), redesigned:
  - Header with the current temperature and the next 24 hours' low and high.
  - 24 hourly columns starting with a highlighted NOW column, joined by a temperature curve coloured blue → grey → orange with a soft glow.
  - Night hours (21:00–06:00) have a faint blue background, and clear nights show a moon.
  - Ten daily tiles with high, low and a vertical range bar on a scale shared across all days.
  - New thin-line icons (`WeatherIcon.vue`) in colour: amber sun, pale-blue moon, grey clouds, blue rain. Replaces `WeatherItem.vue`.
  - Wind and rain chance moved to hover tooltips.
  - Sized by height: the card fills `.weatherContainer` (20vh) and its contents scale with it.
- **Dashboard layout** (`views/MainView.vue`): on phones, the gate and car share a row and the PC card gets its own full-width row below.
- **Energy per device** (`components/power/PowerConsumptionDaily.vue`), redesigned:
  - Today's kWh in large digits with today's cost underneath.
  - A small table with kWh and € columns for the week and month, with the numbers lined up.
  - A thin bar showing the device's share of the home's consumption this month (energy tag 11), teal → amber → orange-red as the share grows.
  - Clicking a card still opens the full table. Unit conversion moved to a shared helper (`components/power/powerEnergy.ts`).
- **Temperature section** tweaks:
  - First-floor hallway reduced to 25% of the floor height, with its temperature and change side by side.
  - Floor plans are shorter on phones.
  - Room temperatures use a single text size, and the warm (orange) end of the colour scale is brighter.
  - Outside card narrowed slightly, with tighter spacing and margins in the temperature row.
- **Boiler** layout tweaks: column widths and the position of the flow−return difference.
- **Power section** spacing: the gap above the Devices panel now applies on phones only.

- **API changes** (this version needs the backend of the same version):
  - Empty lists arrive as `[]`, and a tag without a value as `null` instead of `0` in 1970. Cards show a dash, and are left out of averages and totals, until the first value.
  - The car's location history is requested with `timestampBegin` / `timestampEnd`, like the other ranges.
  - The admin sign-in lasts 7 days instead of 30.

### Fixed

- Energy cards refresh today, this week and this month every 5 minutes, and the finished periods when the day changes, instead of only when the page loads. They show a dash until their values load.
- One request every 10 seconds brings the latest value of every tag for all the cards, instead of one request per value. Phones no longer load the weather and energy cards they do not show.
- Undoing the thermostat's change of the current hour sets the target back before removing its automation, so a failure no longer leaves the changed target with nothing to end it.
- Requests end after 35 seconds, so one that hangs no longer stops a card from updating.
- Charts open at once with "Loading...", and a slow answer no longer replaces the chart, history or minute opened after it. The device chart's title shows its newest reading instead of its oldest.
- The gate, boiler and car turn grey and say Offline when the server does not answer. A failed weather refresh keeps the last forecast, and one failed energy period no longer stops the others.
- The login page loads without the dashboard and its charts, about 44 kB instead of 220 kB. It tells a wrong password from too many attempts, a server error and a server that cannot be reached. User names with special characters no longer return to the login page.
- Times and days are those of Lisbon in every card, wherever the browser is. The hours of the weather forecast, which are UTC, are no longer one hour behind in summer.
- The digital font comes with the app instead of from fonts.cdnfonts.com, so it also works without internet.
- An empty history no longer breaks the boiler history and the device chart; charts and histories say when they fail to load.
- One device, boiler tag or energy tag that fails no longer stops the others from updating.
- Costs show 0 instead of `NaN` when `config.json` has no `priceKwh`.
- Dialogs close with Escape, keep the keyboard focus inside and give it back on close. The boiler history uses 24-hour times, like the gate's.
- The Devices "Unknown" share showed the known devices' share instead of its own.
- The per-minute breakdown pop-up no longer counts the house total as one of the devices, so its percentages add up to 100%.

### Notes

- `images/closed_gate.png` and `images/open_gate.png` are no longer used and can be deleted.
- The frontend `README.md` describes the new Power, Devices, Gate and PC cards.
