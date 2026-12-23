package client

import (
	"context"
	"errors"
	"strings"

	"github.com/hangone/WeBan/internal/api"
	"github.com/hangone/WeBan/internal/jsonx"
	"github.com/hangone/WeBan/internal/logx"
)

// TenantLookup 是学校全称查询结果。Code 非空表示找到完全匹配的学校。
type TenantLookup struct {
	Code        string
	Suggestions []string
}

// LookupTenant 通过学校列表接口把学校全称转换成学校代码，供登录前校验。
// 查询是未登录的公开接口，不会触发登录或验证码。
func LookupTenant(name string, debug bool) (TenantLookup, error) {
	tenant := strings.TrimSpace(name)
	if tenant == "" {
		return TenantLookup{}, errors.New("学校全称不能为空")
	}
	a := api.New("", "", nil, debug, logx.System())
	a.SetContext(context.Background())
	list, err := a.GetTenantListWithLetter()
	if err != nil {
		return TenantLookup{}, err
	}
	groups := jsonx.Slice(list["data"])
	if len(groups) == 0 {
		return TenantLookup{}, errors.New("学校列表为空，请检查网络后重试")
	}
	var suggestions []string
	for _, item := range groups {
		group := jsonx.Map(item)
		for _, raw := range jsonx.Slice(group["list"]) {
			entry := jsonx.Map(raw)
			entryName := strings.TrimSpace(jsonx.String(entry["name"]))
			code := strings.TrimSpace(jsonx.String(entry["code"]))
			if entryName == "" {
				continue
			}
			if entryName == tenant {
				return TenantLookup{Code: code}, nil
			}
			if len(suggestions) < 8 && strings.Contains(entryName, tenant) {
				suggestions = append(suggestions, entryName)
			}
		}
	}
	return TenantLookup{Suggestions: suggestions}, nil
}
