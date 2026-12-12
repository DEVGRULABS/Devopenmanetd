import { useCallback, useState } from 'react';
import { useVisibleInterval } from '../hooks/useVisibleInterval.js';
import { fetchDrones } from '../services/sigintApi.js';
import DataTable from '../components/DataTable.jsx';
import SigintRadio from './SigintRadio.jsx';

const POLL_MS = 2000;

function fmt(n) {
  return typeof n === 'number' && n !== 0 ? n.toFixed(5) : '—';
}

export default function SigintDrones() {
  const [drones, setDrones] = useState([]);
  const [error, setError] = useState('');

  const refresh = useCallback(async () => {
    try {
      const droneBody = await fetchDrones();
      setDrones(droneBody.drones || []);
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Remote ID unavailable');
    }
  }, []);

  useVisibleInterval(refresh, POLL_MS, []);

  return (
    <div className="lat-body grid-2x">
      {error && <div className="lat-alert crit">{error}</div>}
      <div className="lat-panel">
        <div className="panel-head"><h3>Remote ID</h3></div>
        <p className="sigint-note">
          Live ASTM F3411 / ASD-STAN OpenDroneID from Wi-Fi beacons, NAN action frames, and Bluetooth LE on the onboard controller.
          CoT stays off until a TAK endpoint is configured.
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
      <SigintRadio mode="drones" />
    </div>
  );
}
