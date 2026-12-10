FROM node:24-bookworm-slim AS frontend
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci
COPY resources ./resources
COPY public ./public
COPY tsconfig.json vite.config.ts ./
RUN npm run build

FROM golang:1.27-bookworm AS builder
WORKDIR /src
COPY . .
COPY --from=frontend /src/public/build ./public/build
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -o /out/chichi .

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates poppler-utils && rm -rf /var/lib/apt/lists/* && mkdir /data && chown 10001:10001 /data
COPY --from=builder /out/chichi /usr/local/bin/chichi
USER 10001:10001
WORKDIR /data
ENV APP_BASE_PATH=/data SERVER_HOST=0.0.0.0 SERVER_PORT=8081 APP_ENV=production APP_DEBUG=false DATABASE_URL=sqlite:storage/chichi-go.sqlite CACHE_STORE=database SESSION_DRIVER=database QUEUE_CONNECTION=database DB_QUEUE=chatbot CHICHI_GO_LIVE=false
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/chichi"]
CMD ["start"]
