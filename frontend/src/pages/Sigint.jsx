import { NavLink, Outlet } from 'react-router-dom';
import './Sigint.css';

const TABS = [
  { to: '/sigint/sdr', label: 'SDR' },
  { to: '/sigint/drones', label: 'Drones' },
  { to: '/sigint/wardrive', label: 'Wardrive' },
  { to: '/sigint/cameras', label: 'Cameras' },
];

export default function SigintPage() {
  return (
    <>
      <div className="lat-topbar">
        <div className="node-id">SIGINT</div>
      </div>
      <div className="lat-view-header">
        <div>
          <h2>SIGINT</h2>
          <div className="crumb">SDR · Remote ID · Wardrive · Cameras</div>
        </div>
      </div>
      <nav className="sigint-tabs" aria-label="SIGINT views">
        {TABS.map((tab) => (
          <NavLink key={tab.to} to={tab.to} className="sigint-tab">
            {tab.label}
          </NavLink>
        ))}
      </nav>
      <Outlet />
    </>
  );
}
