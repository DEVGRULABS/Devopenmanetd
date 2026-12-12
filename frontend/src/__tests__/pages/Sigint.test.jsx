import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, cleanup } from '@testing-library/react';

const { mockIfaces, mockDrones, mockSession } = vi.hoisted(() => ({
  mockIfaces: vi.fn(),
  mockDrones: vi.fn(),
  mockSession: vi.fn(),
}));

vi.mock('../../services/sigintApi.js', () => ({
  fetchIfaces: mockIfaces,
  fetchDrones: mockDrones,
  fetchWardrive: mockSession,
  fetchCapture: vi.fn(async () => ({ adapter_present: true, monitor: false, drones: false, wardrive: false, channel: 0, ble: '' })),
  startWardrive: vi.fn(),
  stopWardrive: vi.fn(),
  startDrones: vi.fn(),
  stopDrones: vi.fn(),
  fetchCameras: vi.fn(async () => ({ cameras: [], sites: [] })),
  startCameras: vi.fn(),
  stopCameras: vi.fn(),
  exportCameras: vi.fn(),
  importCameraSites: vi.fn(),
  exportWardrive: vi.fn(),
}));

import SigintDrones from '../../pages/SigintDrones.jsx';
import SigintWardrive from '../../pages/SigintWardrive.jsx';

const IFACES = [
  { name: 'mesh0', driver: 'morse', monitor_ok: false, reason: '902–928 MHz is the HaLow mesh radio' },
  { name: 'wlan1', driver: 'mt76x2u', monitor_ok: true, usb: true, reason: 'station or monitor interface' },
];

beforeEach(() => {
  mockIfaces.mockResolvedValue({ ifaces: IFACES });
  mockDrones.mockResolvedValue({
    drones: [{
      id: 'DRONE-1', source: 'wifi', rssi: -61, lat: 37.77, lon: -122.41,
      alt_m: 50, speed_mps: 10, operator_lat: 37.78, operator_lon: -122.42,
      last_seen: '2026-12-11T01:00:00Z', alert: '',
    }],
  });
  mockSession.mockResolvedValue({ session: null });
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('SIGINT views', () => {
  it('lists a remote ID contact and the refused mesh radio', async () => {
    render(<SigintDrones />);
    expect((await screen.findAllByText('DRONE-1')).length).toBeGreaterThan(0);
    expect(screen.getAllByText(/HaLow mesh radio/).length).toBeGreaterThan(0);
    expect(screen.getByLabelText('Hop channels').value).toBe('6,149');
  });

  it('disables monitor mode on the mesh interface', async () => {
    render(<SigintWardrive />);
    const mesh = await screen.findByRole('option', { name: /mesh0/ });
    expect(mesh.disabled).toBe(true);
    const usb = screen.getByRole('option', { name: /wlan1/ });
    expect(usb.disabled).toBe(false);
  });
});
