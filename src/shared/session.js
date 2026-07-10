import { beijingTimestamp } from './time.js';

export function generateSessionId() {
  const bytes = new Uint8Array(4);
  crypto.getRandomValues(bytes);
  const hex = Array.from(bytes, b => b.toString(16).padStart(2, '0')).join('');
  return `sess_${hex}`;
}

export function defaultSessionName(date = new Date()) {
  const ts = beijingTimestamp(date);
  // 2026-07-10T14:30:00.123+08:00 → 2026-07-10-14-30
  return ts.slice(0, 10) + '-' + ts.slice(11, 16).replace(':', '-');
}
