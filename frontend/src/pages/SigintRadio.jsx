import { useCallback, useState } from 'react';
import { useVisibleInterval } from '../hooks/useVisibleInterval.js';
import { fetchCapture, fetchIfaces, startCameras, startDrones, startWardrive, stopCameras, stopDrones, stopWardrive } from '../services/sigintApi.js';

export default function SigintRadio({ mode }) {
  const [ifaces, setIfaces] = useState([]);
  const [status, setStatus] = useState(null);
  const [iface, setIface] = useState('');
  const [channels, setChannels] = useState('6,149');
  const [ble, setBle] = useState(true);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const refresh = useCallback(async () => {
    try {
      const [ifaceBody, capture] = await Promise.all([fetchIfaces(), fetchCapture()]);
      const list = ifaceBody.ifaces || [];
      setIfaces(list);
      setStatus(capture);
      setIface((current) => current || list.find((item) => item.usb && item.monitor_ok)?.name || list.find((item) => item.monitor_ok)?.name || '');
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Radio status unavailable');
    }
  }, []);

  useVisibleInterval(refresh, 2000, []);

  const usb = ifaces.filter((item) => item.usb && item.monitor_ok);
  const running = mode === 'drones' ? status?.drones : mode === 'cameras' ? status?.cameras : status?.wardrive;

  async function onStart() {
    setBusy(true);
    try {
      const body = { iface, channels, ble: mode === 'drones' ? true : ble };
      if (mode === 'drones') await startDrones(body);
      else if (mode === 'cameras') await startCameras(body);
      else await startWardrive(body);
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Start failed');
    } finally {
      setBusy(false);
    }
  }

  async function onStop() {
    setBusy(true);
    try {
      if (mode === 'drones') await stopDrones();
      else if (mode === 'cameras') await stopCameras();
      else await stopWardrive();
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Stop failed');
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="lat-panel">
      <div className="panel-head"><h3>Adapter</h3></div>
      {usb.length === 0 && (
        <div className="lat-alert warn">No USB adapter attached. Plug in an MT7612U, MT7921AU, or RTL8812AU. The HaLow mesh is not used.</div>
      )}
      {error && <div className="lat-alert crit">{error}</div>}
      <p className="sigint-note">
        Monitor mode is applied only to the selected USB adapter. Drones and wardrive share one channel hop.
        Default hop is 2.4 GHz channel 6 and 5 GHz channel 149.
      </p>
      <label className="sigint-field">
        Wi-Fi interface
        <select value={iface} onChange={(event) => setIface(event.target.value)} aria-label="Wi-Fi interface">
          <option value="">Select</option>
          {ifaces.map((item) => (
            <option key={item.name} value={item.name} disabled={!item.monitor_ok}>
              {item.name} · {item.monitor_ok ? (item.usb ? 'USB adapter' : 'allowed') : item.reason}
            </option>
          ))}
        </select>
      </label>
      <label className="sigint-field">
        Hop channels
        <input value={channels} onChange={(event) => setChannels(event.target.value)} aria-label="Hop channels" />
      </label>
      {mode === 'wardrive' && (
        <label className="sigint-check">
          <input type="checkbox" checked={ble} onChange={(event) => setBle(event.target.checked)} />
          Include Bluetooth LE
        </label>
      )}
      <div className="sigint-actions">
        <button type="button" className="lat-btn" disabled={busy || !iface || running || ((mode === 'drones' || mode === 'cameras') && usb.length === 0)} onClick={onStart}>
          {mode === 'wardrive' ? 'Start' : 'Listen'}
        </button>
        <button type="button" className="lat-btn ghost" disabled={busy || !running} onClick={onStop}>Stop</button>
      </div>
      <p className="sigint-note">
        {status?.monitor ? `Monitor ${status.iface || iface} · channel ${status.channel || '—'}` : 'Monitor idle'}
        {status?.drones && status?.wardrive ? ' · shared hop' : ''}
        {status?.ble ? ` · ${status.ble}` : ''}
      </p>
      <ul className="sigint-ifaces">
        {ifaces.filter((item) => !item.monitor_ok).map((item) => (
          <li key={item.name}>{item.name} · refused · {item.reason}</li>
        ))}
      </ul>
    </div>
  );
}
