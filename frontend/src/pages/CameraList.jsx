import { useState } from 'react';
import { useVisibleInterval } from '../hooks/useVisibleInterval.js';
import { fetchCameras } from '../services/sigintApi.js';

export default function CameraList() {
  const [hits, setHits] = useState([]);
  useVisibleInterval(async () => {
    try {
      const body = await fetchCameras();
      setHits(body.cameras || []);
    } catch {
      setHits([]);
    }
  }, 5000, []);
  if (hits.length === 0) return null;
  return (
    <div className="lat-panel">
      <div className="panel-head"><h3>Cameras</h3></div>
      <ul className="sigint-ifaces">
        {hits.map((hit) => (
          <li key={hit.id}>
            {hit.name} · {hit.confidence} · {hit.lat || '—'}, {hit.lon || '—'}
            {hit.alert ? ` · ${hit.alert}` : ''}
          </li>
        ))}
      </ul>
    </div>
  );
}
