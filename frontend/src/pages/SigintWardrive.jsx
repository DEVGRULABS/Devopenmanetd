import { useCallback, useState } from 'react';
import { useVisibleInterval } from '../hooks/useVisibleInterval.js';
import { exportWardrive, fetchIfaces, fetchWardrive, startWardrive, stopWardrive } from '../services/sigintApi.js';
import DataTable from '../components/DataTable.jsx';

const POLL_MS = 2000;

export default function SigintWardrive() {
  const [session, setSession] = useState(null);
  const [ifaces, setIfaces] = useState([]);
  const [iface, setIface] = useState('');
  const [ble, setBle] = useState(true);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const refresh = useCallback(async () => {
    try {
      const [sessBody, ifaceBody] = await Promise.all([fetchWardrive(), fetchIfaces()]);
      setSession(sessBody.session);
      const list = ifaceBody.ifaces || [];
      setIfaces(list);
      setIface((current) => current || list.find((item) => item.monitor_ok)?.name || '');
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Wardrive unavailable');
    }
  }, []);

  useVisibleInterval(refresh, POLL_MS, []);

  async function onStart() {
    setBusy(true);
    try {
      await startWardrive({ iface, ble });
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
      await stopWardrive();
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Stop failed');
    } finally {
      setBusy(false);
    }
  }

  async function onExport(format) {
    const resp = await exportWardrive(format);
    const blob = await resp.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = format === 'kml' ? 'wardrive.kml' : 'wardrive.csv';
    a.click();
    URL.revokeObjectURL(url);
  }

  const obs = session?.observations || [];
  const wifi = obs.filter((row) => row.kind === 'wifi').length;
  const devices = obs.filter((row) => row.kind === 'ble').length;
  const selected = ifaces.find((item) => item.name === iface);

  return (
    <div className="lat-body grid-2x">
      {error && <div className="lat-alert crit">{error}</div>}
      <div className="lat-panel">
        <div className="panel-head"><h3>Session</h3></div>
        <p className="sigint-note">
          Wi-Fi uses a monitor-capable USB adapter. Bluetooth LE uses the onboard controller.
          Positions come from the node GNSS fix. Sessions are stored on the node.
        </p>
        <label className="sigint-field">
          Wi-Fi interface
          <select value={iface} onChange={(event) => setIface(event.target.value)}>
            <option value="">Select</option>
            {ifaces.map((item) => (
              <option key={item.name} value={item.name} disabled={!item.monitor_ok}>
                {item.name} · {item.monitor_ok ? 'allowed' : item.reason}
              </option>
            ))}
          </select>
        </label>
        {selected?.recommendation && <p className="sigint-note">{selected.recommendation}</p>}
        <label className="sigint-check">
          <input type="checkbox" checked={ble} onChange={(event) => setBle(event.target.checked)} />
          Include Bluetooth LE
        </label>
        <div className="sigint-actions">
          <button type="button" className="lat-btn" disabled={busy || !iface || session?.running} onClick={onStart}>Start</button>
          <button type="button" className="lat-btn ghost" disabled={busy || !session?.running} onClick={onStop}>Stop</button>
          <button type="button" className="lat-btn ghost" onClick={() => onExport('csv')}>WiGLE CSV</button>
          <button type="button" className="lat-btn ghost" onClick={() => onExport('kml')}>KML</button>
        </div>
        <div className="sigint-counts">
          <span className="big-num">{wifi}</span> APs
          <span className="big-num">{devices}</span> BLE
        </div>
      </div>
      <div className="lat-panel">
        <div className="panel-head"><h3>Observations</h3></div>
        <DataTable
          ariaLabel="Wardrive observations"
          emptyLabel="No session"
          rowKey={(row) => `${row.kind}-${row.id}`}
          columns={[
            { key: 'kind', label: 'Kind', render: (row) => row.kind },
            { key: 'id', label: 'ID', render: (row) => row.id },
            { key: 'name', label: 'Name', render: (row) => row.name },
            { key: 'rssi', label: 'RSSI', render: (row) => row.rssi },
            { key: 'lat', label: 'Lat', render: (row) => row.lat || '—' },
            { key: 'lon', label: 'Lon', render: (row) => row.lon || '—' },
          ]}
          rows={obs}
        />
      </div>
    </div>
  );
}
