//declscope:core

package domain

import (
	"slices"
	"strings"
)

type Command struct{ line, from string }

func NewCommand(line, from string) Command { return Command{line: line, from: from} }

func (c Command) Line() string { return c.line }

func (c Command) From() string { return c.from }

type Commands struct{ prepare, check, build Command }

func (c Commands) Prepare() Command { return c.prepare }

func (c Commands) Check() Command { return c.check }

func (c Commands) Build() Command { return c.build }

type Facts struct {
	files        []string
	scripts      map[string]string
	dependencies bool
	makefile     string
	tools        []string
}

func NewFacts(files []string, scripts map[string]string, dependencies bool, makefile string, tools []string) Facts {
	return Facts{files: files, scripts: scripts, dependencies: dependencies, makefile: makefile, tools: tools}
}

type stack struct {
	need         [][]string
	check, build string
}

func stacks() []stack {
	one := func(name, check, build string) stack {
		return stack{need: [][]string{{name}}, check: check, build: build}
	}
	return []stack{
		one("go.mod", "go vet ./... && go test ./...", "go build ./..."),
		one("Cargo.toml", "cargo test", "cargo build"),
		one("uv.lock", "uv run pytest", ""),
		one("poetry.lock", "poetry run pytest", ""),
		{need: [][]string{{"Gemfile.lock"}, {".rspec", "spec"}}, check: "bundle exec rspec"},
		{need: [][]string{{"bin/rails"}, {"test"}}, check: "bin/rails test"},
		one("gradlew", "./gradlew check", "./gradlew assemble"),
		one("mvnw", "./mvnw verify", ""),
		one("pom.xml", "mvn verify", ""),
		one("Package.swift", "swift test", "swift build"),
	}
}

func (f Facts) Candidates() Commands {
	targets := makeTargets(f.makefile)
	check, build := f.check(targets)
	switch {
	case f.script("build"):
		build = NewCommand(f.run()+" build", "package.json")
	case slices.Contains(targets, "build"):
		build = NewCommand("make build", "Makefile")
	}
	return Commands{prepare: f.prepare(), check: check, build: build}
}

func (f Facts) first(names ...string) string {
	for _, name := range names {
		if slices.Contains(f.files, name) {
			return name
		}
	}
	return ""
}

func (f Facts) pnpm() string {
	if !slices.Contains(f.tools, "pnpm") && slices.Contains(f.tools, "corepack") {
		return "corepack pnpm"
	}
	return "pnpm"
}

func (f Facts) run() string {
	switch {
	case f.first("bun.lock", "bun.lockb") != "":
		return "bun run"
	case f.first("pnpm-lock.yaml") != "":
		return f.pnpm() + " run"
	case f.first("yarn.lock") != "":
		return "yarn run"
	}
	return "npm run"
}

func (f Facts) node() Command {
	bun, npm := f.first("bun.lock", "bun.lockb"), f.first("package-lock.json", "npm-shrinkwrap.json")
	switch {
	case bun != "":
		return NewCommand("bun install --frozen-lockfile", bun)
	case f.first("pnpm-lock.yaml") != "":
		return NewCommand(f.pnpm()+" install --frozen-lockfile", "pnpm-lock.yaml")
	case f.first("yarn.lock") != "" && f.first(".yarnrc.yml") != "":
		return NewCommand("yarn install --immutable", "yarn.lock")
	case f.first("yarn.lock") != "":
		return NewCommand("yarn install --frozen-lockfile", "yarn.lock")
	case npm != "":
		return NewCommand("npm ci", npm)
	case f.dependencies:
		return NewCommand("npm install --no-package-lock", "package.json")
	}
	return Command{}
}

func (f Facts) prepare() Command {
	found := []Command{f.node()}
	for _, lock := range [][2]string{{"uv.lock", "uv sync"}, {"poetry.lock", "poetry install"}, {"Gemfile.lock", "bundle install"}} {
		if f.first(lock[0]) != "" {
			found = append(found, NewCommand(lock[1], lock[0]))
		}
	}
	var lines, from []string
	for _, c := range found {
		if c.line != "" {
			lines, from = append(lines, c.line), append(from, c.from)
		}
	}
	return NewCommand(strings.Join(lines, " && "), strings.Join(from, ", "))
}

// WHY: npm init の test は必ず落ち、watch の script は終わらないので、検査にすると回せない
func (f Facts) script(name string) bool {
	line, ok := f.scripts[name]
	return ok && !strings.Contains(line, "no test specified") && !strings.Contains(line, "watch")
}

func (f Facts) check(targets []string) (check, build Command) {
	for _, name := range []string{"check", "ci"} {
		if slices.Contains(targets, name) {
			return NewCommand("make "+name, "Makefile"), Command{}
		}
	}
	for _, name := range []string{"check", "ci", "validate", "verify"} {
		if f.script(name) {
			return NewCommand(f.run()+" "+name, "package.json"), Command{}
		}
	}
	var lines []string
	for _, group := range [][]string{{"lint"}, {"typecheck", "type-check", "tsc"}, {"test"}} {
		if i := slices.IndexFunc(group, f.script); i >= 0 {
			lines = append(lines, f.run()+" "+group[i])
		}
	}
	if len(lines) > 0 {
		return NewCommand(strings.Join(lines, " && "), "package.json"), Command{}
	}
	made := "make"
	for _, name := range []string{"lint", "test"} {
		if slices.Contains(targets, name) {
			made += " " + name
		}
	}
	if made != "make" {
		return NewCommand(made, "Makefile"), Command{}
	}
	for _, s := range stacks() {
		if !slices.ContainsFunc(s.need, func(group []string) bool { return f.first(group...) == "" }) {
			from := f.first(s.need[0]...)
			return NewCommand(s.check, from), NewCommand(s.build, from)
		}
	}
	return Command{}, Command{}
}

func makeTargets(makefile string) []string {
	var out []string
	for _, line := range strings.Split(makefile, "\n") {
		head, rest, found := strings.Cut(line, ":")
		if !found || strings.HasPrefix(line, "\t") || strings.ContainsAny(head, "=#") || strings.HasPrefix(strings.TrimLeft(rest, ":"), "=") {
			continue
		}
		for _, name := range strings.Fields(head) {
			if !strings.HasPrefix(name, ".") {
				out = append(out, name)
			}
		}
	}
	return out
}
