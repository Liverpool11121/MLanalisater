FROM golang:1.22-alpine AS build
WORKDIR /src

COPY go.mod ./
RUN go mod download || true

COPY . .
RUN go build -o /out/api ./cmd/api && go build -o /out/worker ./cmd/worker

FROM alpine:3.20
RUN apk add --no-cache chromium nss freetype harfbuzz ca-certificates ttf-freefont
WORKDIR /app
COPY --from=build /out/api /app/api
COPY --from=build /out/worker /app/worker
COPY --from=build /src/migrations /app/migrations
EXPOSE 8080
CMD ["./api"]
