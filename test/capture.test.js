import { test } from 'node:test';
import assert from 'node:assert/strict';
import { concatChunks, headersArrayToObject } from '../src/shared/capture.js';

test('concatChunks - 拼接多个 Uint8Array', () => {
  const result = concatChunks([new Uint8Array([1, 2]), new Uint8Array([3, 4, 5])]);
  assert.deepEqual(Array.from(result), [1, 2, 3, 4, 5]);
});

test('concatChunks - 空数组返回空', () => {
  const result = concatChunks([]);
  assert.equal(result.length, 0);
});

test('headersArrayToObject - chrome 头数组转对象', () => {
  const obj = headersArrayToObject([
    { name: 'Content-Type', value: 'application/json' },
    { name: 'Set-Cookie', value: 'a=1' },
  ]);
  assert.deepEqual(obj, { 'content-type': 'application/json', 'set-cookie': 'a=1' });
});
