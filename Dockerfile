FROM golang:1.26.6-alpine AS builder

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=unknown

RUN CGO_ENABLED=0 go build \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /tinkit ./cmd/tinkit

FROM alpine:3.19

RUN apk add --no-cache ca-certificates git

COPY --from=builder /tinkit /usr/local/bin/tinkit

WORKDIR /repo

ENTRYPOINT ["tinkit"]
CMD ["--help"]
