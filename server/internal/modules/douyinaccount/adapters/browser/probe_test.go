package browser

import (
	"github.com/playwright-community/playwright-go"
	"os"
	"sparkpilot/server/internal/modules/douyinaccount/domain"
	"testing"
)

func TestProbeWithRealChromium(t *testing.T) {
	if os.Getenv("SPARKPILOT_BROWSER_TEST") != "1" {
		t.Skip("requires installed Chromium")
	}
	pw, err := playwright.Run()
	if err != nil {
		t.Fatal(err)
	}
	defer pw.Stop()
	b, err := pw.Chromium.Launch(playwright.BrowserTypeLaunchOptions{Headless: playwright.Bool(true), Args: []string{"--no-sandbox"}})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	page, err := b.NewPage()
	if err != nil {
		t.Fatal(err)
	}
	if err = page.SetContent(`<body><div>聊天记录：扫码登录 身份验证 请输入验证码</div></body>`); err != nil {
		t.Fatal(err)
	}
	_, err = page.Evaluate(`() => { window['__VMOK_@pc-im/im:fixture'] = { get: async () => () => ({Context:{getInstance:()=>({
		imSdkService:{conversationManager:{getAllConversationList:()=>[]}},
		store:{usersInfoStore:{curLoginUserInfo:{uid:'self',uniqueId:'account',nickname:'本人'}},conversationStore:{sortedConversationIdList:[],isLoading:false}}
	})}}) }; }`)
	if err != nil {
		t.Fatal(err)
	}
	o, err := observe(page)
	if err != nil || o.Status != domain.Identifying || !o.Identity.Ready() || !o.ChatReady {
		t.Fatalf("chat text confused login detection: %#v %v", o, err)
	}
	_, err = page.Evaluate(`() => {const el=document.createElement('article');el.id='uc-second-verify';el.innerHTML='<div>身份验证</div><input placeholder="请输入验证码">';document.body.append(el)}`)
	if err != nil {
		t.Fatal(err)
	}
	o, err = observe(page)
	if err != nil || o.Status != domain.WaitingSMS || o.Identity.Ready() {
		t.Fatalf("verification did not block stale identity: %#v %v", o, err)
	}
}
