# 新設: TLC を回す JRE。画面用の board/Dockerfile（node・配る画面を組む）とは主体も中身も違うので流用しない（決定 M2）
FROM eclipse-temurin:21.0.13.1_2-jre@sha256:29a28010cbba870b62ada5c495c258393aef8476c9ba886059de4901024bbd6b
ADD --chmod=0644 --checksum=sha256:936a262061c914694dfd669a543be24573c45d5aa0ff20a8b96b23d01e050e88 https://github.com/tlaplus/tlaplus/releases/download/v1.7.4/tla2tools.jar /opt/tla2tools.jar
WORKDIR /opt
