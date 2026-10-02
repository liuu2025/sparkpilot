const fs = require('node:fs');

const { chromium } = require(`${process.env.PLAYWRIGHT_DRIVER_PATH}/package/index.js`);

const chatURL = 'https://www.douyin.com/chat?isPopup=1';
const stateFile = process.env.SPARKPILOT_STORAGE_STATE || '/login-state/storage-state.json';
const expectedUID = process.env.SPARKPILOT_EXPECTED_UID;
const sampleCount = Number(process.env.SPARKPILOT_SAMPLE_COUNT || 5);
const hardTimeoutMs = Number(process.env.SPARKPILOT_SAMPLE_TIMEOUT_MS || 300000);
const sampleIntervalMs = 750;

if (!expectedUID) throw new Error('SPARKPILOT_EXPECTED_UID is required');

const sleep = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds));
const elapsed = started => Math.round(Number(process.hrtime.bigint() - started) / 1e6);

async function inspect(page) {
  return page.evaluate(async () => {
    const result = {
      account_uid: '',
      sdk_container_available: false,
      conversation_manager_available: false,
      conversation_store_available: false,
      loading: true,
      conversation_count: 0,
      sorted_count: 0,
      pinned_count: 0,
      last_state_error: '',
    };
    try {
      const key = Object.keys(window).find(name => name.startsWith('__VMOK_@pc-im/im:'));
      result.sdk_container_available = Boolean(key);
      if (!key) {
        result.last_state_error = 'im_container_unavailable';
        return result;
      }
      const factory = await Promise.race([
        window[key].get('.'),
        new Promise((_, reject) => setTimeout(() => reject(new Error('im_factory_timeout')), 2000)),
      ]);
      const context = factory().Context.getInstance();
      const manager = context?.imSdkService?.conversationManager;
      const store = context?.store?.conversationStore;
      result.conversation_manager_available = Boolean(manager);
      result.conversation_store_available = Boolean(store);
      result.account_uid = String(context?.store?.usersInfoStore?.curLoginUserInfo?.uid || '');
      if (!manager || !store) {
        result.last_state_error = 'im_context_unavailable';
        return result;
      }
      const conversations = manager.getAllConversationList();
      result.loading = store.isLoading === true;
      result.conversation_count = Array.isArray(conversations) ? conversations.length : 0;
      result.sorted_count = Array.isArray(store.sortedConversationIdList) ? store.sortedConversationIdList.length : 0;
      result.pinned_count = Array.isArray(conversations)
        ? conversations.filter(item => item?.isStickOnTop === true).length
        : 0;
      return result;
    } catch (error) {
      result.last_state_error = String(error?.message || 'im_state_read_failed');
      return result;
    }
  });
}

async function runSample(number, storageState) {
  const processStarted = process.hrtime.bigint();
  let browser;
  const result = {
    sample_number: number,
    browser_launch_ms: null,
    dom_content_loaded_ms: null,
    first_correct_uid_ms: null,
    im_container_available_ms: null,
    im_context_available_ms: null,
    first_conversation_ms: null,
    loading_false_ms: null,
    first_stable_state_ms: null,
    conversation_count: 0,
    sorted_count: 0,
    pinned_count: 0,
    last_state_error: '',
    navigation_error: '',
    timed_out: false,
  };
  try {
    browser = await chromium.launch({
      headless: false,
      args: ['--no-sandbox', '--disable-gpu', '--window-size=1365,900'],
    });
    const context = await browser.newContext({
      storageState,
      locale: 'zh-CN',
      timezoneId: 'Asia/Shanghai',
      viewport: { width: 1365, height: 800 },
    });
    const page = await context.newPage();
    result.browser_launch_ms = elapsed(processStarted);

    const gotoStarted = process.hrtime.bigint();
    try {
      await page.goto(chatURL, { waitUntil: 'domcontentloaded', timeout: hardTimeoutMs });
      result.dom_content_loaded_ms = elapsed(gotoStarted);
    } catch (error) {
      result.navigation_error = String(error?.message || error);
    }

    let lastCount = -1;
    let stableSamples = 0;
    let nextProgressAt = 5000;
    while (elapsed(gotoStarted) < hardTimeoutMs) {
      let state;
      try {
        state = await inspect(page);
      } catch (error) {
        state = { last_state_error: String(error?.message || error) };
      }
      const now = elapsed(gotoStarted);
      result.last_state_error = state.last_state_error || '';
      result.conversation_count = state.conversation_count || 0;
      result.sorted_count = state.sorted_count || 0;
      result.pinned_count = state.pinned_count || 0;
      if (state.sdk_container_available && result.im_container_available_ms === null) result.im_container_available_ms = now;
      if (state.conversation_manager_available && state.conversation_store_available && result.im_context_available_ms === null) result.im_context_available_ms = now;
      if (state.account_uid === expectedUID && result.first_correct_uid_ms === null) result.first_correct_uid_ms = now;
      if (state.conversation_count > 0 && result.first_conversation_ms === null) result.first_conversation_ms = now;
      if (state.loading === false && result.loading_false_ms === null) result.loading_false_ms = now;

      const ready = state.account_uid === expectedUID
        && state.conversation_manager_available
        && state.conversation_store_available
        && state.loading === false
        && state.conversation_count > 0;
      if (ready && state.conversation_count === lastCount) stableSamples += 1;
      else stableSamples = 0;
      lastCount = state.conversation_count || 0;
      if (stableSamples >= 3) {
        result.first_stable_state_ms = now;
        return result;
      }
      if (now >= nextProgressAt) {
        process.stdout.write(JSON.stringify({ event: 'progress', sample_number: number, elapsed_ms: now, state }) + '\n');
        nextProgressAt += 5000;
      }
      await sleep(sampleIntervalMs);
    }
    result.timed_out = true;
    return result;
  } finally {
    if (browser) await browser.close().catch(() => {});
  }
}

async function main() {
  const storageState = JSON.parse(fs.readFileSync(stateFile, 'utf8'));
  for (const cookie of storageState.cookies || []) delete cookie.partitionKey;
  const results = [];
  for (let number = 1; number <= sampleCount; number += 1) {
    process.stdout.write(JSON.stringify({ event: 'sample_started', sample_number: number }) + '\n');
    const result = await runSample(number, storageState);
    results.push(result);
    process.stdout.write(JSON.stringify({ event: 'sample_finished', ...result }) + '\n');
  }
  const successful = results.filter(item => !item.timed_out && item.first_stable_state_ms !== null);
  const maximum = successful.length ? Math.max(...successful.map(item => item.first_stable_state_ms)) : null;
  process.stdout.write(JSON.stringify({
    event: 'summary',
    samples: results.length,
    successful_samples: successful.length,
    maximum_page_ready_ms: maximum,
    recommended_page_ready_timeout_ms: maximum === null ? null : Math.ceil(maximum * 1.5),
    results,
  }) + '\n');
}

main().catch(error => {
  console.error(error);
  process.exit(1);
});
