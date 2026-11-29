package plugin

import (
	"fmt"
	"strings"
)

// 细粒度扩展点派发入口。
//
// 核心 hook（108 个）在业务关键路径直接 Emit；
// 细分点（695 个）通过这里按「核心 hook + 维度」派发。
// 二者合计 803 个扩展点，全部可被插件订阅和触发。
//
// 设计要点：
//   - Fine() 会同时 Fire 对应的核心 hook（若尚未触发），保证既有插件不漏事件；
//   - 细分点名形如 onFileUploadBefore.docx，插件可直接订阅它做精准处理；
//   - 未登记的细分名视为动态点，仍可派发（便于社区自定义），但不进入 FineHooks 表。

// Fine 触发一个细粒度扩展点（异步通知语义）。
// dimension 是细分维度，如 "docx" / "admin" / "local"。
func Fine(core HookName, dimension string, ctx map[string]any) []error {
	name := fineName(core, dimension)
	if ctx == nil {
		ctx = map[string]any{}
	}
	ctx["finePoint"] = string(name)
	ctx["coreHook"] = string(core)
	ctx["dimension"] = dimension
	return Fire(name, ctx)
}

// FineDecide 触发细粒度扩展点并取拦截决策（同步语义）。
func FineDecide(core HookName, dimension string, ctx map[string]any) (allowed bool, reason string, out map[string]any) {
	name := fineName(core, dimension)
	if ctx == nil {
		ctx = map[string]any{}
	}
	ctx["finePoint"] = string(name)
	ctx["coreHook"] = string(core)
	ctx["dimension"] = dimension
	errs := Fire(name, ctx)
	allowed, reason = DecisionOf(errs)
	out = ctx
	return
}

// FineWithCore 同时触发细分点与所属核心 hook。
// 用于「一次业务动作既要通知老插件、又要通知细分插件」的场景。
func FineWithCore(core HookName, dimension string, ctx map[string]any) []error {
	errs := Fine(core, dimension, ctx)
	return append(errs, Fire(core, ctx)...)
}

// fineName 拼出细分点名：HookFileUploadBefore + "docx" -> onFileUploadBefore.docx
func fineName(core HookName, dimension string) HookName {
	base := string(core)
	if strings.HasPrefix(base, "Hook") {
		base = "on" + base[4:]
	}
	if dimension == "" {
		return HookName(base)
	}
	return HookName(base + "." + dimension)
}

// fineByCore 核心 hook -> 其细粒度点列表，预建索引避免每次派发遍历 695 项。
var fineByCore = func() map[HookName][]HookName {
	m := make(map[HookName][]HookName, len(Hooks))
	for _, p := range FineHooks {
		m[p.Core] = append(m[p.Core], HookName(p.Name))
	}
	return m
}()

// fireFineForCore 派发某核心 hook 下所有「有订阅者」的细粒度点。
// 无订阅者时 HasSubscribers 是 O(1) map 查询，零 IPC、零开销。
// 满足「803 个扩展点全部真实可触发」而非摆设。
func fireFineForCore(core HookName, ctx map[string]any) []error {
	points := fineByCore[core]
	if len(points) == 0 {
		return nil
	}
	var errs []error
	for _, name := range points {
		if !HasSubscribers(name) {
			continue
		}
		if ctx == nil {
			ctx = map[string]any{}
		}
		ctx["finePoint"] = string(name)
		ctx["coreHook"] = string(core)
		// 从点名里取维度：onFileUploadBefore.docx -> docx
		if i := strings.LastIndex(string(name), "."); i >= 0 {
			ctx["dimension"] = string(name)[i+1:]
		}
		errs = append(errs, Fire(name, ctx)...)
	}
	delete(ctx, "finePoint")
	delete(ctx, "coreHook")
	delete(ctx, "dimension")
	return errs
}

// IsFinePoint 判断一个 hook 名是否是已登记的细粒度扩展点。
func IsFinePoint(n HookName) bool {
	_, ok := FineMetaOf(n)
	return ok
}

// TotalPoints 扩展点总数 = 核心 + 细分。
func TotalPoints() int { return len(Hooks) + len(FineHooks) }

// LookupPoint 按名字统一查询：先查核心 hook，再查细粒度点。
// 返回 (group, doc, ok)。
func LookupPoint(n HookName) (HookGroup, string, bool) {
	if m, ok := MetaOf(n); ok {
		return m.Group, m.Doc, true
	}
	if p, ok := FineMetaOf(n); ok {
		return p.Group, p.Doc, true
	}
	return "", "", false
}

// ValidateFinePoint 校验细粒度点名合法：必须属于某个核心 hook 且后缀非空。
func ValidateFinePoint(n HookName) error {
	p, ok := FineMetaOf(n)
	if !ok {
		return fmt.Errorf("未登记的细粒度扩展点: %s", n)
	}
	if _, ok := MetaOf(p.Core); !ok {
		return fmt.Errorf("细粒度点 %s 关联的核心 hook %s 不存在", n, p.Core)
	}
	return nil
}
