//declscope:core

package guardsettings

import (
	"fmt"
	"slices"

	"github.com/sogengineer/improvement-loop-skills/internal/i18n/domain/message"
)

type Merged struct {
	settings       map[string]any
	added          []string
	same           []string
	conflicts      []string
	pluginConflict string
	scopeConflicts []string
	language       message.Language
}

func (m Merged) Settings() map[string]any {
	return m.settings
}

func (m Merged) Added() bool {
	return len(m.added) > 0
}

func (m Merged) Blockers() []string {
	var out []string
	if m.pluginConflict != "" {
		out = append(out, message.New("プラグインを入れない: %s", "Not installing the plugin: %s", m.pluginConflict).In(m.language))
	}
	for _, line := range m.scopeConflicts {
		out = append(out, message.New("直す: %s", "Fix: %s", line).In(m.language))
	}
	return out
}

func (m Merged) Summary(written bool) []string {
	head := message.New("書かなかった", "Not written")
	if written {
		head = message.New("足した", "Added")
	}
	out := make([]string, 0, len(m.added)+len(m.same)+len(m.conflicts))
	for _, label := range m.added {
		out = append(out, message.New("%s: %s", "%s: %s", head, label).In(m.language))
	}
	for _, label := range m.same {
		out = append(out, message.New("同じ値があった: %s", "Same value already there: %s", label).In(m.language))
	}
	for _, label := range m.conflicts {
		out = append(out, message.New("食い違って足さなかった: %s", "Not added because of a conflict: %s", label).In(m.language))
	}
	return out
}

func clone(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = clone(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = clone(e)
		}
		return out
	}
	return v
}

// WHY: 字だけで比べると "1" と 1、"true" と true が同じになり、食い違いを見逃すので型も比べる
func same(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, e := range x {
			if f, found := y[k]; !found || !same(e, f) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !same(x[i], y[i]) {
				return false
			}
		}
		return true
	case nil:
		return b == nil
	}
	return fmt.Sprintf("%T:%v", a, a) == fmt.Sprintf("%T:%v", b, b)
}

// WHY: 物でない節を作り直すと人の設定の値が消えるので、触らず食い違いにする
func (m *Merged) section(name string, labels []string) map[string]any {
	if _, ok := m.settings[name]; !ok {
		m.settings[name] = map[string]any{}
	}
	if sec, ok := m.settings[name].(map[string]any); ok {
		return sec
	}
	for _, label := range labels {
		m.conflicts = append(m.conflicts, message.New("%s（%s が物でないので触らない）", "%s (%s is not an object, so it is left as is)", label, name).In(m.language))
	}
	return nil
}

func (m *Merged) put(sec map[string]any, label, key string, value any) {
	if sec == nil {
		return
	}
	now, ok := sec[key]
	switch {
	case !ok:
		sec[key] = value
		m.added = append(m.added, label)
	case same(now, value):
		m.same = append(m.same, label)
	default:
		m.conflicts = append(m.conflicts, message.New("%s（今は %s、設定からは %s。上書きしない）", "%s (now %s, the settings give %s; not overwritten)",
			label, Shown(now), Shown(value)).In(m.language))
	}
}

func scopeConflicts(existing map[string]any, w Wanted) []string {
	env, has := existing["env"]
	if !has {
		env = map[string]any{}
	}
	var out []string
	for _, e := range w.env {
		if !scopeKey(e.key) {
			continue
		}
		table, isTable := env.(map[string]any)
		switch {
		case !isTable:
			out = append(out, message.New("env が物でない（今は %s）。env.%s を %s にする", "env is not an object (now %s). Set env.%s to %s",
				Shown(env), e.key, Shown(e.value)).In(w.language))
		default:
			if now, found := table[e.key]; found && !same(now, e.value) {
				out = append(out, message.New("env.%s を %s にする（今は %s。広い・違う範囲のまま回さない）", "Set env.%s to %s (now %s; the loop does not run with a wider or different scope)",
					e.key, Shown(e.value), Shown(now)).In(w.language))
			}
		}
	}
	return out
}

// WHY: 食い違う値を上書きすると人の設定が壊れるので、足すだけにする
func Merge(existing map[string]any, w Wanted) Merged {
	out, _ := clone(existing).(map[string]any)
	m := Merged{settings: out, scopeConflicts: scopeConflicts(existing, w), language: w.language}
	pluginLabel := "enabledPlugins." + w.plugin
	m.put(m.section("enabledPlugins", []string{pluginLabel}), pluginLabel, w.plugin, true)
	if len(m.conflicts) > 0 {
		m.pluginConflict = m.conflicts[0]
	}
	envLabels := make([]string, len(w.env))
	for i, e := range w.env {
		envLabels[i] = "env." + e.key
	}
	env := m.section("env", envLabels)
	for _, e := range w.env {
		m.put(env, "env."+e.key, e.key, e.value)
	}
	denyLabels := make([]string, len(w.deny))
	for i, rule := range w.deny {
		denyLabels[i] = "permissions.deny: " + rule
	}
	perms := m.section("permissions", denyLabels)
	if perms == nil {
		return m
	}
	if _, ok := perms["deny"]; !ok {
		perms["deny"] = []any{}
	}
	deny, isList := perms["deny"].([]any)
	if !isList {
		for _, label := range denyLabels {
			m.conflicts = append(m.conflicts, message.New("%s（permissions.deny が並びでないので触らない）", "%s (permissions.deny is not a list, so it is left as is)", label).In(m.language))
		}
		return m
	}
	for i, rule := range w.deny {
		if slices.Contains(deny, any(rule)) {
			m.same = append(m.same, denyLabels[i])
			continue
		}
		deny = append(deny, rule)
		m.added = append(m.added, denyLabels[i])
	}
	perms["deny"] = deny
	return m
}
