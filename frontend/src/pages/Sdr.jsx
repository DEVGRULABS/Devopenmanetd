// SDR tab. One RTL-SDR dongle, one owner. Spectrum defaults sit in VHF
// (108–174 MHz) so the page never writes HaLow 902–928 MHz settings.

import { useCallback, useRef, useState } from 'react';
import { useVisibleInterval } from '../hooks/useVisibleInterval.js';
import { fetchSdrStatus, startSdr, stopSdr } from '../services/sdrApi.js';
import './Sdr.css';

const MODES = [
  { id: 'idle', label: 'Idle' },
  { id: 'spectrum', label: 'Spectrum' },
  { id: 'adsb', label: 'ADS-B' },
  { id: 'ais', label: 'AIS' },
];

const POLL_MS = 1000;
const SHOT = import.meta.env.DEV
  && typeof window !== 'undefined'
  && new URLSearchParams(window.location.search).get('shot') === '1';
const SHOT_STATUS = {
  mode: 'idle',
  device_present: true,
  device_name: 'RTL-SDR',
  halow_untouched: true,
  spectrum: [],
};

export default function SdrPage({ embedded = false }) {
  const [status, setStatus] = useState(SHOT ? SHOT_STATUS : null);
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [startMhz, setStartMhz] = useState('108');
  const [endMhz, setEndMhz] = useState('174');
  const [gain, setGain] = useState('0');
  const canvasRef = useRef(null);
  const rowsRef = useRef([]);

  const refresh = useCallback(async () => {
    if (SHOT) return;
    try {
      const next = await fetchSdrStatus();
      setStatus(next);
      setError('');
      if (next?.mode === 'spectrum' && Array.isArray(next.spectrum) && next.spectrum.length > 0) {
        rowsRef.current = rowsRef.current.concat([next.spectrum]).slice(-64);
        paintWaterfall(canvasRef.current, rowsRef.current);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'SDR status failed');
    }
  }, []);

  useVisibleInterval(refresh, POLL_MS);

  const onStart = useCallback(async (mode) => {
    setBusy(true);
    setError('');
    try {
      if (mode === 'idle') {
        rowsRef.current = [];
        await stopSdr();
      } else {
        const body = { mode };
        if (mode === 'spectrum') {
          body.start_hz = Math.round(Number(startMhz) * 1_000_000);
          body.end_hz = Math.round(Number(endMhz) * 1_000_000);
          body.bin_hz = 10_000;
          body.gain = Math.round(Number(gain) || 0);
        }
        if (mode !== 'spectrum') rowsRef.current = [];
        await startSdr(body);
      }
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'SDR command failed');
    } finally {
      setBusy(false);
    }
  }, [endMhz, gain, refresh, startMhz]);

  const mode = status?.mode || 'idle';
  const deviceLabel = status?.device_present
    ? (status.device_name || 'RTL-SDR')
    : 'No dongle';
  const adsbHref = `${window.location.protocol}//${window.location.hostname}:8090`;

  return (
    <>
      {!embedded && (
        <>
          <div className="lat-topbar">
            <div className="node-id">SDR</div>
            <div className="chips">
              <span className={`lat-chip ${status?.device_present ? 'ok' : 'warn'}`}>
                <span className="dot" /> {deviceLabel}
              </span>
              <span className={`lat-chip ${mode === 'idle' ? '' : 'accent'}`}>
                <span className="dot" /> {mode.toUpperCase()}
              </span>
            </div>
          </div>
          <div className="lat-view-header">
            <div>
              <h2>SDR</h2>
              <div className="crumb">One dongle · one owner</div>
            </div>
          </div>
        </>
      )}
      <div className="lat-body grid-2x">
        <div className="lat-panel">
          <div className="panel-head"><h3>Mode</h3></div>
          <div className="sdr-modes" role="radiogroup" aria-label="SDR mode">
            {MODES.map((item) => (
              <button
                key={item.id}
                type="button"
                className={`lat-btn${mode === item.id ? ' primary' : ''}`}
                aria-pressed={mode === item.id}
                disabled={busy}
                onClick={() => onStart(item.id)}
              >
                {item.label}
              </button>
            ))}
          </div>
          <div className="sdr-range">
            <div className="lat-field">
              <label htmlFor="sdr-start">Start MHz</label>
              <input id="sdr-start" className="lat-input" inputMode="decimal" value={startMhz} onChange={(e) => setStartMhz(e.target.value)} />
            </div>
            <div className="lat-field">
              <label htmlFor="sdr-end">End MHz</label>
              <input id="sdr-end" className="lat-input" inputMode="decimal" value={endMhz} onChange={(e) => setEndMhz(e.target.value)} />
            </div>
            <div className="lat-field">
              <label htmlFor="sdr-gain">Gain dB</label>
              <input id="sdr-gain" className="lat-input" inputMode="numeric" value={gain} onChange={(e) => setGain(e.target.value)} />
            </div>
          </div>
          <div className="lat-alert">902–928 MHz HaLow settings are not modified. Spectrum default is 108–174 MHz. Gain 0 is automatic.</div>
          {error && <div className="lat-alert crit">{error}</div>}
          {mode === 'adsb' && (
            <a className="lat-btn" href={adsbHref}>dump1090 :8090</a>
          )}
          {mode === 'ais' && (
            <>
              <div className="kv"><span className="k">Feed</span><span className="v">{status?.ais_feed || 'udp://127.0.0.1:10110'}</span></div>
              <div className="lat-alert">aiscot reads this UDP port when that package is installed and enabled. Neither rtl_ais nor aiscot starts at boot.</div>
              {(status?.ais_sentences ?? []).map((line, index) => (
                <div key={`${index}-${line}`} className="sdr-nmea">{line}</div>
              ))}
            </>
          )}
        </div>
        <div className="lat-panel">
          <div className="panel-head"><h3>Spectrum</h3></div>
          <canvas ref={canvasRef} className="sdr-waterfall" width="640" height="240" aria-label="Spectrum waterfall" />
          {mode !== 'spectrum' && <div className="sdr-empty">No spectrum scan.</div>}
        </div>
      </div>
    </>
  );
}

function paintWaterfall(canvas, rows) {
  if (!canvas || rows.length === 0) return;
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const styles = getComputedStyle(document.documentElement);
  const bg = styles.getPropertyValue('--bg').trim() || '#07080a';
  const accent = styles.getPropertyValue('--accent').trim() || '#5eb0ff';
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  const rowH = Math.max(1, Math.floor(canvas.height / rows.length));
  rows.forEach((bins, row) => {
    const colW = canvas.width / bins.length;
    bins.forEach((bin, col) => {
      const db = Number(bin.dbm);
      const norm = Math.max(0, Math.min(1, (db + 80) / 60));
      ctx.globalAlpha = 0.25 + norm * 0.75;
      ctx.fillStyle = accent;
      ctx.fillRect(Math.floor(col * colW), row * rowH, Math.ceil(colW), rowH);
    });
  });
  ctx.globalAlpha = 1;
}
