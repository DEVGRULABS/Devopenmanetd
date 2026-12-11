import { useCallback, useState } from 'react';
import { useVisibleInterval } from '../hooks/useVisibleInterval.js';
import { fetchDrones, fetchIfaces } from '../services/sigintApi.js';
import DataTable from '../components/DataTable.jsx';

const POLL_MS = 2000;

function fmt(n) {
  return typeof n === 'number' && n !== 0 ? n.toFixed(5) : '—';
}

export default function SigintDrones() {
  const [drones, setDrones] = useState([]);
  const [ifaces, setIfaces] = useState([]);
  const [error, setError] = useState('');

  const refresh = useCallback(async () => {
    try {
      const [droneBody, ifaceBody] = await Promise.all([fetchDrones(), fetchIfaces()]);
      setDrones(droneBody.drones || []);
      setIfaces(ifaceBody.ifaces || []);
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Remote ID unavailable');
    }
  }, []);

  useVisibleInterval(refresh, POLL_MS, []);

  const usable = ifaces.filter((iface) => iface.monitor_ok);
  const blocked = ifaces.filter((iface) => !iface.monitor_ok);

  return (
    <div className="lat-body grid-2x">
      {error && <div className="lat-alert crit">{error}</div>}
      <div className="lat-panel">
        <div className="panel-head"><h3>Remote ID</h3></div>
        <p className="sigint-note">
          ASTM F3411 / ASD-STAN OpenDroneID over Wi-Fi beacon or NaN and Bluetooth LE.
          CoT is off until a TAK endpoint is configured. The HaLow mesh is not used.
        </p>
        <DataTable
          ariaLabel="Remote ID drones"
          emptyLabel="No drones"
          rowKey={(row) => row.id}
          columns={[
            { key: 'id', label: 'ID', render: (row) => row.id },
            { key: 'source', label: 'Source', render: (row) => row.source || '—' },
            { key: 'rssi', label: 'RSSI', render: (row) => row.rssi ?? '—' },
            { key: 'lat', label: 'Lat', render: (row) => fmt(row.lat) },
            { key: 'lon', label: 'Lon', render: (row) => fmt(row.lon) },
            { key: 'alt', label: 'Alt m', render: (row) => (row.alt_m ? row.alt_m.toFixed(0) : '—') },
            { key: 'speed', label: 'm/s', render: (row) => (row.speed_mps ? row.speed_mps.toFixed(1) : '—') },
            { key: 'olat', label: 'Pilot lat', render: (row) => fmt(row.operator_lat) },
            { key: 'olon', label: 'Pilot lon', render: (row) => fmt(row.operator_lon) },
            { key: 'seen', label: 'Last', render: (row) => (row.last_seen ? new Date(row.last_seen).toISOString().slice(11, 19) : '—') },
            { key: 'alert', label: 'Alert', render: (row) => row.alert || '' },
          ]}
          rows={drones}
        />
      </div>
      <div className="lat-panel">
        <div className="panel-head"><h3>Radios</h3></div>
        <ul className="sigint-ifaces">
          {usable.map((iface) => (
            <li key={iface.name}>{iface.name} · {iface.driver || 'wifi'} · monitor allowed</li>
          ))}
          {blocked.map((iface) => (
            <li key={iface.name}>{iface.name} · refused · {iface.reason}</li>
          ))}
          {ifaces.length === 0 && <li>No survey radio reported. BLE uses the onboard controller.</li>}
        </ul>
      </div>
    </div>
  );
}
