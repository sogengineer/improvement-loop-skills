//declscope:core

// WHY: 表を map で読むとキーの並びが失われて出力の並びが変わるので、順を保って読む
package checkplan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
)

const (
	unmatched           = "UNMATCHED"
	tableRel            = "tools/check-plan.json"
	defaultFastMinutes  = 5
	defaultLightMinutes = 12
	defaultHeavyMinutes = 40
	versionOnlyKey      = "only_core_version"
)

var errShape = errors.New("検査の表の形が違う")

type command struct {
	Cwd  string   `json:"cwd"`
	Argv []string `json:"argv"`
}

type check struct {
	ID            string    `json:"id"`
	Label         string    `json:"label"`
	Commands      []command `json:"commands"`
	OnlyByTrigger bool      `json:"only_by_trigger"`
	TriggerLabel  string    `json:"trigger_label"`
	BeforePR      bool      `json:"pr_only"`
	UsesChrome    bool      `json:"uses_chrome"`
	CoveredBy     string    `json:"covered_by"`
	Requires      string    `json:"requires"`
	InstallsDeps  bool      `json:"installs_deps"`
	UsesDeps      bool      `json:"uses_deps"`
	BuildsImage   bool      `json:"docker_build"`
	canon         string
}

type group struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Patterns    []string `json:"globs"`
	versionOnly bool
	globs       globs
	canon       string
}

type entry struct {
	Check string   `json:"check"`
	IfAny []string `json:"if_any"`
	gated bool
	globs globs
}

type row struct {
	group   string
	all     bool
	entries []entry
	canon   string
}

type trigger struct {
	check    string
	patterns []string
	globs    globs
	canon    string
}

type heavyTarget struct {
	check   string
	minutes float64
}

type timing struct {
	fast, light, heavyTheme float64
	heavy                   []heavyTarget
}

type table struct {
	baseDefault string
	groups      []group
	checks      []check
	rows        []row
	triggers    []trigger
	noRows      []string
	timing      timing
	others      map[string]string
}

type globs []*regexp.Regexp

// WHY: path.Match は `**` を解さないので、置き換えると階層をまたぐ指定が効かない
func newGlobs(patterns []string) globs {
	out := make(globs, 0, len(patterns))
	for _, glob := range patterns {
		source := `\A(?:`
		for i := 0; i < len(glob); {
			switch {
			case strings.HasPrefix(glob[i:], "**/"):
				source, i = source+`(?:.*/)?`, i+len("**/")
			case strings.HasPrefix(glob[i:], "**"):
				source, i = source+`.*`, i+len("**")
			case glob[i] == '*':
				source, i = source+`[^/]*`, i+1
			case glob[i] == '?':
				source, i = source+`[^/]`, i+1
			default:
				next := i + 1
				for next < len(glob) && glob[next]&0xC0 == 0x80 {
					next++
				}
				source, i = source+regexp.QuoteMeta(glob[i:next]), next
			}
		}
		out = append(out, regexp.MustCompile(source+`)\z`))
	}
	return out
}

func (g globs) first(paths []string) (string, bool) {
	for _, path := range paths {
		for _, re := range g {
			if re.MatchString(path) {
				return path, true
			}
		}
	}
	return "", false
}

func (g globs) match(path string) bool {
	_, ok := g.first([]string{path})
	return ok
}

func (c check) triggerLabel() string {
	if c.TriggerLabel == "" {
		return "組み立ての手順のファイル"
	}
	return c.TriggerLabel
}

func (g group) key() string   { return g.ID }
func (c check) key() string   { return c.ID }
func (r row) key() string     { return r.group }
func (t trigger) key() string { return t.check }

func find[T interface{ key() string }](items []T, id string) (T, bool) {
	for _, item := range items {
		if item.key() == id {
			return item, true
		}
	}
	var zero T
	return zero, false
}

func (t table) groupLabels() map[string]string {
	out := map[string]string{}
	for _, g := range t.groups {
		out[g.ID] = g.Label
	}
	return out
}

func (t table) checkLabels() map[string]string {
	out := map[string]string{}
	for _, c := range t.checks {
		out[c.ID] = c.Label
	}
	return out
}

func (t table) groupOf(path string, versionOnly map[string]bool) string {
	for _, g := range t.groups {
		if (!g.versionOnly || versionOnly[path]) && g.globs.match(path) {
			return g.ID
		}
	}
	return unmatched
}

type ordered struct {
	keys   []string
	values map[string]json.RawMessage
}

func readOrdered(raw json.RawMessage) (ordered, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return ordered{}, errShape
	}
	out := ordered{values: map[string]json.RawMessage{}}
	for dec.More() {
		keyToken, err := dec.Token()
		key, ok := keyToken.(string)
		var value json.RawMessage
		if err != nil || !ok || dec.Decode(&value) != nil {
			return ordered{}, errShape
		}
		if _, dup := out.values[key]; !dup {
			out.keys = append(out.keys, key)
		}
		out.values[key] = value
	}
	return out, nil
}

func canon(raw json.RawMessage) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return "", errShape
	}
	return string(canonicalJSON(value)) + "\n", nil
}

func eachItem(raw json.RawMessage, each func(item json.RawMessage, text string) error) error {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return fmt.Errorf("%w: %w", errShape, err)
	}
	for _, item := range items {
		text, err := canon(item)
		if err == nil {
			err = each(item, text)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func loadTable(path string) (table, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return table{}, err
	}
	return decodeTable(data)
}

func decodeTable(data []byte) (table, error) {
	top, err := readOrdered(data)
	if err != nil {
		return table{}, err
	}
	var t table
	err = eachItem(top.values["groups"], func(item json.RawMessage, text string) error {
		g := group{canon: text}
		var keys map[string]any
		if json.Unmarshal(item, &g) != nil || json.Unmarshal(item, &keys) != nil || g.ID == "" {
			return errShape
		}
		g.versionOnly = keys[versionOnlyKey] == true
		g.globs = newGlobs(g.Patterns)
		t.groups = append(t.groups, g)
		return nil
	})
	if err == nil {
		err = eachItem(top.values["checks"], func(item json.RawMessage, text string) error {
			c := check{canon: text}
			if json.Unmarshal(item, &c) != nil || c.ID == "" {
				return errShape
			}
			t.checks = append(t.checks, c)
			return nil
		})
	}
	if err == nil {
		err = eachKey(top.values["table"], func(id string, value json.RawMessage, text string) error {
			r, err := decodeRow(id, value, text)
			t.rows = append(t.rows, r)
			return err
		})
	}
	if err == nil {
		err = eachKey(top.values["triggers"], func(id string, value json.RawMessage, text string) error {
			var patterns []string
			if json.Unmarshal(value, &patterns) != nil {
				return errShape
			}
			t.triggers = append(t.triggers, trigger{check: id, patterns: patterns, globs: newGlobs(patterns), canon: text})
			return nil
		})
	}
	if err == nil {
		t.timing, err = decodeTiming(top.values["timing"])
	}
	if err != nil {
		return table{}, err
	}
	return t, t.readSettings(top)
}

func (t *table) readSettings(top ordered) error {
	t.others = map[string]string{}
	for _, key := range top.keys {
		switch key {
		case "groups", "checks", "table", "triggers":
		default:
			text, err := canon(top.values[key])
			if err != nil {
				return err
			}
			t.others[key] = text
		}
	}
	if json.Unmarshal(top.values["base_default"], &t.baseDefault) != nil {
		t.baseDefault = ""
	}
	var items []any
	if json.Unmarshal(top.values["no_row_groups"], &items) == nil {
		for _, item := range items {
			if text, ok := item.(string); ok {
				t.noRows = append(t.noRows, text)
			}
		}
	}
	return nil
}

func eachKey(raw json.RawMessage, each func(id string, value json.RawMessage, text string) error) error {
	top, err := readOrdered(raw)
	for _, id := range top.keys {
		text, canonErr := canon(top.values[id])
		if canonErr == nil {
			canonErr = each(id, top.values[id], text)
		}
		if canonErr != nil {
			return canonErr
		}
	}
	return err
}

func decodeRow(id string, value json.RawMessage, text string) (row, error) {
	r := row{group: id, canon: text}
	var word string
	if json.Unmarshal(value, &word) == nil {
		r.all = word == "all"
		return r, nil
	}
	return r, eachItem(value, func(item json.RawMessage, _ string) error {
		var e entry
		if json.Unmarshal(item, &e.Check) != nil {
			if json.Unmarshal(item, &e) != nil || e.Check == "" || e.IfAny == nil {
				return errShape
			}
			e.gated, e.globs = true, newGlobs(e.IfAny)
		}
		r.entries = append(r.entries, e)
		return nil
	})
}

func decodeTiming(raw json.RawMessage) (timing, error) {
	out := timing{fast: defaultFastMinutes, light: defaultLightMinutes, heavyTheme: defaultHeavyMinutes}
	top, err := readOrdered(raw)
	if len(raw) == 0 || err != nil {
		return out, nil
	}
	number := func(raw json.RawMessage, fallback float64) float64 {
		var v float64
		if json.Unmarshal(raw, &v) != nil {
			return fallback
		}
		return v
	}
	out.fast = number(top.values["fast_minutes"], out.fast)
	if themes, err := readOrdered(top.values["theme_minutes"]); err == nil {
		out.light, out.heavyTheme = number(themes.values["light"], out.light), number(themes.values["heavy"], out.heavyTheme)
	}
	if targets, err := readOrdered(top.values["heavy"]); err == nil {
		for _, key := range targets.keys {
			var v float64
			if json.Unmarshal(targets.values[key], &v) != nil {
				return timing{}, fmt.Errorf("%w: timing.heavy.%s", errShape, key)
			}
			out.heavy = append(out.heavy, heavyTarget{check: key, minutes: v})
		}
	}
	return out, nil
}
