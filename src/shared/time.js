const TZ = 'Asia/Shanghai';

export function beijingTimestamp(date = new Date()) {
  // 用 Intl 把 UTC 转成北京时间，再拼毫秒
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: TZ, year: 'numeric', month: '2-digit', day: '2-digit',
    hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false,
  }).formatToParts(date);
  const get = (t) => parts.find(p => p.type === t).value;
  const ms = String(date.getMilliseconds()).padStart(3, '0');
  return `${get('year')}-${get('month')}-${get('day')}T${get('hour')}:${get('minute')}:${get('second')}.${ms}+08:00`;
}
