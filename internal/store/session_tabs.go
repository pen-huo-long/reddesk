package store

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"reddesk/internal/datadir"
	"reddesk/internal/redmine"
)

// SavedTab 为更新重启时的一次性标签页快照（不含实例地址或凭据）。
type SavedTab struct {
	Key           string                 `json:"key"`
	Kind          string                 `json:"kind"` // "dashboard" | "issue" | "wiki" | "issue_list"
	Title         string                 `json:"title,omitempty"`
	Row           redmine.Row            `json:"row,omitempty"`
	Pinned        bool                   `json:"pinned,omitempty"`
	ListSpec      *redmine.IssueListSpec `json:"list_spec,omitempty"`
	ListSourceURL string                 `json:"list_source_url,omitempty"`
}

// RestoredTabs 记录更新重启前的账号哈希、当前激活项与打开的标签页列表。
type RestoredTabs struct {
	AccountHash string     `json:"account_hash"`
	ActiveKey   string     `json:"active_key"`
	Tabs        []SavedTab `json:"tabs"`
}

// AccountHash 生成与工作台/预设文件一致的账号匿名哈希，避免在磁盘落盘明文地址。
func AccountHash(base string, userID int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%d", base, userID)))
	return fmt.Sprintf("%x", sum)
}

func updateTabsFile() (string, error) {
	root, err := datadir.Config()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "update-restore-tabs.json"), nil
}

// SaveUpdateTabs 原子写入一次性更新重启标签快照（0600 权限）。
func SaveUpdateTabs(base string, userID int, activeKey string, tabs []SavedTab) error {
	if userID <= 0 || len(tabs) == 0 {
		return nil
	}
	path, err := updateTabsFile()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	snap := RestoredTabs{
		AccountHash: AccountHash(base, userID),
		ActiveKey:   activeKey,
		Tabs:        tabs,
	}
	tmp, err := os.CreateTemp(dir, ".update-tabs-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if err := json.NewEncoder(tmp).Encode(snap); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ConsumeUpdateTabs 读取并立即删除一次性标签快照，仅在账号哈希匹配且有标签时返回 true。
func ConsumeUpdateTabs(base string, userID int) (RestoredTabs, bool) {
	path, err := updateTabsFile()
	if err != nil {
		return RestoredTabs{}, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return RestoredTabs{}, false
	}
	// 无论是否匹配都立即消费删除，避免跨账号串用或影响后续普通冷启动。
	_ = os.Remove(path)
	var snap RestoredTabs
	if err := json.Unmarshal(b, &snap); err != nil {
		return RestoredTabs{}, false
	}
	if userID <= 0 || snap.AccountHash == "" || snap.AccountHash != AccountHash(base, userID) || len(snap.Tabs) == 0 {
		return RestoredTabs{}, false
	}
	return snap, true
}
