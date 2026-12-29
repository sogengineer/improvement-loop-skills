# フックの実行ファイル

ガードのフックの登録（`hooks/hooks.json`）は、薄い包み `loopctl-hook` を呼びます。包みは、このプラグインと同じ版の `loopctl` を探し、`loopctl hook <名前>` に判定させます。プラグインに実行ファイルは入っていないので、別に置きます。

| 入れ方 | すること |
|---|---|
| npm（ふつうはこちら） | `npm install -g improvement-loop` の後に、対象のリポジトリで `loopctl init`。ループをまだ作らないなら `loopctl setup`。どちらも、組み立て済みの `loopctl` を写す |
| ソースから組む | 下の手順。Go の toolchain が要る |

置く場所は、どちらも `${LOOP_BIN_HOME:-${XDG_DATA_HOME:-$HOME/.local/share}/improvement-loop-guards}/<ガードの版>/loopctl` です。版ごとに分かれているので、新しい版を入れても、動いている前の版は壊れません。

実行ファイルが無いと、包みは入れ方を標準エラーに出し、終わり番号1で終わります。フックの失敗として見えますが、道具は止めません。環境変数 `LOOP_HOOK_STRICT=1` があれば、2で終わって道具を断ります。

## ソースから組む

npm を使わないときの手順です。Claude Code の設定が、既定の `~/.claude` にある前提で書きます。

```bash
claude plugin marketplace add sogengineer/improvement-loop-skills
claude plugin install improvement-loop-skills@improvement-loop-skills
sh ~/.claude/plugins/marketplaces/improvement-loop-skills/plugins/improvement-loop-guards/bin/install
mkdir -p ~/.local/bin
ln -sf "$(ls -t ~/.local/share/improvement-loop-guards/*/loopctl | head -1)" ~/.local/bin/loopctl
```

`~/.local/bin` が `PATH` に無ければ、`~/.zshrc`（bash なら `~/.bashrc`）に `export PATH="$HOME/.local/bin:$PATH"` を足して、端末を開き直します。

新しい版にするときは、動いているランナーを止めてから、次の2行を流し、上の3行目から後をもう一度流します。

```bash
claude plugin marketplace update improvement-loop-skills
claude plugin update improvement-loop-skills@improvement-loop-skills
```

Mac のアプリもソースから組むときは、[アプリの README](../../../apps/desktop/README.md#ソースから組む) を見てください。
