// Nav link that wraps the route change in the native View Transition API
// when the browser has it and the operator has not asked for reduced motion.
// Unsupported browsers fall through to a normal navigation.

import { flushSync } from 'react-dom';
import { NavLink, useNavigate } from 'react-router-dom';

function motionAllowed() {
  if (typeof document === 'undefined' || typeof document.startViewTransition !== 'function') {
    return false;
  }
  if (typeof window.matchMedia !== 'function') return true;
  return !window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

export default function LatLink({ to, onClick, ...props }) {
  const navigate = useNavigate();

  const handleClick = (event) => {
    if (onClick) onClick(event);
    if (event.defaultPrevented) return;
    if (event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
    if (!motionAllowed()) return;
    event.preventDefault();
    document.startViewTransition(() => {
      flushSync(() => {
        navigate(to);
      });
    });
  };

  return <NavLink to={to} onClick={handleClick} {...props} />;
}
