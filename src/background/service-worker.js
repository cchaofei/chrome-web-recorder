import { generateSessionId, defaultSessionName } from '../shared/session.js';
import { beijingTimestamp } from '../shared/time.js';
import { classify } from '../shared/classify.js';
import { shouldFilter } from '../shared/filter.js';
import { concatChunks, headersArrayToObject } from '../shared/capture.js';
import { buildRecordPayload, encodeBody } from '../shared/recorder.js';
import * as wsClient from './ws-client.js';

const RECEIVER_URL = 'http://127.0.0.1:9130';

// 启动时连接 WS 控制通道（接收 service-go 转发的 navigate/evaluate 命令）
wsClient.connect();

// keep-alive：18s 检查一次，断线重连。
// MV3 service worker 30s 销毁，chrome.alarms 不受销毁影响，触发时唤醒 worker。
chrome.alarms.create('ws-keepalive', { periodInMinutes: 0.3 });
chrome.alarms.onAlarm.addListener((alarm) => {
  if (alarm.name === 'ws-keepalive') {
    if (!wsClient.isConnected()) {
      wsClient.connect();
    }
  }
});

// 录制状态
let state = { mode: 'IDLE', sessionId: null, tabId: null, sessionName: null, count: 0 };
// recordMap: requestId -> { method, url, requestBody, requestHeaders, startedAt, filter, chunks }
const recordMap = new Map();

// 用户过滤配置（从 chrome.storage 读）
let filterConfig = { filterThirdParty: true, extraBlocklist: [] };

// 启动时读过滤配置
chrome.storage.local.get(['filterConfig'], (result) => {
  if (result.filterConfig) {
    filterConfig = { ...filterConfig, ...result.filterConfig };
  }
});

// MV3 service worker 会被销毁，启动时从 storage 恢复录制状态 + 重新注册监听器
chrome.storage.local.get(['recordingState'], (result) => {
  if (result.recordingState && result.recordingState.mode === 'RECORDING') {
    state = result.recordingState;
    registerWebRequestListeners(state.tabId);
    console.log('[webrecorder] 恢复录制状态:', state.sessionId);
  }
});

// popup → service worker 消息（合并到一个 listener，避免多 listener 冲突）
chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
  if (msg.type === 'START_RECORD') {
    startRecord(msg.sessionName, msg.tabScope).then(sendResponse);
    return true; // async response
  }
  if (msg.type === 'STOP_RECORD') {
    stopRecord().then(sendResponse);
    return true;
  }
  if (msg.type === 'GET_STATE') {
    // service worker 可能重启过，内存 state 是 IDLE 但 storage 还在录制——先恢复
    handleGetState().then(sendResponse);
    return true;
  }
  if (msg.type === 'FLOATBAR_STOP') {
    stopRecord();
    return false;
  }
  if (msg.type === 'UPDATE_FILTER') {
    filterConfig = { ...filterConfig, ...msg.filterConfig };
    chrome.storage.local.set({ filterConfig });
    return false;
  }
  if (msg.type === 'DYNAMIC_RECORD') {
    handleResponseBody(msg.payload);
    return false;
  }
});

async function handleGetState() {
  // service worker 可能重启过，内存 state 是 IDLE 但 storage 还在录制——先恢复
  if (state.mode !== 'RECORDING') {
    const result = await chrome.storage.local.get('recordingState');
    if (result.recordingState && result.recordingState.mode === 'RECORDING') {
      state = result.recordingState;
      registerWebRequestListeners(state.tabId);
      console.log('[webrecorder] GET_STATE 触发恢复:', state.sessionId, 'count:', state.count);
    }
  }
  return state;
}

async function startRecord(name, tabScope) {
  if (state.mode === 'RECORDING') {
    return { ok: false, error: 'already recording' };
  }
  const sessionId = generateSessionId();
  const sessionName = name || defaultSessionName();
  const tabId = tabScope === 'current' ? (await chrome.tabs.query({ active: true, currentWindow: true }))[0].id : null;

  state = { mode: 'RECORDING', sessionId, tabId, sessionName, count: 0 };
  // 持久化到 storage，service worker 销毁重启后能恢复
  chrome.storage.local.set({ recordingState: state });

  // POST /session
  try {
    await fetch(`${RECEIVER_URL}/session`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        id: sessionId, name: sessionName,
        tab_scope: tabScope === 'current' ? 'current' : 'all',
        started_at: beijingTimestamp(),
      }),
    });
  } catch (e) {
    state = { mode: 'IDLE' };
    return { ok: false, error: 'receiver not running: ' + e.message };
  }

  registerWebRequestListeners(tabId);
  broadcastState();
  return { ok: true, sessionId, sessionName };
}

async function stopRecord() {
  if (state.mode !== 'RECORDING') {
    return { ok: false, error: 'not recording' };
  }
  unregisterWebRequestListeners();
  try {
    await fetch(`${RECEIVER_URL}/session/end`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id: state.sessionId, ended_at: beijingTimestamp() }),
    });
  } catch (e) {
    // 即使 receiver 不响应也停止本地状态
  }
  state = { mode: 'IDLE' };
  chrome.storage.local.remove('recordingState');
  recordMap.clear();
  broadcastState();
  return { ok: true };
}

function broadcastState() {
  chrome.tabs.query({}, (tabs) => {
    for (const tab of tabs) {
      chrome.tabs.sendMessage(tab.id, {
        type: 'REC_STATE', state: state.mode,
        sessionId: state.sessionId, sessionName: state.sessionName,
        count: state.count,
      }).catch(() => {});
    }
  });
  // 同时发给 popup（extension page）
  chrome.runtime.sendMessage({
    type: 'REC_STATE', state: state.mode,
    sessionId: state.sessionId, sessionName: state.sessionName,
    count: state.count,
  }).catch(() => {});  // 没 popup 监听时静默
}

// webRequest 五阶段监听
function registerWebRequestListeners(scopeTabId) {
  // Chrome webRequest filter 必须含 urls（即使要限定 tab）
  const filter = { urls: ['<all_urls>'] };
  if (scopeTabId) filter.tabId = scopeTabId;
  const reqOpt = ['requestBody', 'extraHeaders'];
  const hdrOpt = ['requestHeaders', 'extraHeaders'];

  chrome.webRequest.onBeforeRequest.addListener(onBefore, filter, reqOpt);
  chrome.webRequest.onSendHeaders.addListener(onSend, filter, hdrOpt);
  chrome.webRequest.onHeadersReceived.addListener(onHeaders, filter, ['responseHeaders']);
  chrome.webRequest.onCompleted.addListener(onComplete, filter, ['responseHeaders']);
  chrome.webRequest.onErrorOccurred.addListener(onError, filter);

  // 保存引用，供注销用
  registerWebRequestListeners._handlers = { onBefore, onSend, onHeaders, onComplete, onError, filter };
}

function unregisterWebRequestListeners() {
  const h = registerWebRequestListeners._handlers;
  if (!h) return;
  chrome.webRequest.onBeforeRequest.removeListener(h.onBefore);
  chrome.webRequest.onSendHeaders.removeListener(h.onSend);
  chrome.webRequest.onHeadersReceived.removeListener(h.onHeaders);
  chrome.webRequest.onCompleted.removeListener(h.onComplete);
  chrome.webRequest.onErrorOccurred.removeListener(h.onError);
  // 清理所有 filter
  for (const entry of recordMap.values()) {
    if (entry.filter) {
      try { entry.filter.disconnect(); } catch (e) {}
    }
  }
  recordMap.clear();
  registerWebRequestListeners._handlers = null;
}

function onBefore(details) {
  if (shouldFilter(details.url, filterConfig.extraBlocklist) && filterConfig.filterThirdParty) {
    return; // 被过滤，不录
  }
  // 解析请求体
  let requestBody = null;
  if (details.requestBody && details.requestBody.raw && details.requestBody.raw.length > 0) {
    const buf = details.requestBody.raw[0].bytes;
    requestBody = new Uint8Array(buf);
  }
  recordMap.set(details.requestId, {
    method: details.method,
    url: details.url,
    tabId: details.tabId,
    requestBody,
    requestHeaders: {},
    startedAt: beijingTimestamp(),
    filter: null,
    chunks: [],
  });
}

function onSend(details) {
  const entry = recordMap.get(details.requestId);
  if (!entry) return;
  entry.requestHeaders = headersArrayToObject(details.requestHeaders);
}

function onHeaders(details) {
  const entry = recordMap.get(details.requestId);
  if (!entry) return;
  const respHeaders = headersArrayToObject(details.responseHeaders);
  const contentType = respHeaders['content-type'];
  const kind = classify(contentType, details.url);

  entry.contentType = contentType;
  entry.responseHeaders = respHeaders;
  entry.resourceType = kind;
  // dynamic 的 responseBody 标记为 undefined，等 content script 补；
  // static 的 responseBody 为 null（不需要）
  entry.responseBody = (kind === 'dynamic') ? undefined : null;
}

async function onComplete(details) {
  const entry = recordMap.get(details.requestId);
  if (!entry) return;

  // dynamic 等待 content script (inject.js) 的响应体，超时 5s
  if (entry.resourceType === 'dynamic' && entry.responseBody === undefined) {
    await new Promise((resolve) => {
      const timeout = setTimeout(() => {
        entry.responseBody = null;  // 超时无响应体，只存元数据
        resolve();
      }, 5000);
      const check = () => {
        if (entry.responseBody !== undefined) {
          clearTimeout(timeout);
          resolve();
        } else {
          setTimeout(check, 50);
        }
      };
      check();
    });
  }

  const completedAt = beijingTimestamp();

  // 请求体编码（webRequest 抓的 Uint8Array）
  let reqBody = null, reqBodyEnc = null;
  if (entry.requestBody && entry.requestBody.length > 0) {
    const enc = encodeBody(entry.requestBody);
    reqBody = enc.body;
    reqBodyEnc = enc.encoding === 'utf8' ? 'utf8' : 'base64';
  }

  // 响应体（content script 已编码 {type, value}）
  let respBody = null, respBodyEnc = null;
  if (entry.responseBody) {
    respBody = entry.responseBody.value;
    respBodyEnc = entry.responseBody.type === 'base64' ? 'base64' : 'utf8';
  }

  const payload = {
    session_id: state.sessionId,
    tab_id: entry.tabId,
    method: entry.method,
    url: entry.url,
    request_headers: entry.requestHeaders,  // webRequest 抓的完整 headers
    request_body: reqBody,
    request_body_encoding: reqBodyEnc,
    status_code: details.statusCode,
    response_headers: entry.responseHeaders,
    response_body: respBody,
    response_body_encoding: respBodyEnc,
    response_body_truncated: false,
    resource_type: entry.resourceType,
    content_type: entry.contentType,
    started_at: entry.startedAt,
    completed_at: completedAt,
    duration_ms: 0,
  };

  try {
    await fetch(`${RECEIVER_URL}/record`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    state.count++;
    chrome.storage.local.set({ recordingState: state });
    broadcastState();
  } catch (e) {
    console.error('POST /record failed:', e);
  }

  recordMap.delete(details.requestId);
}

// content script (inject.js) hook fetch/XHR 抓的响应体，存到匹配的 webRequest entry
function handleResponseBody(payload) {
  if (state.mode !== 'RECORDING') return;
  if (shouldFilter(payload.url, filterConfig.extraBlocklist) && filterConfig.filterThirdParty) return;

  // 在 recordMap 找匹配 entry（URL + method + responseBody 未设）
  for (const entry of recordMap.values()) {
    if (entry.url === payload.url && entry.method === payload.method && entry.responseBody === undefined) {
      entry.responseBody = payload.responseBody;
      return;
    }
  }
  // 没匹配（webRequest 没抓到该请求，或 onCompleted 已超时删了 entry）
}

function onError(details) {
  const entry = recordMap.get(details.requestId);
  if (entry && entry.filter) {
    try { entry.filter.disconnect(); } catch (e) {}
  }
  recordMap.delete(details.requestId);
}
