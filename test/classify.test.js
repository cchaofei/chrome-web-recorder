import { test } from 'node:test';
import assert from 'node:assert/strict';
import { classify } from '../src/shared/classify.js';

test('classify - image Content-Type 为 static', () => {
  assert.equal(classify('image/png', 'https://x.com/a.png'), 'static');
});

test('classify - application/json 为 dynamic', () => {
  assert.equal(classify('application/json', '/api/users'), 'dynamic');
});

test('classify - text/event-stream 为 dynamic', () => {
  assert.equal(classify('text/event-stream', '/sse'), 'dynamic');
});

test('classify - Content-Type undefined 用 URL 后缀兜底 .js', () => {
  assert.equal(classify(undefined, '/static/main.abc.js'), 'static');
});

test('classify - Content-Type undefined URL 无后缀默认 dynamic', () => {
  assert.equal(classify(undefined, '/api/noext'), 'dynamic');
});

test('classify - text/html 为 static', () => {
  assert.equal(classify('text/html; charset=utf-8', '/index.html'), 'static');
});

test('classify - application/javascript 为 static', () => {
  assert.equal(classify('application/javascript', '/a.js'), 'static');
});

test('classify - font/woff2 为 static', () => {
  assert.equal(classify('font/woff2', '/a.woff2'), 'static');
});
