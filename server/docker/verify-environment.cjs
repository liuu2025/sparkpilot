// Environment smoke check only: local content, no login or external messaging.
const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const { chromium } = require(`${process.env.PLAYWRIGHT_DRIVER_PATH}/package/index.js`);

async function main() {
  console.log(execFileSync('go', ['version'], { encoding: 'utf8' }).trim());
  console.log(`Node ${process.version}`);
  assert.equal(execFileSync('sqlite3', [':memory:', 'select 1;'], { encoding: 'utf8' }).trim(), '1');
  const pageResponse = await fetch('http://127.0.0.1:6081/vnc.html');
  assert.equal(pageResponse.status, 200);
  await new Promise((resolve, reject) => {
    const socket = new WebSocket('ws://127.0.0.1:6081/websockify', ['binary']);
    const timeout = setTimeout(() => { socket.close(); reject(new Error('VNC handshake timeout')); }, 5000);
    socket.binaryType = 'arraybuffer';
    socket.onmessage = ({ data }) => {
      clearTimeout(timeout);
      socket.close();
      if (Buffer.from(data).toString().startsWith('RFB ')) resolve();
      else reject(new Error('Invalid VNC handshake'));
    };
    socket.onerror = () => { clearTimeout(timeout); reject(new Error('VNC websocket failed')); };
  });
  const browser = await chromium.launch({ headless: false, args: ['--no-sandbox', '--disable-gpu'] });
  try {
    const page = await browser.newPage();
    await page.setContent('<html><head><title>Environment check</title></head><body>环境验证</body></html>');
    assert.equal(await page.title(), 'Environment check');
    assert.equal(await page.locator('body').innerText(), '环境验证');
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
    assert.ok((await page.screenshot()).length > 1000);
    console.log(`Chromium ${browser.version()}: headed launch and rendering OK`);
  } finally {
    await browser.close();
  }
  console.log('SQLite, noVNC HTTP/WebSocket, Xvfb and Chromium: OK');
}
main().catch(error => { console.error(error); process.exit(1); });
