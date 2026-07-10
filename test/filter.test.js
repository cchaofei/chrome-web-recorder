import { test } from 'node:test';
import assert from 'node:assert/strict';
import { shouldFilter, DEFAULT_BLOCKLIST } from '../src/shared/filter.js';

test('shouldFilter - baidu 统计被过滤', () => {
  assert.equal(shouldFilter('https://hm.baidu.com/hm.js?x=1'), true);
});

test('shouldFilter - 普通业务 API 保留', () => {
  assert.equal(shouldFilter('https://api.example.com/users'), false);
});

test('shouldFilter - 用户自定义屏蔽子串', () => {
  assert.equal(shouldFilter('https://track.example.com/ev', ['track.']), true);
});

test('shouldFilter - 用户自定义不命中则保留', () => {
  assert.equal(shouldFilter('https://api.example.com/users', ['track.']), false);
});

test('DEFAULT_BLOCKLIST - 非空数组', () => {
  assert.ok(Array.isArray(DEFAULT_BLOCKLIST));
  assert.ok(DEFAULT_BLOCKLIST.length > 0);
  assert.ok(DEFAULT_BLOCKLIST.includes('hm.baidu.com'));
});
