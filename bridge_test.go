package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// 回归测试：改名（含中文）不能把 UI 线程锁死
func TestUpdateGameNoDeadlock(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	store.mu.Lock()
	store.Data.Games = []*Game{{ID: "g1", Name: "old", Tags: []string{}}}
	store.Data.Settings.Theme = "blue"
	store.mu.Unlock()

	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := handleCall("game.update", `["g1",{"name":"中文游戏名","alias":"译名"}]`)
		done <- result{out, err}
	}()

	select {
	case r := <-done:
		if r.err != nil {
			t.Fatalf("update 报错: %v", r.err)
		}
		if !strings.Contains(r.out, "中文游戏名") {
			t.Fatalf("返回内容不含新名字: %s", r.out)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("handleCall(game.update) 死锁：3 秒没有返回")
	}

	// 死锁后 store.mu 会一直持有，这里能再拿到锁说明没有泄漏
	locked := make(chan struct{})
	go func() {
		store.mu.Lock()
		store.mu.Unlock()
		close(locked)
	}()
	select {
	case <-locked:
	case <-time.After(2 * time.Second):
		t.Fatal("store.mu 被泄漏，仍然处于锁定状态")
	}

	// 落盘的中文要能原样读回来
	rs, err := loadRaw()
	if err != nil {
		t.Fatalf("读回数据失败: %v", err)
	}
	if len(rs.Games) != 1 || rs.Games[0].Name != "中文游戏名" {
		b, _ := json.Marshal(rs.Games)
		t.Fatalf("数据未正确保存: %s", b)
	}
}

// 其它写操作同样不应该自锁
func TestWriteOpsNoDeadlock(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	store.mu.Lock()
	store.Data.Games = []*Game{{ID: "g1", Name: "g", Tags: []string{}}}
	store.mu.Unlock()

	cases := []struct {
		method string
		args   string
	}{
		{"store.load", `[]`},
		{"store.save", `[[{"id":"g1","name":"中文","tags":[]}]]`},
		{"store.settings", `[{"theme":"dark","sort":"name","view":"list"}]`},
		{"game.update", `["g1",{"favorite":true}]`},
	}

	for _, c := range cases {
		done := make(chan struct{})
		go func(m, a string) {
			handleCall(m, a)
			close(done)
		}(c.method, c.args)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatalf("%s 死锁", c.method)
		}
	}
}
