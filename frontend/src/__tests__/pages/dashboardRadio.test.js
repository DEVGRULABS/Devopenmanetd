import { describe, it, expect } from 'vitest';
import {
  formatFrequencyMhz,
  pickHalowRadio,
  s1gBandNumber,
  strongestSignalDbm,
} from '../../pages/dashboardRadio.js';

describe('pickHalowRadio', () => {
  it('returns null for empty input', () => {
    expect(pickHalowRadio(null)).toBeNull();
    expect(pickHalowRadio([])).toBeNull();
  });

  it('selects the sub-GHz HaLow radio and ignores 2.4 GHz', () => {
    const radios = [
      { name: 'radio0', band: s1gBandNumber() === 1 ? 2 : 1 },
      { name: 'radio1', band: s1gBandNumber() },
    ];
    expect(pickHalowRadio(radios)?.name).toBe('radio1');
  });
});

describe('strongestSignalDbm', () => {
  it('ignores missing and zero readings', () => {
    expect(strongestSignalDbm(null)).toBeNull();
    expect(strongestSignalDbm([{ signal: 0 }, { signal: 'nope' }])).toBeNull();
  });

  it('keeps the least-negative sample', () => {
    expect(strongestSignalDbm([{ signal: -80 }, { signal: -62 }, { signal: -90 }])).toBe(-62);
  });
});

describe('formatFrequencyMhz', () => {
  it('renders a HaLow channel frequency and rejects empty values', () => {
    expect(formatFrequencyMhz(923)).toBe('923 MHz');
    expect(formatFrequencyMhz(0)).toBe('—');
    expect(formatFrequencyMhz(null)).toBe('—');
  });
});
