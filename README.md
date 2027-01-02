<div align="center">

English | [日本語](README.ja.md)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/logo-dark.svg">
  <img src="docs/images/logo-light.svg" alt="Improvement Loop" width="400">
</picture>

# improvement-loop-skills

**Leave your problems, and AI picks, verifies, builds, and opens the PR, all unattended.**

![version 1.33.0](https://img.shields.io/badge/version-1.33.0-3e481d?style=flat-square)
![Claude Code plugin](https://img.shields.io/badge/Claude_Code-plugin-74834a?style=flat-square)
![License MIT](https://img.shields.io/badge/license-MIT-74834a?style=flat-square)
![Runs unattended](https://img.shields.io/badge/runs-unattended_on_a_schedule-f0ad0a?style=flat-square)

[Getting started](#getting-started) · [Screens](#screens) · [How it works](#how-it-works) · [Glossary](GLOSSARY.md) · [Changelog](CHANGELOG.md)

</div>

You file requests, then review the finished PR and its evidence and decide whether to merge.

It works in English and Japanese. You choose the language of a loop in its settings (`loopctl init --lang en`), and the AI writes PRs and questions in that one language only. You choose the display language of the Loop Board separately. The detailed guides are still only in Japanese.

| Reader | Start here |
|---|---|
| New here | [Why it is built this way](#why-it-is-built-this-way) → [Screens](#screens) |
| Installing and running it | [Getting started](#getting-started) → [When will you be called?](#when-will-you-be-called) |
| Changing these skills | [How it works](#how-it-works) → [Appendix](#appendix) → [CONTRIBUTING.md](CONTRIBUTING.md) |

## Why it is built this way

| What tends to happen when you hand work to AI | What these skills do about it |
|---|---|
| Each run jumps to a different step, and nobody records why | The engine's code decides the next step and the gate from the record |
| It says it is done, but you cannot tell whether it is | The engine runs the checks itself, and acceptance criteria are verified with evidence |
| A weak idea gets patched again and again until it passes | Low-priority AI ideas, and ideas whose premise does not hold, are rejected |
| After a crash, nobody knows where to resume | The state is rebuilt from the record, and work resumes from the step where it stopped |

## Screens

The Loop Board is where you watch progress and send answers and instructions. Open it in the [Mac app](apps/desktop/README.md) or in a browser.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/progress-dark.png">
  <img src="docs/images/progress-light.png" alt="Progress screen. Request cards are laid out in 5 columns: intake, design, implementation, checks and review, and awaiting merge." width="838">
</picture>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/question-dark.png">
    <img src="docs/images/question-light.png" alt="Question screen. Read what happened, the choices, and why one is recommended, then send your answer." width="49%">
  </picture>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/approve-dark.png">
    <img src="docs/images/approve-light.png" alt="PR screen. Look at the summary, check results, and description, then Approve and merge." width="49%">
  </picture>
</p>

| What you want to do | Where on the screen |
|---|---|
| See how far each request has got. Click a card to see the steps it went through and its handoffs | Progress (進捗) |
| Answer questions. Choose an instruction for a theme that kept failing | Your turn (あなたの対応待ち) |
| Send steering to a request in progress. File a request for the next round | Add steering (追加で指定する) |
| Look at the PR summary, checks, and description. Approve and merge from the Mac app | Merge and done (マージと完了) |

The pictures show the Japanese display. Choose Language on the screen to switch to English. To learn how to read the screens, see the [Loop Board README](skills/improvement-loop/board/README.md).

## Getting started

You need [Node.js](https://nodejs.org/) (18 or later), Claude Code, the [GitHub CLI](https://cli.github.com/) (`gh`), and a GitHub repository you can write to. It runs on Mac and Linux.

### 1. Install

```bash
npm install -g improvement-loop
```

### 2. Set up the target repository

```bash
cd my-app
loopctl init
```

It reads the repository and proposes settings. You only need to check that the check command is right. If it is wrong, answer `n` and rewrite it.

```text
Target: you/my-app (main)  ~/my-app
Prepare: npm ci (from package-lock.json)
Check: npm run check (from package.json)
Build: npm run build (from package.json)
Independent review: codex exec --sandbox read-only
Agent: claude -p --permission-mode auto (edits and commands go through Claude Code's automatic review)
Rounds: 3 (max PRs per round: 2)
Folder: ~/agent-reports/my-app-1
Installs: Claude Code skills and hooks, Loop Board (~/Applications)
Language: English (--lang ja for 日本語)

Create it with these settings? [Y/n]
```

### 3. Leave your problems and run it

```bash
loopctl request "When a read fails, I cannot tell why"
loopctl runner
```

If you do not file any requests, the AI looks for things to fix on its own. It keeps running until it finishes 3 rounds (up to 2 PRs per round) or you stop it with Ctrl+C.

### 4. Look at the PR and decide

```bash
open ~/Applications/"Loop Board.app"
```

Watch the progress and answer questions as they come. When a PR is ready, read it and decide whether to merge. On Linux, use `loopctl status` or the [browser screen](skills/improvement-loop/references/setup.md#loop-board-を起こす任意).

| What you want to do | What to do |
|---|---|
| Keep running overnight, even after closing the terminal | [Run unattended](skills/improvement-loop/references/setup.md#5-無人で回し続ける) |
| Continue after all rounds have finished | Run `loopctl init` again. It carries over the previous settings |
| Upgrade | Stop the runner, then `npm install -g improvement-loop@latest && loopctl setup` ([what to watch out for](skills/improvement-loop/references/setup.md#スキル集を更新するとき古い記録設定との互換)) |
| Fine-tune the settings | [Review the generated settings](skills/improvement-loop/references/setup.md#作った設定を見直す) |
| Use just one skill, or install from source | [Other ways to install](skills/improvement-loop/references/setup.md#ほかの入れ方) |
| Something is not working | [What to check after the first round](skills/improvement-loop/references/setup.md#1周目の後に確かめること) |

## When will you be called?

```mermaid
flowchart LR
  A0(["Start<br/>once, by yourself"])
  subgraph L["The loop moves on and calls you when"]
    Q["Question<br/>AI needs a decision"]
    E["Escalation<br/>failures hit a limit"]
    P["A PR is ready"]
  end
  N["Notice<br/>notification command, Loop Board<br/>loopctl status"]
  YA(["Answer"])
  YI(["Choose an instruction<br/>retry, abandon this theme, halt the loop"])
  YM(["Decide whether to merge<br/>in the Mac app or on GitHub"])
  GO["That theme continues<br/>other themes do not stop"]

  A0 -->|the loop runs| L
  Q --> N --> YA --> GO
  E --> N --> YI --> GO
  P --> YM

  classDef you fill:#fff3b0,stroke:#b59b00,color:#000
  class A0,YA,YI,YM you
```

| Situation | What to do |
|---|---|
| Start | `loopctl runner` |
| Add a request for the next round | `loopctl request "<your problem>"` |
| Answer a question | `loopctl answer --lane <lane> --question <question> --choice <choice>` |
| Send steering to a request in progress | `loopctl steer --lane <lane> --text <text>` |
| Choose an instruction | `loopctl runner instruct --lane <lane> retry` (try again) or `abandon` (give up). To record what you decided when retrying, add `--text '<what you decided>'`; it is always included in later agents' prompts. To halt the whole loop, `loopctl runner instruct halt` |
| See your turn | The Loop Board, or `loopctl status`. You can also send answers and instructions from the screen |
| Merge | "Merge and done" in the Mac app, or on GitHub. By default the loop does not merge |

Type all of these inside the target repository. From anywhere else, add `--config <config>`.

The loop does not send notices for PRs. GitHub notifications tell you about them. Your answer goes into every prompt until that step passes. To write the notification command, see [setup.md, "Notifications for questions and unexpected stops"](skills/improvement-loop/references/setup.md#問いと予期せぬ停止の通知任意).

## How it works

Each diagram answers one question. Follow the links for details.

### Before you read

| Term | Meaning |
|---|---|
| loop | The improvement process run against one repository, plus the folder holding its record and settings |
| round | One cycle from picking requests to looking back |
| theme | One request selected in a round. It becomes 1 PR |
| step | A piece of work within a round. There are 8 |
| engine | The part that reads the record and decides the next step and the gate. It makes no judgment calls |
| runner | A program that repeatedly asks the engine what is next, starts an agent, and writes the result to the record |
| agent | An AI that does the work of one step in a fresh context |
| gate | The engine's decision, from the record alone, on whether to move on |
| record | A single append-only file, one line at a time. The state is rebuilt from it every time |
| escalation | When failures hit a limit, the loop stops trying to fix them and hands over to a person. The theme handed over (or the whole loop) is then in an unexpected stop |

Other terms are in the [glossary](GLOSSARY.md).

### How does the whole thing work?

```mermaid
flowchart LR
  YOU(["You"])
  subgraph LOOP["loopctl (a single executable)"]
    RUN["Runner<br/>always running, watches time"]
    ENG["Engine<br/>decides what is next, gates"]
    REC[("Record<br/>append one line at a time")]
    STEP["Child process per run<br/>prepare and verify"]
  end
  AG["Agent<br/>AI does the work"]
  GIT[("git and GitHub")]
  BOARD["Loop Board<br/>browser or Mac app"]

  YOU -->|start| RUN
  YOU -->|answer and instruct| REC
  RUN -->|what next?| ENG
  ENG -->|read| REC
  RUN -->|write| REC
  RUN -->|start| STEP
  STEP -->|start| AG
  STEP -->|workspace, draft PR| GIT
  AG -->|write code| GIT
  YOU -->|view and click| BOARD
  BOARD -->|read| REC
  BOARD -->|answers and instructions| REC
  BOARD -->|resume| RUN

  classDef you fill:#fff3b0,stroke:#b59b00,color:#000
  class YOU you
```

- The runner and the engine run in the same process. If the runner crashes, the OS restarts it.
- Engine code runs in 2 places.
  - In the same process as the runner: it reads the record and decides the next step and the gate.
  - In the child process started for each run (`loopctl step`): it prepares the workspace, starts the agent, verifies the reply, and writes it to a result file. Checks and PRs are done by this code, not by the agent.
- The child process does not write to the record. The runner reads the result file, and the engine turns it into a log entry.
- Only the runner and your commands (answer, instruct, resume) write to the record.
- The Loop Board does not write to the record directly. It runs the same commands you would type in a terminal.

### How does one round flow?

```mermaid
flowchart TB
  S1["① Intake<br/>AI scores requests and decides which to select"]
  subgraph TH["Per theme (many run at once)"]
    direction LR
    S2["② Requirements and design<br/>AI"] --> S3["③ Slice implementation<br/>AI"]
    S3 --> S4["④ Automated checks<br/>engine"]
    S4 --> S5["⑤ Independent review and fixes<br/>a different AI"]
    S5 --> S6["⑥ Acceptance<br/>AI runs it"]
    S6 --> S7["⑦ Publish PR<br/>engine"]
    S4 & S5 & S6 & S7 -.->|back| S3
    S3 -.->|back| S2
  end
  S8["⑧ Numbers and retrospective<br/>engine counts, AI reflects"]
  S1 -->|each selected request becomes one theme| TH
  TH -->|once every theme is closed| S8
  S8 -.->|next round| S1

  classDef eng fill:#fff4e5,stroke:#d9822b,color:#000
  classDef ai fill:#e8f0fe,stroke:#4a6fd1,color:#000
  class S4,S7,S8 eng
  class S1,S2,S3,S5,S6 ai
```

- Each of the steps ① to ⑧ has one gate, 8 in all. Every gate returns one of these 5 values from the record alone.

  | Value | Meaning |
  |---|---|
  | pass | Go on to the next step |
  | redo | Run the same step again, with the reason added to the next prompt |
  | back | Return to an earlier step. A failure in ④ to ⑦ goes back to ③; if ③ finds that a requirement does not match the facts, it goes back to ②. Once a fix is committed, ⑤ and ⑥, which had passed, run again |
  | ask | Ask you a question; the theme waits for your answer |
  | abandon | Give up a theme that had been selected |

- In ④ the engine runs the check commands. In ⑥ an agent actually runs the app and reports, with evidence, whether each acceptance criterion is met.
- ③ runs per slice (a small unit covering part of the acceptance criteria) and merges into the theme's branch. Slices that touch different files proceed at the same time.
- ⑦ opens a draft PR and moves on to ⑧ without waiting for the merge.
- The step table is defined in [`internal/engine/domain/step/table.go`](internal/engine/domain/step/table.go), and `go run ./cmd/loopctl contract` prints the same names.

### What happens when something fails or stops?

```mermaid
flowchart TB
  F["A run did not pass"] --> K{"What happened?"}
  K -->|no reply, wrong shape, timed out| R1["Redo the same step"]
  K -->|failed checks, review, acceptance, or pre-PR checks| R2["Back to implementation"]
  K -->|usage limit, provider unreachable| R3["Wait until it lifts<br/>not counted as an attempt"]
  K -->|runner or PC went down| R4["OS restarts the runner<br/>continue from the record"]
  K -->|permission denied| R5["Retry with the denial message"]
  R1 & R2 & R3 & R4 & R5 --> LIM{"Hit a limit?"}
  LIM -->|not yet| GO["The loop continues by itself"]
  LIM -->|yes| ESC["Escalation<br/>only that theme stops"]
  STUCK["The engine stayed unable<br/>to decide what is next"] --> ESCL["Escalation of<br/>the whole loop"]
  ESC --> NOTE["Notify you"]
  ESCL --> NOTE
  NOTE --> YOU(["Choose an instruction"])

  classDef bad fill:#fde8e8,stroke:#c0392b,color:#000
  classDef you fill:#fff3b0,stroke:#b59b00,color:#000
  class ESC,ESCL bad
  class YOU you
```

The loop never stops silently. It stops only when all rounds are finished, when it is waiting for your answer, or on an escalation (unexpected stop). You are always notified of the last 2.

| Limit (hitting it escalates) | Value |
|---|---|
| Time per run | 90 minutes for implementation, 60 minutes for checks and acceptance, 20 minutes for others. Past that, it is stopped and redone |
| Attempts at the same step | 3. Implementation gets 5 |
| Review and fix round trips | 2. If only medium findings remain after that, they are written in the PR description and it proceeds. If a high one, or one that names an unmet acceptance criterion (treated as medium even when low), remains, it does not proceed and escalates at the limit of 3 review tries. A fix sent back by review also gets low findings that appeared on the same file 2 or more times in a row, with the count. Choosing retry for the theme restarts the count from 0 |
| Waiting (reschedule) | 6 times in one step, or 6 hours in total |
| Same denial (permission denied) | 2 times in a row. If the preflight check before starting is denied, immediately |
| Whole theme | 100 attempts in total, 10 hours of running time in total, 150M tokens |
| Runner restarts | On the 4th within 1 hour |

The limits are defined in [`internal/record/domain/limit.go`](internal/record/domain/limit.go) and the step table. The runner's state transitions are written as a spec (TLA+) in [`internal/runner/spec/Runner.tla`](internal/runner/spec/Runner.tla). A model check verifies them.

## Safety guards

| Guard | What it does |
|---|---|
| Merge | Not done by default. A person decides in the Mac app or on GitHub. The guard hook refuses merges and un-drafting by the loop's agents |
| push and PR | Agents do not push. The engine opens PRs as drafts. The guard hook skips confirmation only for push and PR operations on branches with the agreed prefixes |
| Protected files | The hook (`loopctl hook property-guard`) refuses edits that would quietly weaken the property ledger, property tests, or gate code |
| Production and secrets | No deploys or production database operations. Keys and tokens are not written to records, PRs, or logs |

All the rules and how to stop the loop are in [setup.md, "Safety rules and how to stop"](skills/improvement-loop/references/setup.md#安全のための決まりと止め方).

## Included skills

Under `skills/` there are 10 skills and a folder of loop-wide material, `improvement-loop`. In loop order:

| Step | Skill | In short |
|---|---|---|
| Overall | `improvement-loop` (material folder) | Holds the setup guide ([setup.md](skills/improvement-loop/references/setup.md)), sample settings, and the [Loop Board](skills/improvement-loop/board/README.md) |
| Collect | [`improvement-candidates`](skills/improvement-candidates/SKILL.md) | Finds improvement candidates and new initiatives from the code and market information |
| Collect and define | [`requirement-definition`](skills/requirement-definition/SKILL.md) | Shapes requests into uniform request tickets and writes requirement definitions for the selected ones |
| Pick and verify | [`requirement-impact-review`](skills/requirement-impact-review/SKILL.md) | Prioritizes request tickets, decides which to select, checks their premises against the code, and writes a premise check |
| Pick and verify | [`ui-audit`](skills/ui-audit/SKILL.md) | Only in rounds themed on screen cleanup: reviews screens against criteria and proposes fixes |
| Design | [`improvement-design`](skills/improvement-design/SKILL.md) | Writes a design and test design from the requirement definition and premise check |
| Build and PR | [`implement-with-evidence`](skills/implement-with-evidence/SKILL.md) | Implements each theme in its own worktree and opens a PR with evidence (test results and run logs) |
| Verify | [`diff-second-opinion`](skills/diff-second-opinion/SKILL.md) | Has a different AI (e.g. codex) review the diff once (independent review) |
| Standalone | [`pr-body-writing`](skills/pr-body-writing/SKILL.md) | The original guide to writing PR descriptions. The loop uses the copy in `implement-with-evidence` |
| Standalone | [`design-review`](skills/design-review/SKILL.md) | Reviews a design document from 4 angles: logic, requirements, legal, and a different AI |
| Standalone | [`design-revise`](skills/design-revise/SKILL.md) | Revises the design using only the fixable findings left after review |

The 3 "Standalone" skills are not called by the loop. You can use them on their own, for example to ask for just a design review.

## Appendix

### Map of the documents

| What you want to know | What to read |
|---|---|
| From installation to scheduled runs | [setup.md](skills/improvement-loop/references/setup.md) |
| Term definitions, steps, gate values, log entry types | [GLOSSARY.md](GLOSSARY.md) |
| Prompt templates for each step | [`internal/engine/infrastructure/templates/text/`](internal/engine/infrastructure/templates/text) |
| End-to-end scenario tests | [`internal/scenario/README.md`](internal/scenario/README.md) |
| Development tools (check selection, ledger, budget, generation) | [`internal/devtools/checkplan/README.md`](internal/devtools/checkplan/README.md) · [`internal/devtools/ledger/README.md`](internal/devtools/ledger/README.md) |
| How the hooks are distributed | [`plugins/improvement-loop-guards/bin/README.md`](plugins/improvement-loop-guards/bin/README.md) |
| Progress screen | [Loop Board README](skills/improvement-loop/board/README.md) |
| Open the screen as a Mac app | [App README](apps/desktop/README.md) |
| Changes per version | [CHANGELOG.md](CHANGELOG.md) |
| Upgrading and compatibility with old records and settings | [setup.md, "When you update the skills"](skills/improvement-loop/references/setup.md#スキル集を更新するとき古い記録設定との互換) |
| The principles every agent in the loop decides by | [principles.md](internal/engine/infrastructure/templates/principles.md) |
| Changing and testing these skills | [CONTRIBUTING.md](CONTRIBUTING.md) |

### Repository layout

```text
.claude-plugin/                   plugin list and the skills plugin
skills/<name>/                    each skill's SKILL.md and references/
skills/improvement-loop/board/    Loop Board screens (TypeScript)
plugins/improvement-loop-guards/  guard hooks (decisions made by loopctl hook)
apps/desktop/                     Loop Board Mac app
cmd/loopctl/                      executable entry point
internal/                         engine, record, runner, Loop Board server, hooks, dev tools, end-to-end scenarios
testdata/                         fixed samples of replies, hooks, and more
docs/images/                      images for this README
GLOSSARY.md                       term definitions (ubiquitous language)
tools/                            check table, ledgers, Go lint
```

The rules for changing these skills are in [CONTRIBUTING.md](CONTRIBUTING.md). For this repository's own checks, you can select and run only the ones relevant to a diff (`go run ./cmd/loopctl dev checkplan plan`).

### How the code is divided

```mermaid
flowchart TB
  subgraph OUT["Frameworks and Drivers: git, GitHub, claude, codex, OS, record file"]
    subgraph ADP["Interface Adapters (interface, infrastructure, cmd)"]
      CMD["Command<br/>loopctl subcommands"]
      CTL["Controller<br/>drives the runner, starts each run"]
      PRE["Presenter<br/>log entries, your-turn text"]
      GW["Gateway<br/>implements interfaces"]
      INF["Infrastructure<br/>runs external commands"]
      subgraph UC["UseCase (application)"]
        UCN["Engine: decides what is next<br/>procedure for one run<br/>Runner: start and watch"]
        subgraph EN["Entity (domain)"]
          ENN["step table, limits<br/>log entry types, lane state"]
        end
      end
    end
  end
  CMD --> CTL --> UCN --> ENN
  UCN -.->|called through interfaces| GW
  UCN -.->|called through interfaces| PRE
  GW --> INF
```

Arrows show the direction of calls. Inner layers know nothing about outer ones. A dotted line means the outer layer implements an interface that the UseCase side defines, so the import runs opposite to the call. The layer check ([`internal/archrule`](internal/archrule); the direction table is `AllowedImports` in `tools/gorules/rules.go`) enforces import direction in `go test`.

| Layer | Location | Examples |
|---|---|---|
| Entity | `internal/*/domain` | step table (`engine/domain/step`), limits and log entry types (`record/domain`) |
| UseCase | `internal/*/application` | deciding what is next (`engine/application/engine`), procedure for one run (`engine/application/wrap`), runner (`runner/application`) |
| Gateway and Infrastructure | `internal/*/infrastructure` | git (`worktree`), checks (`check`), PRs (`publish`), agents (`agent`), preflight check (`preflight`), notices (`notice`), record file (`recordfile`) |
| Controller, Presenter, Command | `internal/*/interface` and `cmd/loopctl` | runner entry (`runnercli`), single-run entry (`stepcli`), start, status, answer (`enginecli`) |

#### Gateway and Infrastructure

A UseCase defines the interfaces it needs and calls them. A Gateway implements such an interface and runs external commands (that part is Infrastructure). The entry point connects the two by injecting implementations at startup. Here is the git example:

```mermaid
flowchart TB
  ENTRY["Entry point (interface)<br/>assembles at startup"]
  subgraph APP["UseCase (application)"]
    U["procedure for one run"]
    I["git interface<br/>placed on the UseCase side"]
    U -->|calls| I
  end
  subgraph INFRA["git package in infrastructure"]
    G["Gateway<br/>implements the interface"]
    T["Infrastructure<br/>runs git<br/>with a time limit"]
    G -->|uses| T
  end
  GIT[("git")]

  ENTRY -->|injects| U
  ENTRY -->|creates| G
  G -.->|satisfies| I
  T -->|runs| GIT

  classDef ext fill:#eeeeee,stroke:#777,color:#000
  class GIT ext
```

- The UseCase does not import the Gateway. The arrow points the other way (dotted) because the Gateway knows the interface on the UseCase side.
- Tests inject stand-ins through the same interfaces, so they can verify procedures without running external commands.

| Box in the diagram | Type and location |
|---|---|
| git interface | `WorktreePort` ([`internal/engine/application/wrap/ports.go`](internal/engine/application/wrap/ports.go)) |
| Gateway | the type returned by `NewWorktree` ([`internal/engine/infrastructure/worktree/git.go`](internal/engine/infrastructure/worktree/git.go)) |
| Infrastructure | `bounded.Command` ([`internal/platform/infrastructure/bounded`](internal/platform/infrastructure/bounded)). On timeout it returns without waiting for grandchildren |
| Entry point | `productionDeps` ([`internal/engine/interface/stepcli/deps.go`](internal/engine/interface/stepcli/deps.go)) |

The other interfaces follow the same shape. Every implementation package holds both the type that satisfies the interface (Gateway) and the place that runs external commands (Infrastructure).

| Interface (location) | Implementation package | External thing it runs |
|---|---|---|
| `CheckPort` (`engine/application/wrap`) | `engine/infrastructure/check` | check commands (`loopctl dev checkplan` or the `check-command` setting) |
| `PublishPort` (same) | `engine/infrastructure/publish` | `gh` and the script that opens PRs |
| `AgentPort` (same) | `engine/infrastructure/agent` | the configured command, such as claude or codex |
| `PreflightPort` (`runner/application`) | `runner/infrastructure/preflight` | dry runs of git, gh, and the guard hook |
| `NoticePort` (same) | `runner/infrastructure/notice` | the configured notification command |
| `ProcessPort` (same) | `runner/infrastructure/process` | OS process groups |
| `RecordPort` (`record/application/record`) | `record/infrastructure/recordfile` | the record file and OS locks |
| `EnginePort` (`runner/application`) | `cmd/loopctl/runner.go` passes in the engine | the engine in the same process (the runner and engine do not import each other's implementation, so the entry point that knows both connects them) |

The runner side is assembled in [`internal/runner/interface/runnercli/run.go`](internal/runner/interface/runnercli/run.go).

### How is quality protected?

Making something deterministic starts with enforcing it through lint. When we find a gap, we hand it to the earliest automated check that can catch it.

```mermaid
flowchart LR
  D["Diff"] --> SEL["Select checks<br/>from the diff"]
  SEL --> L1["1. lint<br/>own rules, golangci-lint<br/>declaration scope"]
  L1 --> L2["2. layer check<br/>import direction"]
  L2 --> L3["3. tests and property tests"]
  L3 --> L4["4. mutation<br/>breaking protected code fails tests"]
  L4 --> L5["5. spec (TLA+)<br/>model check"]
  L5 --> L6["6. budget<br/>limits on counts and lines"]
  LR1[("lint rule ledger<br/>only rules that stopped real bugs")] -.-> L1
  LR2[("property ledger")] -.-> L3
  LR2 -.-> L4
  G["Protected files<br/>agents cannot quietly weaken them<br/>changes need a human merge"] -.-> LR1
  G -.-> LR2
```

| Guard | What it does | Details |
|---|---|---|
| lint | Own rules (`tools/gorules`), golangci-lint, and declscope, which keeps declarations private to their file. Runs on all 3 platforms: darwin, linux, and windows | [CONTRIBUTING.md, "Go lint"](CONTRIBUTING.md#go-の-lint) |
| lint rule ledger | For each rule, records the commit with the original bug and the commit that fixed it, and a test verifies the rule fires there | ["lint rule ledger"](CONTRIBUTING.md#lint-の規則の台帳) |
| property ledger and mutation | Each fixed bug is covered by a randomized test with a fixed seed, which fails if the bug comes back. A change is rejected if every test still passes after the protected code is deliberately broken | ["property ledger"](CONTRIBUTING.md#性質の台帳) |
| spec (TLA+) | Verifies the runner's state transitions over every state of a chosen size | ["spec (TLA+)"](CONTRIBUTING.md#仕様tla) |
| budget | Limits on the number of steps, gates, and log entry types, and on lines of code. Only a person may raise them | `go run ./cmd/loopctl dev budget` |
| check selection | A table that selects checks from the diff (`tools/check-plan.json`) | ["how checks are selected"](CONTRIBUTING.md#検査の選び方) |

The loop treats serious findings it fixes in your repository the same way. It has the agent add a test or lint rule (a fix guard) that fails if the fix is reverted, and the engine verifies the guard by running it both before and after the fix.

## License

MIT ([`LICENSE`](LICENSE))
