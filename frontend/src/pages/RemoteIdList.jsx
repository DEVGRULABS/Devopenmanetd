import { useState } from 'react';
import { useVisibleInterval } from '../hooks/useVisibleInterval.js';
import { fetchDrones } from '../services/sigintApi.js';

export default function RemoteIdList() {
  const [drones, setDrones] = useState([]);
  useVisibleInterval(async () => {
    try {
      const body = await fetchDrones();
      setDrones(body.drones || []);
    } catch {
      setDrones([]);
    }
  }, 5000, []);
  if (drones.length === 0) return null;
  return (
    <div className="lat-panel">
      <div className="panel-head"><h3>Remote ID</h3></div>
      <ul className="sigint-ifaces">
        {drones.map((drone) => (
          <li key={drone.id}>
            {drone.id} · {drone.alt_m || '—'} m · {drone.speed_mps || '—'} m/s · RSSI {drone.rssi}
            {drone.alert ? ` · ${drone.alert}` : ''}
          </li>
        ))}
      </ul>
    </div>
  );
}
