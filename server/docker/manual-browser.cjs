const fs = require('node:fs');
const { chromium } = require(`${process.env.PLAYWRIGHT_DRIVER_PATH}/package/index.js`);

async function main() {
  const readyFile = '/tmp/manual-browser-ready';
  fs.rmSync(readyFile, { force: true });
  const stateFile = '/login-state/storage-state.json';
  const browser = await chromium.launch({
    headless: false,
    args: ['--no-sandbox', '--disable-gpu', '--remote-debugging-port=9222', '--window-position=0,0', '--window-size=1365,900'],
  });
  browser.on('disconnected', () => process.exit(0));
  for (const signal of ['SIGINT', 'SIGTERM']) {
    process.on(signal, async () => { await browser.close(); process.exit(0); });
  }
  let storageState;
  if (fs.existsSync(stateFile)) {
    storageState = JSON.parse(fs.readFileSync(stateFile, 'utf8'));
    for (const cookie of storageState.cookies || []) delete cookie.partitionKey;
  }
  const context = await browser.newContext({
    viewport: null,
    ...(storageState ? { storageState } : {}),
  });
  const page = await context.newPage();
  const safeEndpoint = raw => { const u = new URL(raw); return `${u.origin}${u.pathname}`; };
  context.on('requestfailed', request => {
    console.log('Request failed:', safeEndpoint(request.url()), request.failure()?.errorText);
  });
  context.on('response', async response => {
    const endpoint = safeEndpoint(response.url());
    if (!/passport|qrcode|check_qr|verify/i.test(endpoint)) return;
    const result = { endpoint, http: response.status() };
    try {
      const body = await response.json();
      for (const key of ['error_code', 'status', 'status_code']) {
        for (const [label, object] of [['root', body], ['data', body?.data]]) {
          const value = object?.[key];
          if (typeof value === 'number' || (typeof value === 'string' && /^\d{1,8}$/.test(value))) result[`${label}.${key}`] = value;
        }
      }
    } catch {}
    console.log('Login response:', JSON.stringify(result));
  });
  fs.writeFileSync(readyFile, 'ready');
  await page.goto('https://www.douyin.com/chat?isPopup=1', {
    waitUntil: 'domcontentloaded', timeout: 60000,
  }).catch(error => console.error(`Initial navigation: ${error.message}`));
  console.log('Manual browser ready; shared login snapshot is loaded on browser restart when available.');
}
main().catch(error => { console.error(error); process.exit(1); });
