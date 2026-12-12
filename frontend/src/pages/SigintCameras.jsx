import { useCallback, useRef, useState } from 'react';
import { useVisibleInterval } from '../hooks/useVisibleInterval.js';
import { exportCameras, fetchCameras, importCameraSites } from '../services/sigintApi.js';
import DataTable from '../components/DataTable.jsx';
import SigintRadio from './SigintRadio.jsx';

export default function SigintCameras() {
  const [hits, setHits] = useState([]);
  const [sites, setSites] = useState([]);
  const [error, setError] = useState('');
  const fileRef = useRef(null);

  const refresh = useCallback(async () => {
    try {
      const body = await fetchCameras();
      setHits(body.cameras || []);
      setSites(body.sites || []);
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Camera survey unavailable');
    }
  }, []);

  useVisibleInterval(refresh, 2000, []);

  async function onExport(format) {
    const resp = await exportCameras(format);
    const blob = await resp.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = format === 'kml' ? 'cameras.kml' : 'cameras.csv';
    a.click();
    URL.revokeObjectURL(url);
  }

  async function onFile(event) {
    const file = event.target.files?.[0];
    if (!file) return;
    try {
      const text = await file.text();
      const body = await importCameraSites(text);
      setSites(body.sites || []);
      setError('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Import failed');
    }
  }

  return (
    <div className="lat-body grid-2x">
      {error && <div className="lat-alert crit">{error}</div>}
      <div className="lat-panel">
        <div className="panel-head"><h3>ALPR signatures</h3></div>
        <p className="sigint-note">
          Passive Wi-Fi and Bluetooth matching only. DEVGRULABS does not transmit to cameras or join their networks.
          Signatures ship in an updatable file. A high or medium hit raises an alert and is tagged with the node GNSS fix.
        </p>
        <div className="sigint-actions">
          <button type="button" className="lat-btn ghost" onClick={() => onExport('csv')}>CSV</button>
          <button type="button" className="lat-btn ghost" onClick={() => onExport('kml')}>KML</button>
          <button type="button" className="lat-btn ghost" onClick={() => fileRef.current?.click()}>Import sites</button>
          <input ref={fileRef} type="file" accept=".json,.geojson,application/json" hidden onChange={onFile} />
        </div>
        <DataTable
          ariaLabel="Camera detections"
          emptyLabel="No detections"
          rowKey={(row) => row.id}
          columns={[
            { key: 'id', label: 'ID', render: (row) => row.id },
            { key: 'name', label: 'Name', render: (row) => row.name },
            { key: 'confidence', label: 'Confidence', render: (row) => row.confidence },
            { key: 'rssi', label: 'RSSI', render: (row) => row.rssi },
            { key: 'lat', label: 'Lat', render: (row) => row.lat || '—' },
            { key: 'lon', label: 'Lon', render: (row) => row.lon || '—' },
            { key: 'alert', label: 'Alert', render: (row) => row.alert || '' },
          ]}
          rows={hits}
        />
      </div>
      <SigintRadio mode="cameras" />
      <div className="lat-panel">
        <div className="panel-head"><h3>Imported sites</h3></div>
        <p className="sigint-note">
          Offline layer. Import a GeoJSON file of known ALPR nodes, such as a DeFlock or OpenStreetMap extract. The node does not fetch it.
        </p>
        <DataTable
          ariaLabel="Imported camera sites"
          emptyLabel="No imported sites"
          rowKey={(row, i) => `${row.name}-${i}`}
          columns={[
            { key: 'name', label: 'Name', render: (row) => row.name },
            { key: 'lat', label: 'Lat', render: (row) => row.lat },
            { key: 'lon', label: 'Lon', render: (row) => row.lon },
            { key: 'note', label: 'Note', render: (row) => row.note || '' },
          ]}
          rows={sites}
        />
      </div>
    </div>
  );
}
