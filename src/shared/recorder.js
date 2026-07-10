export function encodeBody(bytes) {
  // 检测是否含非可打印 ASCII（简单判断：有字节 > 127 或 < 9(除 10/13) 视为二进制）
  let isBinary = false;
  for (const b of bytes) {
    if (b > 126 || (b < 32 && b !== 9 && b !== 10 && b !== 13)) {
      isBinary = true;
      break;
    }
  }
  if (isBinary) {
    // base64
    let bin = '';
    for (const b of bytes) bin += String.fromCharCode(b);
    return { body: btoa(bin), encoding: 'base64' };
  }
  return { body: new TextDecoder().decode(bytes), encoding: 'utf8' };
}

export function buildRecordPayload({
  sessionId, tabId, method, url, requestHeaders = {}, statusCode,
  responseHeaders = {}, body, encoding, resourceType, contentType,
  startedAt, completedAt, durationMs, requestBody, requestBodyEncoding,
}) {
  const payload = {
    session_id: sessionId,
    tab_id: tabId,
    method,
    url,
    request_headers: requestHeaders,
    status_code: statusCode,
    response_headers: responseHeaders,
    resource_type: resourceType,
    content_type: contentType,
    started_at: startedAt,
    completed_at: completedAt,
    duration_ms: durationMs,
  };
  // 请求体
  if (requestBody && requestBody.length > 0) {
    const enc = encodeBody(requestBody);
    payload.request_body = enc.body;
    payload.request_body_encoding = enc.encoding;
  }
  // 响应体（仅动态）
  if (resourceType === 'dynamic' && body && body.length > 0) {
    const enc = encoding ? { body: bodyToBase64(body), encoding } : encodeBody(body);
    payload.response_body = enc.body;
    payload.response_body_encoding = enc.encoding;
    payload.response_body_truncated = false;
  }
  return payload;
}

function bodyToBase64(bytes) {
  let bin = '';
  for (const b of bytes) bin += String.fromCharCode(b);
  return btoa(bin);
}
