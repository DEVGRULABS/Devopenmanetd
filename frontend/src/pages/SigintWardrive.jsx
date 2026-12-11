import { useCallback, useState } from 'react';
import { useVisibleInterval } from '../hooks/useVisibleInterval.js';
import { exportWardrive, fetchWardrive } from '../services/sigintApi.js';
import DataTable from '../components/DataTable.jsx';
import SigintRadio from './SigintRadio.jsx';

const POLL_MS = 2000;

export default function SigintWardrive() {
  const [session, setSession] = useState(null);
  const [error, setError] = useState('');

  const refresh = useCallback(async () => {
    try {
      const sessBody = await fetchWardrive();
      setSession(sessBody.session);
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Wardrive unavailable');
    }
  }, []);

  useVisibleInterval(refresh, POLL_MS, []);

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
  const clients = obs.filter((row) => row.kind === 'client').length;
  const devices = obs.filter((row) => row.kind === 'ble').length;

  return (
    <div className="lat-body grid-2x">
      {error && <div className="lat-alert crit">{error}</div>}
      <div className="lat-panel">
        <div className="panel-head"><h3>Session</h3></div>
        <p className="sigint-note">
          Passive beacons, probe responses, and probe requests on the USB adapter, tagged with the node GNSS fix.
          Without a monitor adapter the session falls back to a managed scan. Sessions stay on the node.
        </p>
        <div className="sigint-actions">
          <button type="button" className="lat-btn ghost" onClick={() => onExport('csv')}>WiGLE CSV</button>
          <button type="button" className="lat-btn ghost" onClick={() => onExport('kml')}>KML</button>
        </div>
        <div className="sigint-counts">
          <span className="big-num">{wifi}</span> APs
          <span className="big-num">{clients}</span> clients
          <span className="big-num">{devices}</span> BLE
        </div>
      </div>
      <SigintRadio mode="wardrive" />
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
            { key: 'channel', label: 'Ch', render: (row) => row.channel || '—' },
            { key: 'enc', label: 'Enc', render: (row) => row.encryption || '—' },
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
