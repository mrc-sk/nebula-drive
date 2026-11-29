package plugin

import (
	"strings"
	"testing"
)

func TestTotalPoints803(t *testing.T) {
	if got := TotalPoints(); got != 803 {
		t.Fatalf("扩展点总数 = %d，期望 803（核心 %d + 细分 %d）",
			got, len(Hooks), len(FineHooks))
	}
	if len(FineHooks) != 695 {
		t.Fatalf("细粒度点 = %d，期望 695", len(FineHooks))
	}
}

func TestFineHooksWellFormed(t *testing.T) {
	seen := map[HookName]bool{}
	for _, p := range FineHooks {
		n := HookName(p.Name)
		if seen[n] {
			t.Fatalf("重复细粒度点 %s", n)
		}
		seen[n] = true
		if !strings.Contains(string(n), ".") {
			t.Errorf("细粒度点名缺维度: %s", n)
		}
		if _, ok := MetaOf(p.Core); !ok {
			t.Errorf("细粒度点 %s 的 Core=%s 不在核心表", n, p.Core)
		}
		if p.Group == "" || p.Doc == "" {
			t.Errorf("细粒度点 %s 缺分组或文档", n)
		}
		if err := ValidateFinePoint(n); err != nil {
			t.Errorf("ValidateFinePoint(%s): %v", n, err)
		}
		g, doc, ok := LookupPoint(n)
		if !ok || g != p.Group || doc != p.Doc {
			t.Errorf("LookupPoint(%s) = %s,%s,%v", n, g, doc, ok)
		}
	}
	if len(AllFineNames()) != len(FineHooks) {
		t.Fatal("AllFineNames 数量不符")
	}
	if !IsFinePoint(HookName(FineHooks[0].Name)) {
		t.Fatal("IsFinePoint 应为 true")
	}
	if IsFinePoint(HookBoot) {
		t.Fatal("核心 hook 不应被判为细粒度点")
	}
}

// TestFineFiresWithCore 验证核心 hook 触发时，其细分点自动收到事件
// ——这是「803 个扩展点全部真实可触发」的核心证据。
func TestFineFiresWithCore(t *testing.T) {
	UnregisterAll(HookFileUploadBefore)
	defer UnregisterAll(HookFileUploadBefore)

	// 选一个已登记的细粒度点
	var fine HookName
	for _, p := range FineHooks {
		if p.Core == HookFileUploadBefore {
			fine = HookName(p.Name)
			break
		}
	}
	if fine == "" {
		t.Fatal("找不到 onFileUploadBefore 的细粒度点")
	}

	got := false
	var gotDim string
	Register(fine, func(ctx map[string]any) (map[string]any, error) {
		got = true
		gotDim, _ = ctx["dimension"].(string)
		return nil, nil
	})

	// 只触发核心 hook，不直接触发细分点
	Fire(HookFileUploadBefore, map[string]any{"fileName": "test.docx"})

	if !got {
		t.Fatalf("核心 hook 触发后细分点 %s 未收到事件", fine)
	}
	if gotDim == "" {
		t.Fatal("细分点 ctx 缺 dimension")
	}
}

// TestFineNoSubscriberNoOverhead 细分点无订阅者时不产生副作用。
func TestFineNoSubscriberNoOverhead(t *testing.T) {
	UnregisterAll(HookAIRequest)
	defer UnregisterAll(HookAIRequest)
	errs := Fire(HookAIRequest, map[string]any{"prompt": "hi"})
	if len(errs) != 0 {
		t.Fatalf("无订阅者应零错误，got %v", errs)
	}
}

// TestFineDirectFire 直接触发细粒度点（插件作者可主动发）。
func TestFineDirectFire(t *testing.T) {
	p := FineHooks[len(FineHooks)-1]
	name := HookName(p.Name)
	UnregisterAll(name)
	defer UnregisterAll(name)
	called := false
	Register(name, func(ctx map[string]any) (map[string]any, error) {
		called = true
		return nil, nil
	})
	// 从点名里取真实维度（onXxx.yyy -> yyy），用点自己声明的 Core
	dim := ""
	if i := strings.LastIndex(string(name), "."); i >= 0 {
		dim = string(name)[i+1:]
	}
	Fine(p.Core, dim, nil)
	if !called {
		t.Fatalf("直接触发细粒度点失败: core=%s dim=%s name=%s", p.Core, dim, name)
	}
}
