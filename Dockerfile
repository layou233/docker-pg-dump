FROM golang:alpine AS builder
WORKDIR /src
COPY go.mod go.sum main.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w -buildid=" -o /out/pg-dump-server .

FROM postgres:18
COPY --from=builder /out/pg-dump-server /usr/local/bin/pg-dump-server
COPY entrypoint.sh /usr/local/bin/pg-dump-entrypoint.sh
RUN chmod +x /usr/local/bin/pg-dump-entrypoint.sh /usr/local/bin/pg-dump-server
EXPOSE 5432 8080
ENTRYPOINT ["/usr/local/bin/pg-dump-entrypoint.sh"]
CMD ["postgres"]
