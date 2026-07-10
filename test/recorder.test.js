import { test } from 'node:test';
import assert from 'node:assert/strict';
import { buildRecordPayload, encodeBody } from '../src/shared/recorder.js';

test('encodeBody - 文本类返回 utf8', () => {
  const { body, encoding } = encodeBody(new TextEncoder().encode('hello'));
  assert.equal(encoding, 'utf8');
  assert.equal(body, 'hello');
});

test('encodeBody - 二进制字节返回 base64', () => {
  const bytes = new Uint8Array([0xff, 0xfe, 0x00, 0x01]);
  const { body, encoding } = encodeBody(bytes);
  assert.equal(encoding, 'base64');
  assert.equal(body, '//4AAQ==');
});

test('buildRecordPayload - 静态资源无 response_body', () => {
  const payload = buildRecordPayload({
    sessionId: 's1', tabId: 1, method: 'GET', url: 'https://a.com/x.js',
    requestHeaders: { cookie: 'c' }, statusCode: 200,
    responseHeaders: { 'content-type': 'application/javascript' },
    resourceType: 'static', contentType: 'application/javascript',
    startedAt: 't1', completedAt: 't2', durationMs: 50,
  });
  assert.equal(payload.resource_type, 'static');
  assert.equal(payload.response_body, undefined);
  assert.equal(payload.response_body_encoding, undefined);
});

test('buildRecordPayload - 动态资源带 response_body', () => {
  const payload = buildRecordPayload({
    sessionId: 's1', tabId: 1, method: 'GET', url: 'https://a.com/api',
    requestHeaders: {}, statusCode: 200,
    responseHeaders: { 'content-type': 'application/json' },
    body: new TextEncoder().encode('{"k":1}'),
    resourceType: 'dynamic', contentType: 'application/json',
    startedAt: 't1', completedAt: 't2', durationMs: 100,
  });
  assert.equal(payload.resource_type, 'dynamic');
  assert.equal(payload.response_body, '{"k":1}');
  assert.equal(payload.response_body_encoding, 'utf8');
});
