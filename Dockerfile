FROM --platform=${BUILDOS}/${BUILDARCH} golang:1-alpine AS src
ARG TARGETARCH
ARG TARGETOS

WORKDIR /build
COPY go.* .
COPY main.go .
COPY solver ./solver
COPY static ./static

FROM src AS test

RUN go test ./...

FROM src AS builder

RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags="-s -w" -o numerology-${TARGETOS}-${TARGETARCH}

FROM scratch
ARG TARGETARCH
ARG TARGETOS

COPY --from=builder /build/numerology-${TARGETOS}-${TARGETARCH} /app/numerology

USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/app/numerology"]
