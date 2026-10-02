async () => {
  const visible = el => {
    const r = el.getBoundingClientRect(), s = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && s.display !== 'none' && s.visibility !== 'hidden' && Number(s.opacity) > 0;
  };
  const normalize = s => (s || '').replace(/\s+/g, ' ').trim();
  // Limit authentication text checks to actual dialogs, never the chat history.
  const roots = [...document.querySelectorAll('#douyin_login_comp_scan_code, #uc-second-verify, [role="dialog"], article[class*="uc_verification_component_layout-"]')].filter(visible);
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
    const image = root.querySelector('#animate_qrcode_container img[aria-label="二维码"], #animate_qrcode_container img[src^="data:image/"]');
    return {status: 'waiting_qr', qr: image && image.complete && image.naturalWidth >= 100 ? image.src : '', message: '请扫码或在手机打开当前二维码链接确认登录'};
  }
  if (roots.some(el => /扫码登录|验证码登录|身份验证/.test(normalize(el.innerText))))
    return {status: 'waiting_verification', message: '请在远程浏览器中完成登录'};
  try {
    const key = Object.keys(window).find(key => key.startsWith('__VMOK_@pc-im/im:'));
    if (!key) return {status: 'identifying', message: '等待聊天模块初始化'};
    const factory = await Promise.race([window[key].get('.'), new Promise((_, reject) => setTimeout(() => reject(new Error('timeout')), 4000))]);
    const user = factory().Context.getInstance().store.usersInfoStore.curLoginUserInfo;
    return {status: 'identifying', identity: {uid: String(user?.uid || ''), douyin_id: String(user?.uniqueId || user?.shortId || ''), nickname: user?.nickname || ''}, message: '正在识别当前登录账号'};
  } catch {
    return {status: 'identifying', message: '账号信息尚未就绪'};
  }
}
