const STATIC_CONTENT_TYPES = [
  'image/', 'text/css', 'application/javascript', 'text/javascript',
  'font/', 'application/font-', 'text/html', 'application/xhtml+xml',
];

const STATIC_EXTENSIONS = [
  '.js', '.css', '.png', '.jpg', '.jpeg', '.gif', '.svg', '.webp', '.ico',
  '.woff', '.woff2', '.ttf', '.eot', '.html', '.map',
];

export function classify(contentType, url) {
  if (contentType) {
    const ct = contentType.toLowerCase().split(';')[0].trim();
    if (STATIC_CONTENT_TYPES.some(s => ct.startsWith(s))) return 'static';
    return 'dynamic';
  }
  // Content-Type 拿不到，看 URL 后缀
  const clean = url.split('?')[0].split('#')[0].toLowerCase();
  if (STATIC_EXTENSIONS.some(ext => clean.endsWith(ext))) return 'static';
  return 'dynamic';
}
