// Pure helpers for the dashboard HaLow strip. Frequency from
// GetRadioStatus is megahertz (923 for a sub-GHz HaLow channel, 2412
// for 2.4 GHz). WifiBand.S1G is the HaLow radio.

import { WifiBand } from '../gen/openmanet/wifi_config/v1/wifi_config_pb.js';

export function s1gBandNumber() {
  for (const [key, value] of Object.entries(WifiBand)) {
    if (typeof value === 'number' && key.toUpperCase().includes('S1G')) return value;
  }
  return 4;
}

export function pickHalowRadio(radios) {
  if (!Array.isArray(radios)) return null;
  const band = s1gBandNumber();
  return radios.find((radio) => radio && radio.band === band) ?? null;
}

// Strongest (least negative) neighbor RSSI. Zero and non-numeric samples
// are "no reading", not a real signal.
export function strongestSignalDbm(neighbors) {
  if (!Array.isArray(neighbors)) return null;
  let best = null;
  for (const neighbor of neighbors) {
    const signal = Number(neighbor?.signal);
    if (!Number.isFinite(signal) || signal === 0) continue;
    if (best === null || signal > best) best = signal;
  }
  return best;
}

export function formatFrequencyMhz(mhz) {
  const n = Number(mhz);
  if (!Number.isFinite(n) || n <= 0) return '—';
  return `${n} MHz`;
}
