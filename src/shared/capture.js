export function concatChunks(chunks) {
  if (chunks.length === 0) return new Uint8Array(0);
  const total = chunks.reduce((s, c) => s + c.length, 0);
  const out = new Uint8Array(total);
  let offset = 0;
  for (const c of chunks) {
    out.set(c, offset);
    offset += c.length;
  }
  return out;
}

// chrome.webRequest 的 headers 是 [{name, value}] 数组，转成小写 key 的对象
export function headersArrayToObject(headers) {
  const obj = {};
  if (!headers) return obj;
  for (const h of headers) {
    obj[h.name.toLowerCase()] = h.value;
  }
  return obj;
}
