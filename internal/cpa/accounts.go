package cpa

import (
	"net/mail"
	"strings"

	"github.com/john5du/cpa-live-monitor/internal/monitor"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	wire "github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi/v2"
)

// 只投影显示需要的字段。不要使用 Account、原始 ID、文件路径或状态消息。
type authEntry struct {
	AuthIndex   string `json:"auth_index"`
	AccountType string `json:"account_type"`
	Provider    string `json:"provider"`
	Email       string `json:"email"`
	Label       string `json:"label"`
	Note        string `json:"note"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Priority    int    `json:"priority"`
	Disabled    bool   `json:"disabled"`
	Unavailable bool   `json:"unavailable"`
}

type accountInfo struct {
	Provider string `json:"provider,omitempty"`
	AuthType string `json:"auth_type,omitempty"`
	Email    string `json:"email,omitempty"`
	Label    string `json:"label,omitempty"`
	Note     string `json:"note,omitempty"`
	Status   string `json:"status,omitempty"`
	Priority int    `json:"priority"`
}

func (a authEntry) info() *accountInfo {
	i := &accountInfo{Provider: monitor.AccountText(a.Provider), AuthType: monitor.AuthType(a.AccountType),
		Label: monitor.AccountText(a.Label), Note: monitor.AccountText(a.Note), Priority: a.Priority}
	for _, raw := range []string{a.Email, a.Label} {
		email := strings.TrimSpace(raw)
		if len(email) > 254 || !strings.Contains(email, "@") || strings.Contains(email, "@[") {
			continue
		}
		if addr, err := mail.ParseAddress(email); err == nil && addr.Address == email {
			i.Email = email
			break
		}
	}
	if strings.EqualFold(i.Label, i.Provider) {
		i.Label = ""
	}
	if i.Email == "" && i.Label == "" && strings.HasSuffix(a.Name, ".json") {
		i.Label = monitor.AccountText(a.Name)
	}
	switch a.Status {
	case "active", "pending", "refreshing", "error", "disabled":
		i.Status = a.Status
	}
	if a.Disabled {
		i.Status = "disabled"
	} else if a.Unavailable {
		i.Status = "unavailable"
	}
	return i
}

// 只在管理查询中临时匹配，不能把邮箱或备注写回请求记录。找不到、索引冲突或回调失败时只显示索引。
func lookupAccounts(host wire.HostClient, indexes map[string]bool) map[string]*accountInfo {
	out := make(map[string]*accountInfo, len(indexes))
	if len(indexes) == 0 {
		return out
	}
	for index := range indexes {
		out[index] = nil
	}
	var list struct {
		Files []authEntry `json:"files"`
	}
	if err := host.Do(pluginabi.MethodHostAuthList, struct{}{}, &list, false); err != nil {
		return out
	}
	for _, a := range list.Files {
		prev, wanted := out[a.AuthIndex]
		if !wanted {
			continue
		}
		if prev != nil {
			// 删除后同索引的后续条目也会被忽略，不猜测实际使用的账号。
			delete(out, a.AuthIndex)
			continue
		}
		out[a.AuthIndex] = a.info()
	}
	return out
}
