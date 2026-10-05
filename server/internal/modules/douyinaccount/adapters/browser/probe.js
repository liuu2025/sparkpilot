async () => {
  const visible = el => {
    const r = el.getBoundingClientRect(), s = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && s.display !== 'none' && s.visibility !== 'hidden' && Number(s.opacity) > 0;
  };
  const normalize = s => (s || '').replace(/\s+/g, ' ').trim();
  const qrMarker = root => {
    const parts = [];
    for (const image of root.querySelectorAll('img')) {
      const source = image.currentSrc || image.src || '';
      if (source) parts.push(`image:${source}:${image.complete}:${image.naturalWidth}x${image.naturalHeight}`);
    }
    for (const canvas of root.querySelectorAll('canvas')) {
      try {
        parts.push(`canvas:${canvas.width}x${canvas.height}:${canvas.toDataURL('image/png')}`);
      } catch {
        parts.push(`canvas:${canvas.width}x${canvas.height}`);
      }
    }
    for (const svg of root.querySelectorAll('svg')) parts.push(`svg:${svg.outerHTML}`);
    for (const node of [root, ...root.querySelectorAll('*')]) {
      const background = getComputedStyle(node).backgroundImage;
      if (background && background !== 'none') parts.push(`background:${background}`);
    }
    if (!parts.length) return '';
    const value = parts.join('\n');
    let hash = 2166136261;
    for (let index = 0; index < value.length; index++) {
      hash ^= value.charCodeAt(index);
      hash = Math.imul(hash, 16777619);
    }
    return `${(hash >>> 0).toString(16)}:${value.length}`;
  };
  // Limit authentication text checks to actual dialogs, never the chat history.
  const roots = [...document.querySelectorAll('#douyin_login_comp_scan_code, #uc-second-verify, [role="dialog"], article[class*="uc_verification_component_layout-"]')].filter(visible);
  const savePromptVisible = roots.some(el => /是否保存登录信息|保存登录信息/.test(normalize(el.innerText))) ||
    [...document.querySelectorAll('div, span, p')].some(el => {
      const text = normalize(el.textContent);
      if (!visible(el) || !/^是否保存登录信息/.test(text) || text.length > 32) return false;
      for (let node = el, depth = 0; node && depth < 8; node = node.parentElement, depth++) {
        if (node.getAttribute?.('role') === 'dialog' || getComputedStyle(node).position === 'fixed') return true;
      }
      return false;
    });
  const verification = roots.find(el => /身份验证|接收短信验证码|请输入验证码/.test(normalize(el.innerText)));
  if (verification) {
    const text = normalize(verification.innerText);
    const input = [...verification.querySelectorAll('input')].find(visible);
    const error = ['验证码错误', '验证码已过期', '验证码过期', '错误次数过多', '发送太频繁'].find(s => text.includes(s));
    return {status: input ? 'waiting_sms' : 'waiting_verification', message: error || (input ? '请输入短信验证码' : '请完成身份验证，可选择短信或在远程浏览器中操作')};
  }
  const captcha = [...document.querySelectorAll('[id*="captcha"], [class*="captcha_verify"], [class*="secsdk-captcha"]')].some(visible);
  if (captcha) return {status: 'waiting_verification', message: '请在远程浏览器中完成人工验证'};
  const root = document.querySelector('#douyin_login_comp_scan_code');
  if (root && visible(root)) {
    return {status: 'waiting_qr', message: '请扫码或在手机打开当前二维码链接确认登录', qr_marker: qrMarker(root)};
  }
  if (roots.some(el => /扫码登录|验证码登录|身份验证/.test(normalize(el.innerText))))
    return {status: 'waiting_verification', message: '请在远程浏览器中完成登录'};
  try {
    const key = Object.keys(window).find(key => key.startsWith('__VMOK_@pc-im/im:'));
    if (!key) return {status: 'identifying', message: '等待聊天模块初始化'};
    const factory = await Promise.race([window[key].get('.'), new Promise((_, reject) => setTimeout(() => reject(new Error('timeout')), 4000))]);
    const context = factory().Context.getInstance();
    const user = context.store.usersInfoStore.curLoginUserInfo;
    const manager = context?.imSdkService?.conversationManager;
    const store = context?.store?.conversationStore;
    const conversations = manager ? Array.from(manager.getAllConversationList?.() || []) : [];
    const sortedIDs = Array.isArray(store?.sortedConversationIdList) ? store.sortedConversationIdList.map(String) : [];
    const firstConversationID = String(sortedIDs[0] || conversations[0]?.id || '');
    const firstConversationKnown = !firstConversationID || conversations.some(item => String(item?.id || '') === firstConversationID);
    let firstConversationRendered = !firstConversationID;
    if (firstConversationID) {
      for (const row of document.querySelectorAll('[data-e2e="conversation-item"]')) {
        const key = Object.keys(row).find(name => name.startsWith('__reactFiber$'));
        let fiber = key ? row[key] : null;
        for (let depth = 0; fiber && depth < 16; depth++, fiber = fiber.return) {
          const id = fiber.memoizedProps?.virtualItem?.id;
          if (String(id || '') === firstConversationID) {
            firstConversationRendered = true;
            break;
          }
        }
        if (firstConversationRendered) break;
      }
    }
    const chatReady = Boolean(manager && store) && store.isLoading !== true && firstConversationKnown && firstConversationRendered;
    return {
      status: 'identifying',
      identity: {uid: String(user?.uid || ''), douyin_id: String(user?.uniqueId || user?.shortId || ''), nickname: user?.nickname || ''},
      message: '正在识别当前登录账号',
      save_prompt_visible: savePromptVisible,
      chat_ready: chatReady,
      conversation_count: conversations.length,
      first_conversation_id: firstConversationID
    };
  } catch {
    return {status: 'identifying', message: '账号信息尚未就绪'};
  }
}
