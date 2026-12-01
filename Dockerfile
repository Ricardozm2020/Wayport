FROM node:22-alpine AS web
WORKDIR /web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN mkdir -p ../internal/webui && pnpm build

FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /internal/webui/dist ./internal/webui/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -ldflags "-s -w -X main.version=${VERSION}" -o /wayport ./cmd/wayport

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /wayport /wayport
EXPOSE 8080
ENTRYPOINT ["/wayport"]
CMD ["-config", "/etc/wayport/wayport.yaml"]
