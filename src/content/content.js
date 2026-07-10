// 接收 inject.js（MAIN world）的 fetch/XHR 抓取记录，转发给 service worker
window.addEventListener('message', (event) => {
  if (event.source !== window) return;
  if (!event.data || event.data.source !== 'webrecorder-inject') return;
  chrome.runtime.sendMessage({ type: 'DYNAMIC_RECORD', payload: event.data.payload }).catch(() => {});
});

let floatbar = null;

chrome.runtime.onMessage.addListener((msg) => {
  if (msg.type === 'REC_STATE') {
    if (msg.state === 'RECORDING') {
      showFloatbar(msg.sessionName, msg.count);
    } else {
      hideFloatbar();
    }
  }
});

// 启动时查当前状态
chrome.runtime.sendMessage({ type: 'GET_STATE' }, (state) => {
  if (state && state.mode === 'RECORDING') {
    showFloatbar(state.sessionName, state.count);
  }
});

function showFloatbar(name, count) {
  if (floatbar) {
    floatbar.querySelector('.count').textContent = count;
    floatbar.querySelector('.name').textContent = name;
    return;
  }
  floatbar = document.createElement('div');
  floatbar.id = 'webrecorder-floatbar';
  floatbar.style.cssText = `
    position: fixed; top: 12px; right: 12px; z-index: 2147483647;
    background: rgba(0,0,0,0.85); color: #fff; padding: 6px 10px;
    border-radius: 4px; font: 12px/1.4 -apple-system, sans-serif;
    display: flex; align-items: center; gap: 8px;
    box-shadow: 0 2px 8px rgba(0,0,0,0.3);
  `;
  floatbar.innerHTML = `
    <span style="color:#ff4444">●</span>
    <span class="name" style="max-width:120px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap"></span>
    <span class="count" style="background:#ff4444;color:#fff;padding:1px 6px;border-radius:8px;font-weight:bold"></span>
    <span class="close" style="cursor:pointer;opacity:0.6">✕</span>
  `;
  floatbar.querySelector('.name').textContent = name;
  floatbar.querySelector('.count').textContent = count;
  floatbar.querySelector('.close').onclick = () => {
    chrome.runtime.sendMessage({ type: 'FLOATBAR_STOP' });
  };
  document.documentElement.appendChild(floatbar);
}

function hideFloatbar() {
  if (floatbar) {
    floatbar.remove();
    floatbar = null;
  }
}
