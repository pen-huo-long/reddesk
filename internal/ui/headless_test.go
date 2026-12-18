//go:build dev && mock && vivahead

package ui

import (
	"testing"

	"github.com/vivaui/viva/headless"

	"reddesk/tools/mockserver"
)

func TestHeadless(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := mockserver.Start()
	defer s.Close()
	window, err := headless.Open(config(t.Context(), "", "", s.Client), nil, headless.Options{ReferenceText: true})
	if err != nil {
		t.Fatal(err)
	}
	defer window.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, window.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(window.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(window.ClickLabel(label)) }
	expect("任务属性")
	click("关于")
	expect("关于与更新")
	click("返回")
	click("加载下一页")
	expect("增加备份一致性检查")
	click("筛选")
	click("保存预设")
	click("预设名称")
	check(window.Type("Today"))
	click("保存")
	expect("预设已保存")
	click("Today")
	expect("任务属性")
	click("断开")
	expect("重新连接示例")
	click("重新连接示例")
	expect("任务属性")
	click("预设")
	expect("Today")
}
