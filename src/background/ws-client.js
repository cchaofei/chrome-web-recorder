// WebSocket control client.
//
// Connects to service-go's WS control server (:9131) and receives navigate /
// evaluate commands. MV3 service worker is destroyed after 30s of inactivity,
// so reconnection is driven by the keep-alive alarm in service-worker.js
// (not setTimeout, which would be killed by worker shutdown).

const RECEIVER_URL = 'http://127.0.0.1:9130';

let ws = null;
let connected = false;

export async function connect() {
  // 先拿端口配置（支持环境变量改端口）
  let wsPort = 9131;
  try {
    const resp = await fetch(`${RECEIVER_URL}/config`);
    const cfg = await resp.json();
    wsPort = cfg.ws_port || 9131;
  } catch (e) {
    // receiver 没起，稍后由 alarm 触发重连
    return;
  }

  try {
    ws = new WebSocket(`ws://127.0.0.1:${wsPort}/ws`);
    ws.onopen = () => { connected = true; console.log('[ws] connected'); };
    ws.onclose = () => {
      connected = false;
      ws = null;
      // 断线重连由 alarm 触发，这里不直接 setTimeout 避免 service worker 销毁
    };
    ws.onerror = () => {
      try { ws.close(); } catch (e) {}
    };
    ws.onmessage = (event) => {
      const cmd = JSON.parse(event.data);
      handleCommand(cmd).then((resp) => {
        if (ws && ws.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify(resp));
        }
      });
    };
  } catch (e) {
    console.error('[ws] connect failed:', e);
  }
}

export function isConnected() {
  return connected;
}

export function disconnect() {
  if (ws) {
    try { ws.close(); } catch (e) {}
    ws = null;
    connected = false;
  }
}

async function handleCommand(cmd) {
  const { id, type, tabId, payload } = cmd;
  let result, ok = true, error;
  try {
    // Go 的 TabID int 未设置时为 0，JS 里 0 是 falsy → 用当前激活 tab
    const targetTabId = tabId || (await getActiveTabId());
    if (!targetTabId) {
      throw new Error('no active tab');
    }

    if (type === 'navigate') {
      const { url } = payload;
      await chrome.tabs.update(targetTabId, { url });
      result = await waitForTabComplete(targetTabId, 30000);
    } else if (type === 'evaluate') {
      const { script, timeout = 10 } = payload;
      result = await runEvaluate(targetTabId, script, timeout * 1000);
    } else {
      throw new Error(`unknown command type: ${type}`);
    }
  } catch (e) {
    ok = false;
    error = e.message;
  }
  return { id, ok, result, error };
}

async function getActiveTabId() {
  const tabs = await chrome.tabs.query({ active: true, currentWindow: true });
  return tabs[0]?.id;
}

function waitForTabComplete(tabId, timeoutMs) {
  return new Promise((resolve, reject) => {
    const timer = setTimeout(() => {
      chrome.tabs.onUpdated.removeListener(listener);
      reject(new Error('navigate timeout'));
    }, timeoutMs);

    function listener(id, change) {
      if (id === tabId && change.status === 'complete') {
        clearTimeout(timer);
        chrome.tabs.onUpdated.removeListener(listener);
        chrome.tabs.get(tabId, (tab) => {
          resolve({ finalUrl: tab.url, title: tab.title });
        });
      }
    }
    chrome.tabs.onUpdated.addListener(listener);
  });
}

async function runEvaluate(tabId, script, timeoutMs) {
  const evalPromise = chrome.scripting.executeScript({
    target: { tabId },
    world: 'ISOLATED',
    func: new Function('return (' + script + ')()'),
  });
  const timeoutPromise = new Promise((_, reject) =>
    setTimeout(() => reject(new Error('evaluate timeout')), timeoutMs)
  );
  const results = await Promise.race([evalPromise, timeoutPromise]);
  if (!results || results.length === 0) {
    return null;
  }
  return results[0].result;
}
