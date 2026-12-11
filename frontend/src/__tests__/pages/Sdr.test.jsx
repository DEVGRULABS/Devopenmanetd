import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, fireEvent, cleanup, waitFor } from '@testing-library/react';

const { mockStatus, mockStart, mockStop } = vi.hoisted(() => ({
  mockStatus: vi.fn(),
  mockStart: vi.fn(),
  mockStop: vi.fn(),
}));

vi.mock('../../services/sdrApi.js', () => ({
  fetchSdrStatus: mockStatus,
  startSdr: mockStart,
  stopSdr: mockStop,
}));

import SdrPage from '../../pages/Sdr.jsx';

beforeEach(() => {
  mockStatus.mockResolvedValue({
    mode: 'idle',
    device_present: true,
    device_name: 'rtl-sdr',
    halow_untouched: true,
    spectrum: [],
  });
  mockStart.mockResolvedValue({ mode: 'spectrum', device_present: true });
  mockStop.mockResolvedValue({ mode: 'idle', device_present: true });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('SdrPage', () => {
  it('shows the dongle and leaves HaLow alone', async () => {
    render(<SdrPage />);
    expect(await screen.findByText('rtl-sdr')).toBeTruthy();
    expect(screen.getByText(/HaLow settings are not modified/)).toBeTruthy();
  });

  it('starts a spectrum scan with the VHF defaults', async () => {
    render(<SdrPage />);
    await screen.findByText('rtl-sdr');
    fireEvent.click(screen.getByRole('button', { name: 'Spectrum' }));
    await waitFor(() => expect(mockStart).toHaveBeenCalled());
    expect(mockStart.mock.calls[0][0]).toMatchObject({
      mode: 'spectrum',
      start_hz: 108_000_000,
      end_hz: 174_000_000,
      gain: 0,
    });
  });
});
