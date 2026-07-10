import { generateSessionId, defaultSessionName } from '../shared/session.js';
import { beijingTimestamp } from '../shared/time.js';

const RECEIVER_URL = 'http://127.0.0.1:9130';

// 录制状态
let state = { mode: 'IDLE', sessionId: null, tabId: null, sessionName: null, count: 0 };
// recordMap: requestId -> { method, url, requestBody, requestHeaders, startedAt, filter, chunks }
const recordMap = new Map();

// popup → service worker 消息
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
    sendResponse(state);
    return false;
  }
});

async function startRecord(name, tabScope) {
  if (state.mode === 'RECORDING') {
    return { ok: false, error: 'already recording' };
  }
  const sessionId = generateSessionId();
  const sessionName = name || defaultSessionName();
  const tabId = tabScope === 'current' ? (await chrome.tabs.query({ active: true }))[0].id : null;

  state = { mode: 'RECORDING', sessionId, tabId, sessionName, count: 0 };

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
}

// webRequest 监听器在 Task 12 注册
function registerWebRequestListeners(tabId) {}
function unregisterWebRequestListeners() {}

// content → service worker 消息（浮标点 × 停止）
chrome.runtime.onMessage.addListener((msg) => {
  if (msg.type === 'FLOATBAR_STOP') {
    stopRecord();
  }
});
