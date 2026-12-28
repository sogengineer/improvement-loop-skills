# 画面（dist）を使う人の端末の Docker で組み立てる。出来た dist だけをファイルとして取り出す
# （docker build --output type=local,dest=<dist> <このフォルダ>）。イメージは残さない。
# 1段目は組み立て専用で、最後の段は scratch に dist だけを置く。

FROM node:22-alpine AS build
WORKDIR /board
RUN corepack enable
# 入れる物は lockfile のとおり。この層は package.json・lockfile が変わらない限り再利用される
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN corepack pnpm install --frozen-lockfile
# 組み立てに効く物だけ（.dockerignore の許す一覧と同じ。核の loopctl board が同じ一覧のハッシュで古さを見る）
COPY index.html tsconfig.json vite.config.ts ./
COPY src ./src
COPY scripts/emit-licenses.ts ./scripts/emit-licenses.ts
RUN corepack pnpm run build

FROM scratch
COPY --from=build /board/dist /
