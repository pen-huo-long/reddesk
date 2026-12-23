//go:build dev && mock && vivahead

package ui

import (
	"testing"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	v "github.com/vivaui/viva/ui"
	"github.com/vivaui/viva/ui/desktop"

	"reddesk/tools/mockserver"
)

func TestLinkRouterSettingsAndQuickJumpURL(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := mockserver.Start()
	t.Cleanup(s.Close)

	m, appCfg, pageCfg := buildConfig(t.Context(), "", "", s.Client, GitLabFixture{Client: s.GitLab, Config: s.GitLabConfig})
	cfg := desktop.Configure(v.NewPage(pageCfg), appCfg)
	w, err := headless.Open(cfg, nil, headless.Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })

	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(w.ClickLabel(label)) }

	expect("指派给我的问题")

	// 1. 打开设置 -> 外部链接 Tab，确认界面与状态正常渲染
	click("用户菜单")
	click("设置")
	expect("外部链接")
	click("外部链接")
	expect("接管状态")
	expect("匹配实例")
	expect("回退浏览器")
	expect("工作原理：")
	click("返回")

	// 2. 快速跳转框支持直接粘贴完整 Redmine URL 打开对应工单
	sHit, err := w.Locate("搜索")
	check(err)
	check(w.Move(sHit.Bounds.X+sHit.Bounds.Width/2, sHit.Bounds.Y+sHit.Bounds.Height/2))
	check(w.Frame())
	expect("快速跳转（点击图标打开搜索）")
	check(w.Type(s.Client.Base() + "/issues/8042"))
	check(w.Driver().Key(gfx.KeyEnter, 0))
	check(w.Frame())
	expect("网络重连后进度未更新")

	// 3. handleExternalURL：非同源 reddesk:// 安全拒绝，同源 Wiki 正常打开
	appCfg.Delivery.Post(func() {
		m.handleExternalURL("reddesk://open?url=https%3A%2F%2Fother.example.org%2Fredmine%2Fissues%2F1")
	})
	check(w.Frame())
	expect("该链接不属于当前 Redmine 实例或暂不支持在应用内打开")

	appCfg.Delivery.Post(func() {
		m.handleExternalURL(s.Client.Base() + "/projects/demo/wiki/" + "%E6%81%A2%E5%A4%8D%E6%8E%92%E9%9A%9C%E6%89%8B%E5%86%8C")
	})
	check(w.Frame())
	expect("恢复排障手册")
}
