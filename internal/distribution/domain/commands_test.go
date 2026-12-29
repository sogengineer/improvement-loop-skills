//declscope:core

package domain

import (
	"strings"
	"testing"
)

func TestTheCommandsAreChosenFromTheTableRowByRow(t *testing.T) {
	scripts := func(pairs ...string) map[string]string {
		out := map[string]string{}
		for i := 0; i < len(pairs); i += 2 {
			out[pairs[i]] = pairs[i+1]
		}
		return out
	}
	npmInit := scripts("test", `echo "Error: no test specified" && exit 1`)
	cases := []struct {
		name                  string
		files                 string
		scripts               map[string]string
		deps                  bool
		makefile              string
		tools                 []string
		prepare, check, build string
	}{
		{name: "何も無い"},
		{name: "bun の lock", files: "bun.lock package.json", scripts: scripts("test", "x"), prepare: "bun install --frozen-lockfile", check: "bun run test"},
		{name: "bun の古い lock", files: "bun.lockb", prepare: "bun install --frozen-lockfile"},
		{name: "pnpm", files: "pnpm-lock.yaml", scripts: scripts("check", "x"), tools: []string{"pnpm"}, prepare: "pnpm install --frozen-lockfile", check: "pnpm run check"},
		{name: "pnpm が無く corepack", files: "pnpm-lock.yaml", scripts: scripts("ci", "x"), tools: []string{"corepack"}, prepare: "corepack pnpm install --frozen-lockfile", check: "corepack pnpm run ci"},
		{name: "yarn の新しい形", files: "yarn.lock .yarnrc.yml", scripts: scripts("verify", "x"), prepare: "yarn install --immutable", check: "yarn run verify"},
		{name: "yarn", files: "yarn.lock", prepare: "yarn install --frozen-lockfile"},
		{name: "npm", files: "package-lock.json package.json", scripts: scripts("check", "x", "build", "y"), prepare: "npm ci", check: "npm run check", build: "npm run build"},
		{name: "shrinkwrap", files: "npm-shrinkwrap.json", prepare: "npm ci"},
		{name: "lock 無しで依存あり", files: "package.json", deps: true, prepare: "npm install --no-package-lock"},
		{name: "uv", files: "uv.lock", prepare: "uv sync", check: "uv run pytest"},
		{name: "poetry", files: "poetry.lock", prepare: "poetry install", check: "poetry run pytest"},
		{name: "rspec", files: "Gemfile.lock .rspec", prepare: "bundle install", check: "bundle exec rspec"},
		{name: "spec のフォルダ", files: "Gemfile.lock spec", prepare: "bundle install", check: "bundle exec rspec"},
		{name: "Gemfile だけ", files: "Gemfile.lock", prepare: "bundle install"},
		{name: "Node と Python", files: "package-lock.json uv.lock", prepare: "npm ci && uv sync", check: "uv run pytest"},
		{name: "Makefile の check", makefile: "check: lint\n\techo\nci:\n", scripts: scripts("check", "x"), check: "make check"},
		{name: "Makefile の ci", makefile: "ci:\n", check: "make ci"},
		{name: "validate", scripts: scripts("validate", "x"), check: "npm run validate"},
		{name: "lint・型・test", scripts: scripts("lint", "a", "tsc", "b", "typecheck", "c", "test", "d"), check: "npm run lint && npm run typecheck && npm run test"},
		{name: "型だけの別の名", scripts: scripts("type-check", "a"), check: "npm run type-check"},
		{name: "npm init の test は無い物", scripts: npmInit},
		{name: "watch は無い物", scripts: scripts("check", "vitest --watch", "build", "tsc -w --watch", "lint", "eslint ."), check: "npm run lint"},
		{name: "Makefile の lint と test", makefile: "lint test:\n\techo\n", check: "make lint test"},
		{name: "Makefile の test", makefile: "test: deps\n", check: "make test"},
		{name: "Makefile の lint", makefile: "lint::\n", check: "make lint"},
		{name: "目標の無い Makefile", makefile: "# check: コメント\n\tcheck:\n.check:\nall:\n"},
		{name: "代入の行は目標でない", makefile: "check:=1\nci ::= 2\ntest = a:b\nlint:::= x\n"},
		{name: "Go", files: "go.mod", check: "go vet ./... && go test ./...", build: "go build ./..."},
		{name: "Rust", files: "Cargo.toml", check: "cargo test", build: "cargo build"},
		{name: "Rails", files: "bin/rails test", check: "bin/rails test"},
		{name: "test の無い Rails", files: "bin/rails"},
		{name: "Gradle", files: "gradlew", check: "./gradlew check", build: "./gradlew assemble"},
		{name: "Maven の包み", files: "mvnw pom.xml", check: "./mvnw verify"},
		{name: "Maven", files: "pom.xml", check: "mvn verify"},
		{name: "Swift", files: "Package.swift", check: "swift test", build: "swift build"},
		{name: "build は Makefile が後", files: "go.mod", makefile: "build:\n", check: "go vet ./... && go test ./...", build: "make build"},
		{name: "build は script が先", scripts: scripts("build", "x"), makefile: "build:\ncheck:\n", check: "make check", build: "npm run build"},
	}
	for _, c := range cases {
		found := NewFacts(strings.Fields(c.files), c.scripts, c.deps, c.makefile, c.tools).Candidates()
		if found.Prepare().Line() != c.prepare || found.Check().Line() != c.check || found.Build().Line() != c.build {
			t.Errorf("%s: 準備 %q 検査 %q ビルド %q", c.name, found.Prepare().Line(), found.Check().Line(), found.Build().Line())
		}
	}
}

func TestTheSourceOfACommandIsNamed(t *testing.T) {
	found := NewFacts([]string{"package-lock.json", "uv.lock"}, map[string]string{"check": "x"}, false, "build:\n", nil).Candidates()
	if found.Prepare().From() != "package-lock.json, uv.lock" || found.Check().From() != "package.json" || found.Build().From() != "Makefile" {
		t.Fatalf("出どころ %q %q %q", found.Prepare().From(), found.Check().From(), found.Build().From())
	}
}
