//go:build dev && mock && vivahead

package ui

import (
	"strings"
	"testing"
)

func TestGitLabIntegration(t *testing.T) {
	w := openMockWindow(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%v\n%v", err, w.Texts())
		}
	}
	expect := func(text string) { t.Helper(); check(w.Expect("text", text, "within", "3000")) }
	click := func(label string) { t.Helper(); check(w.ClickLabel(label)) }

	expect("指派给我的问题")
	expect("网络重连后进度未更新")
	click("#8042 网络重连后进度未更新")
	expect("相关的 MRs (2)")
	expect("✓ passed")
	joined := strings.Join(w.Texts(), " ")
	for _, forbidden := range []string{"相关的流水线", "指派:", "审:"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("unexpected label %q in detail view: %s", forbidden, joined)
		}
	}

	// 打开「关联 MR」聚合弹窗（主任务 #8042 + 子任务 #8031）
	click("关联 MR")
	expect("关联 MR  #8042")
	expect("全部 4")
	expect("Open 3")
	expect("Merged 1")
	expect("可合并 (1)")
	expect("评论未解决 (1)")

	// 切换二级筛选并触发导出
	click("二级筛选 可合并 (1)")
	expect("已指派处理人、非 DRAFT 且所有评论已解决的 MR")
	click("导出 MR 列表")
	expect("已复制!")

	// 切换「评论未解决」子筛选
	click("二级筛选 评论未解决 (1)")
	expect("有评论意见未解决，待作者处理的 MR")

	// 切换到「全部」按工单分组视图
	click("筛选状态 全部 4")
	expect("#8042 网络重连后进度未更新")
	expect("#8031 验证快照清理逻辑（并行备份与恢复场景中跨多个节点处理异常退出、任务取消和资源回收后的重试与状态刷新）")

	// 按 Esc 关闭弹窗
	check(w.Keys("escape"))
	check(w.Frame())

	// 打开「关联 MR」-> 点击「设置」跳转「GitLab 集成」测试连接
	click("关联 MR")
	expect("关联 MR  #8042")
	click("打开 GitLab 设置")
	expect("GitLab 实例地址")
	expect("默认项目")
	click("测试连接")
	expect("连接成功：林舟 (linzhou)")
}
