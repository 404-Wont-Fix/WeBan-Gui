package app

import "testing"

func TestFilterSelected(t *testing.T) {
	accounts := []map[string]any{
		{"tenant_name": "A大学", "username": "u1", "password": "p1"},
		{"tenant_name": "B大学", "username": "u2", "password": "p2"},
		{"tenant_name": "C大学", "user_id": "id3", "token": "t3"},
	}
	got := filterSelected(accounts, []string{"u2", "id3"})
	if len(got) != 2 {
		t.Fatalf("筛选结果 = %d, want 2", len(got))
	}
	if accountLabel(got[0]) != "u2" || accountLabel(got[1]) != "id3" {
		t.Fatalf("筛选账号不对: %v", []string{accountLabel(got[0]), accountLabel(got[1])})
	}
	if len(filterSelected(accounts, []string{"不存在"})) != 0 {
		t.Fatal("不存在的账号不应匹配")
	}
}
