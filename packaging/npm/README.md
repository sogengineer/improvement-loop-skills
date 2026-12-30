# improvement-loop

English | [日本語](https://github.com/sogengineer/improvement-loop-skills/blob/main/packaging/npm/README.ja.md)

Claude Code skills that work unattended. Leave your problems, and they pick, verify, build, and open draft PRs.

It works in English and Japanese. You choose the language of a loop in its settings (`loopctl init --lang en`), and the AI writes PRs and questions in that one language only. You choose the display language of the Loop Board separately. The detailed guides are still only in Japanese.

```sh
npm install -g improvement-loop
cd <your-repository>
loopctl init
loopctl runner
```

- Requirements: Node.js 18 or later, a GitHub repository you can write to, Claude Code, GitHub CLI (gh), and Mac or Linux (arm64 and x64)
- Usage: https://github.com/sogengineer/improvement-loop-skills#readme
