// Verify the managed policy in both Chromium modes without external websites.
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { chromium } = require(`${process.env.PLAYWRIGHT_DRIVER_PATH}/package/index.js`);

async function main() {
  const expected = JSON.parse(fs.readFileSync(`${__dirname}/block-external-protocols.json`, 'utf8'));
  for (const directory of ['/etc/chromium', '/etc/opt/chrome', '/etc/opt/chrome_for_testing']) {
    const actual = JSON.parse(fs.readFileSync(`${directory}/policies/managed/block-external-protocols.json`, 'utf8'));
    assert.deepEqual(actual, expected);
  }
  for (const headless of [false, true]) {
    const browser = await chromium.launch({ headless, args: ['--no-sandbox', '--disable-gpu'] });
    try {
      const page = await browser.newPage();
      const response = await page.goto('http://127.0.0.1:6081/vnc.html');
      assert.equal(response.status(), 200);
      await page.goto('data:text/html,<title>policy-check</title>');
      assert.equal(await page.title(), 'policy-check');
      await assert.rejects(
        page.goto('sparkpilot-policy-test://blocked', { timeout: 5000 }),
        /ERR_BLOCKED_BY_ADMINISTRATOR/,
      );
      console.log(`${headless ? 'Headless' : 'Headed'} Chromium: HTTP/Data allowed; external protocol blocked by managed policy`);
    } finally {
      await browser.close();
    }
  }
}
main().catch(error => { console.error(error); process.exit(1); });
