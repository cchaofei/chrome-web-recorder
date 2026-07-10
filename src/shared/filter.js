export const DEFAULT_BLOCKLIST = [
  'google-analytics.com',
  'googletagmanager.com',
  'doubleclick.net',
  'hm.baidu.com',
  'cnzz.com',
  'umeng.com',
  'facebook.net',
  'connect.facebook.net',
  'segment.com',
  'mixpanel.com',
  'amplitude.com',
  'sentry.io',
  'bugsnag.com',
];

export function shouldFilter(url, userBlocklist = []) {
  const blocked = [...DEFAULT_BLOCKLIST, ...userBlocklist];
  return blocked.some(s => url.includes(s));
}
