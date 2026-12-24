package workbench

import (
	"strings"

	r "reddesk/internal/redmine"
)

func (m *Model) ensureUserMaps() {
	if m.Users == nil {
		m.Users = make(map[int]string)
	}
	if m.UserLogins == nil {
		m.UserLogins = make(map[string]string)
	}
	if m.loadedProjUsers == nil {
		m.loadedProjUsers = make(map[int]bool)
	}
	if m.userLoading == nil {
		m.userLoading = make(map[int]bool)
	}
	if m.userMissing == nil {
		m.userMissing = make(map[int]bool)
	}
	if m.userLoginLoaded == nil {
		m.userLoginLoaded = make(map[int]bool)
	}
}

// CacheUser 写入单条用户 ID 与登录名映射。
func (m *Model) CacheUser(id int, name, login string) {
	m.ensureUserMaps()
	changed := false
	name = strings.TrimSpace(name)
	login = strings.ToLower(strings.TrimSpace(login))
	if id > 0 && name != "" && m.Users[id] != name {
		m.Users[id] = name
		delete(m.userMissing, id)
		changed = true
	}
	if id > 0 && login != "" {
		m.userLoginLoaded[id] = true
	}
	if login != "" && name != "" && m.UserLogins[login] != name {
		m.UserLogins[login] = name
		changed = true
	}
	if changed {
		m.UserVer++
	}
}

// CacheProjectMembers 将项目成员合并进全局用户姓名缓存。
func (m *Model) CacheProjectMembers(members []r.Ref) {
	m.ensureUserMaps()
	changed := false
	for _, mem := range members {
		name := strings.TrimSpace(mem.Name)
		if mem.ID > 0 && name != "" && m.Users[mem.ID] != name {
			m.Users[mem.ID] = name
			delete(m.userMissing, mem.ID)
			changed = true
		}
	}
	if changed {
		m.UserVer++
	}
}

// EnsureProjectUsers 对每个项目只拉取一次成员列表，补齐指派给(多人)等字段姓名解析。
func (m *Model) EnsureProjectUsers(projectID int) {
	c := m.client
	if c == nil || projectID <= 0 {
		return
	}
	m.ensureUserMaps()
	if m.loadedProjUsers[projectID] {
		return
	}
	m.loadedProjUsers[projectID] = true
	ctx := m.ctx
	post := m.post
	go func() {
		cat := c.ProjectOptions(ctx, projectID)
		post(func() {
			if m.client != c {
				return
			}
			m.CacheProjectMembers(cat.Members)
			m.CacheProjectMeta(projectID, cat)
		})
	}()
}

// EnsureUserLogins 异步补拉尚未取得登录名的用户（即使姓名已在缓存中），供 @mention 转换使用。
func (m *Model) EnsureUserLogins(ids []int) {
	c := m.client
	if c == nil || len(ids) == 0 {
		return
	}
	m.ensureUserMaps()
	var missing []int
	seen := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if m.userLoginLoaded[id] || m.userLoading[id] || m.userMissing[id] {
			continue
		}
		m.userLoading[id] = true
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return
	}
	ctx := m.ctx
	post := m.post
	go func() {
		found := c.UsersByIDs(ctx, missing)
		post(func() {
			if m.client != c {
				return
			}
			m.ensureUserMaps()
			for _, id := range missing {
				delete(m.userLoading, id)
				if u, ok := found[id]; ok {
					m.CacheUser(u.ID, u.DisplayName(), u.Login)
					m.userLoginLoaded[id] = true
				} else {
					m.userMissing[id] = true
				}
			}
		})
	}()
}

// EnsureUserIDs 异步补拉仍不在缓存中的用户 ID，解析姓名与登录名。
func (m *Model) EnsureUserIDs(ids []int) {
	c := m.client
	if c == nil || len(ids) == 0 {
		return
	}
	m.ensureUserMaps()
	var missing []int
	seen := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if m.Users[id] != "" || m.userLoading[id] || m.userMissing[id] {
			continue
		}
		m.userLoading[id] = true
		missing = append(missing, id)
	}
	if len(missing) == 0 {
		return
	}
	ctx := m.ctx
	post := m.post
	go func() {
		found := c.UsersByIDs(ctx, missing)
		post(func() {
			if m.client != c {
				return
			}
			m.ensureUserMaps()
			for _, id := range missing {
				delete(m.userLoading, id)
				if u, ok := found[id]; ok {
					m.CacheUser(u.ID, u.DisplayName(), u.Login)
				} else {
					m.userMissing[id] = true
				}
			}
		})
	}()
}
