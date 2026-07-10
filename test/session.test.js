import { test } from 'node:test';
import assert from 'node:assert/strict';
import { generateSessionId, defaultSessionName } from '../src/shared/session.js';

test('generateSessionId - 格式 sess_ + 8 位 hex', () => {
  const id = generateSessionId();
  assert.match(id, /^sess_[0-9a-f]{8}$/);
});

test('defaultSessionName - 格式 YYYY-MM-DD-HH-mm 北京时间', () => {
  const name = defaultSessionName(new Date('2026-07-10T06:30:00Z'));
  assert.equal(name, '2026-07-10-14-30');
});
