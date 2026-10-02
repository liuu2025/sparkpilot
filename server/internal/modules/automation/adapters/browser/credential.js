async () => {
  const visible = element => {
    if (!element) return false;
    const rect = element.getBoundingClientRect();
    const style = getComputedStyle(element);
    return rect.width > 0 && rect.height > 0 && style.display !== 'none' && style.visibility !== 'hidden' && Number(style.opacity) > 0;
  };
  const loginPanel = document.querySelector('#douyin_login_comp_scan_code');
  const verificationVisible = [...document.querySelectorAll('#uc-second-verify, [role="dialog"], article[class*="uc_verification_component_layout-"]')]
    .filter(visible).some(element => /身份验证|接收短信验证码|请输入验证码/.test(element.innerText || ''));
  const captchaVisible = [...document.querySelectorAll('[id*="captcha"], [class*="captcha_verify"], [class*="secsdk-captcha"]')].some(visible);
  let uid = '';
  let sdkReady = false;
  try {
    const key = Object.keys(window).find(name => name.startsWith('__VMOK_@pc-im/im:'));
    if (key) {
      const factory = await Promise.race([window[key].get('.'), new Promise((_, reject) => setTimeout(() => reject(new Error('timeout')), 3000))]);
      const context = factory().Context.getInstance();
      uid = String(context?.store?.usersInfoStore?.curLoginUserInfo?.uid || '');
      sdkReady = Boolean(context?.imSdkService?.conversationManager);
    }
  } catch {}
  return {
    uid,
    sdk_ready: sdkReady,
    login_panel_visible: visible(loginPanel),
    verification_visible: verificationVisible,
    captcha_visible: captchaVisible,
    skeleton_visible: document.querySelectorAll('[class*="skeleton"], [class*="Skeleton"]').length > 0,
  };
}
