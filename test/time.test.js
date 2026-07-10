import { test } from 'node:test';
import assert from 'node:assert/strict';
import { beijingTimestamp } from '../src/shared/time.js';

test('beijingTimestamp - 返回 +08:00 时区 ISO8601', () => {
  const ts = beijingTimestamp(new Date('2026-07-10T06:30:00.123Z'));
  assert.equal(ts, '2026-07-10T14:30:00.123+08:00');
});

test('beijingTimestamp - 不传参数用当前时间', () => {
  const ts = beijingTimestamp();
  assert.match(ts, /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}\+08:00$/);
});
