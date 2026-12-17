FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o /smart-exporter .

FROM alpine:3.23
RUN apk add --no-cache smartmontools
COPY --from=build /smart-exporter /usr/local/bin/smart-exporter
EXPOSE 9633
ENTRYPOINT ["/usr/local/bin/smart-exporter"]
