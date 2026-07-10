import { defaultSessionName } from '../shared/session.js';

const idleView = document.getElementById('idle-view');
const recView = document.getElementById('recording-view');
const nameInput = document.getElementById('session-name');
const startBtn = document.getElementById('start-btn');
const stopBtn = document.getElementById('stop-btn');
const filterThirdParty = document.getElementById('filter-third-party');
const extraBlocklist = document.getElementById('extra-blocklist');

// 初始化 session 名默认值
nameInput.placeholder = defaultSessionName();

// 读过滤配置
chrome.storage.local.get(['filterConfig'], (result) => {
  const cfg = result.filterConfig || {};
  if (cfg.filterThirdParty === false) filterThirdParty.checked = false;
  if (cfg.extraBlocklist) extraBlocklist.value = cfg.extraBlocklist.join(', ');
});

// 查当前状态，切视图
chrome.runtime.sendMessage({ type: 'GET_STATE' }, (state) => {
  if (state && state.mode === 'RECORDING') {
    showRecording(state.sessionName, state.count);
  } else {
    showIdle();
  }
});

// 监听状态更新（录制中实时刷新计数）
chrome.runtime.onMessage.addListener((msg) => {
  if (msg.type === 'REC_STATE') {
    if (msg.state === 'RECORDING') {
      showRecording(msg.sessionName, msg.count);
    } else {
      showIdle();
    }
  }
});

startBtn.addEventListener('click', async () => {
  const name = nameInput.value.trim();
  const scope = document.querySelector('input[name="scope"]:checked').value;
  // 保存过滤配置
  const filterConfig = {
    filterThirdParty: filterThirdParty.checked,
    extraBlocklist: extraBlocklist.value.split(',').map(s => s.trim()).filter(Boolean),
  };
  chrome.runtime.sendMessage({ type: 'UPDATE_FILTER', filterConfig });
  // 开始录制
  chrome.runtime.sendMessage(
    { type: 'START_RECORD', sessionName: name, tabScope: scope },
    (resp) => {
      if (resp && resp.ok) {
        showRecording(resp.sessionName, 0);
      } else {
        alert(resp?.error || '开始录制失败');
      }
    }
  );
});

stopBtn.addEventListener('click', () => {
  chrome.runtime.sendMessage({ type: 'STOP_RECORD' }, () => {
    showIdle();
  });
});

function showIdle() {
  idleView.hidden = false;
  recView.hidden = true;
}

function showRecording(name, count) {
  idleView.hidden = true;
  recView.hidden = false;
  document.getElementById('cur-name').textContent = name;
  document.getElementById('cur-count').textContent = count;
}
