# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build

ARG TARGETOS
ARG TARGETARCH
ARG GOPROXY=https://proxy.golang.org,direct

ENV GOPROXY=${GOPROXY}

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH:-amd64} \
    go build -trimpath -buildvcs=false -ldflags="-s -w" \
    -o /out/douyin-spark ./cmd/douyin-spark

FROM alpine:3.22

RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 65532 app \
    && adduser -S -D -H -u 65532 -G app app \
    && install -d -o 65532 -g 65532 -m 0750 /etc/douyin /var/lib/douyin

COPY --from=build /out/douyin-spark /usr/local/bin/douyin-spark

ENV TZ=Asia/Shanghai
USER 65532:65532
WORKDIR /var/lib/douyin

ENTRYPOINT ["/usr/local/bin/douyin-spark"]
CMD ["-config", "/etc/douyin/config.yaml"]
