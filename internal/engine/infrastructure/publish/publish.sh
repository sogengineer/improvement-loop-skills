#!/usr/bin/env bash
# publish-command を書かないときに、エンジンが PR を出すスクリプト。
# push できる先を feature/ のブランチに絞り、PR を必ず draft・reviewer なしで作る。
#
# 引数: <worktree> <base> <題名> <本文のファイル>
# 終了コード: 0=出した／3=前提が成り立たず拒否／ほか=失敗
# 環境変数 PUBLISH_EXISTING_ONLY が空でなければ、開いている PR の更新だけをする。
# 環境変数 PUBLISH_LANGUAGE が en なら、断りの文を英語で出す。
set -euo pipefail

worktree=$1 base=$2 title=$3 body=$4

# 引数: <日本語の文> <英語の文>
refuse() {
	local text=$1
	[ "${PUBLISH_LANGUAGE:-}" != en ] || text=$2
	printf '%s\n' "$text" >&2
	exit 3
}

cd "$worktree"

branch=$(git branch --show-current)
case $branch in
feature/*) ;;
*) refuse "feature/ で始まるブランチでないので、push しない: ${branch:-（ブランチの外）}" \
	"Not pushing: the branch does not start with feature/: ${branch:-(not on a branch)}" ;;
esac

head=$(git rev-parse "refs/heads/$branch")

# WHY: 使う人の設定で新しいファイルを隠していると、コミットし忘れたまま PR になる
dirty=$(git status --porcelain --untracked-files=normal)
[ -z "$dirty" ] || refuse "コミットしていない変更があるので、push しない:
$dirty" "Not pushing: there are uncommitted changes:
$dirty"

# WHY: ほかのレーンの取り込みと重なると、同じ参照を進め合って負けた側の fetch が落ちる
git fetch --quiet --no-tags origin || git fetch --quiet --no-tags origin
ahead=$(git rev-list --count "origin/$base..$head")
[ "$ahead" -gt 0 ] || refuse "origin/${base} より進んだコミットが無いので、PR にする物が無い" \
	"No commits ahead of origin/${base}, so there is nothing to open a PR for"

# WHY: 聞けないのを「PR が無い」と読むと、人が draft を外した PR の中身を差し替える
pull=$(gh pr list --head "$branch" --state open --json url,isDraft,baseRefName \
	-q '.[0] // empty | "\(.url)\t\(.isDraft)\t\(.baseRefName)"')

if [ -n "$pull" ]; then
	IFS=$'\t' read -r url draft onto <<<"$pull"
	[ "$onto" = "$base" ] || refuse "PR の取り込み先を人が ${onto} に替えたので、push しない（設定は ${base}）: ${url}" \
		"Not pushing: someone changed the PR base to ${onto} (the setting is ${base}): ${url}"
	if [ "$draft" != true ]; then
		# WHY: 取り込みのほかも通すと、人が見始めた PR の中身が替わる
		added=$(git rev-list --no-merges "origin/$branch..$head" "^origin/$base")
		[ -z "$added" ] || refuse "人が draft を外した PR なので、${base} の取り込みのほかは push しない: ${url}" \
			"Someone marked the PR ready for review, so only merges of ${base} are pushed: ${url}"
	fi
elif [ -n "${PUBLISH_EXISTING_ONLY:-}" ]; then
	refuse "開いている PR がもう無い（人がマージしたか閉じた）" \
		"The open PR is gone (someone merged or closed it)"
fi

# WHY: HEAD を送ると、確かめている間に替わったブランチの中身が、この PR に入る
git push --quiet --no-follow-tags origin "$head:refs/heads/$branch"
if [ -z "$pull" ]; then
	gh pr create --draft --base "$base" --head "$branch" --title "$title" --body-file "$body"
fi
