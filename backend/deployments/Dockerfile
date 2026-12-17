FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY cmd ./cmd
COPY strategy-engine ./strategy-engine
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/alphaforge ./cmd/server

FROM alpine:3.21
RUN adduser -D -H app && apk add --no-cache ca-certificates tzdata
USER app
WORKDIR /app
COPY --from=build /out/alphaforge /app/alphaforge
EXPOSE 8080
ENTRYPOINT ["/app/alphaforge"]
