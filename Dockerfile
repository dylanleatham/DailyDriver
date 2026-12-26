# syntax=docker/dockerfile:1

FROM node:26-alpine AS web
WORKDIR /web
RUN npm install --global pnpm@12.30.1
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM golang:1.27 AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/server ./cmd/server
# An empty photo directory owned by the non-root user, so a new named volume
# mounted there is writable by 65532.
RUN mkdir -p /out/data/photos && chown -R 65532:65532 /out/data

# A static binary on a distroless base: no shell, no package manager, and a
# non-root user (65532).
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=go /out/server /server
COPY --from=web /web/dist /web
COPY --from=go --chown=65532:65532 /out/data /data
ENV WEB_DIR=/web PHOTO_DIR=/data/photos
EXPOSE 8080
ENTRYPOINT ["/server"]
