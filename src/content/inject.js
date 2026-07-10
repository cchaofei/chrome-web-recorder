// inject.js - 注入页面 MAIN world，hook fetch/XHR 抓动态资源响应体
// Chrome MV3 不支持 webRequest.filterResponseBody（Firefox 才有），
// 用 content script hook 方式抓 API 响应体。
(function() {
  const SOURCE = 'webrecorder-inject';

  function post(msg) {
    window.postMessage({ source: SOURCE, payload: msg }, '*');
  }

  function headersToObject(headers) {
    if (!headers) return {};
    if (headers instanceof Headers) {
      const obj = {};
      headers.forEach((v, k) => { obj[k] = v; });
      return obj;
    }
    if (Array.isArray(headers)) {
      const obj = {};
      for (const [k, v] of headers) obj[k] = v;
      return obj;
    }
    return { ...headers };
  }

  function arrayBufferToBase64(buf) {
    const bytes = new Uint8Array(buf);
    let bin = '';
    const chunk = 0x8000;
    for (let i = 0; i < bytes.length; i += chunk) {
      bin += String.fromCharCode.apply(null, bytes.subarray(i, i + chunk));
    }
    return btoa(bin);
  }

  function serializeBody(body) {
    if (!body) return null;
    if (typeof body === 'string') return { type: 'text', value: body };
    if (body instanceof URLSearchParams) return { type: 'text', value: body.toString() };
    if (body instanceof FormData) {
      const obj = {};
      for (const [k, v] of body.entries()) obj[k] = typeof v === 'string' ? v : '[file]';
      return { type: 'text', value: JSON.stringify(obj) };
    }
    if (body instanceof ArrayBuffer) return { type: 'base64', value: arrayBufferToBase64(body) };
    if (ArrayBuffer.isView(body)) return { type: 'base64', value: arrayBufferToBase64(body.buffer) };
    if (body instanceof Blob) {
      // Blob 序列化是 async，这里返回占位，fetch hook 用 async 版本
      return { type: 'blob', value: '[blob]' };
    }
    return { type: 'text', value: String(body) };
  }

  async function serializeBodyAsync(body) {
    if (!body) return null;
    if (body instanceof Blob) {
      const buf = await body.arrayBuffer();
      return { type: 'base64', value: arrayBufferToBase64(buf) };
    }
    return serializeBody(body);
  }

  async function readResponseBody(response) {
    const ct = response.headers.get('content-type') || '';
    try {
      if (ct.includes('application/json') || ct.includes('text/') || ct.includes('javascript') || ct.includes('xml')) {
        return { type: 'text', value: await response.clone().text() };
      }
      const buf = await response.clone().arrayBuffer();
      return { type: 'base64', value: arrayBufferToBase64(buf) };
    } catch (e) {
      return null;
    }
  }

  // hook fetch
  const originalFetch = window.fetch;
  window.fetch = async function(input, init) {
    const url = typeof input === 'string' ? input : (input.url || String(input));
    const method = ((init && init.method) || (typeof input === 'object' && input.method) || 'GET').toUpperCase();
    const reqHeaders = headersToObject((init && init.headers) || (typeof input === 'object' ? input.headers : null));
    const reqBody = (init && init.body) ? await serializeBodyAsync(init.body) : null;

    try {
      const response = await originalFetch.apply(this, arguments);
      const respBody = await readResponseBody(response);
      post({
        type: 'record',
        url, method,
        requestHeaders: reqHeaders,
        requestBody: reqBody,
        status: response.status,
        responseHeaders: headersToObject(response.headers),
        responseBody: respBody,
        contentType: response.headers.get('content-type') || '',
        timestamp: Date.now(),
      });
      return response;
    } catch (e) {
      post({
        type: 'record',
        url, method,
        requestHeaders: reqHeaders,
        requestBody: reqBody,
        status: 0,
        responseHeaders: {},
        responseBody: null,
        contentType: '',
        error: e.message,
        timestamp: Date.now(),
      });
      throw e;
    }
  };

  // hook XMLHttpRequest
  const originalOpen = XMLHttpRequest.prototype.open;
  const originalSend = XMLHttpRequest.prototype.send;
  const originalSetHeader = XMLHttpRequest.prototype.setRequestHeader;

  function parseXhrHeaders(allHeaders) {
    const obj = {};
    if (!allHeaders) return obj;
    for (const line of allHeaders.split('\r\n')) {
      const idx = line.indexOf(':');
      if (idx > 0) obj[line.slice(0, idx).trim().toLowerCase()] = line.slice(idx + 1).trim();
    }
    return obj;
  }

  XMLHttpRequest.prototype.open = function(method, url) {
    this._wr = {
      method: (method || 'GET').toUpperCase(),
      url: String(url),
      reqHeaders: {},
      reqBody: null,
    };
    return originalOpen.apply(this, arguments);
  };

  XMLHttpRequest.prototype.setRequestHeader = function(name, value) {
    if (this._wr) this._wr.reqHeaders[String(name)] = String(value);
    return originalSetHeader.apply(this, arguments);
  };

  XMLHttpRequest.prototype.send = function(body) {
    const self = this;
    if (self._wr) {
      self._wr.reqBody = serializeBody(body);

      self.addEventListener('loadend', function() {
        let respBody = null;
        try {
          if (self.responseType === '' || self.responseType === 'text') {
            respBody = { type: 'text', value: self.responseText };
          } else if (self.responseType === 'arraybuffer' || self.responseType === 'blob') {
            respBody = { type: 'base64', value: arrayBufferToBase64(self.response) };
          } else {
            respBody = { type: 'text', value: String(self.response) };
          }
        } catch (e) {
          respBody = null;
        }

        const ct = self.getResponseHeader('content-type') || '';
        post({
          type: 'record',
          url: self._wr.url,
          method: self._wr.method,
          requestHeaders: self._wr.reqHeaders,
          requestBody: self._wr.reqBody,
          status: self.status,
          responseHeaders: parseXhrHeaders(self.getAllResponseHeaders()),
          responseBody: respBody,
          contentType: ct,
          timestamp: Date.now(),
        });
      });
    }
    return originalSend.apply(this, arguments);
  };
})();

