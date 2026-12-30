FROM golang:1.25-alpine AS builder
WORKDIR /app

COPY go.work go.work.sum ./
COPY services ./services
COPY pkg/shared ./pkg/shared

WORKDIR /app/services/usersvc
RUN CGO_ENABLED=0 GOOS=linux go build -o /bin/usersvc .

FROM alpine:3.22
WORKDIR /app
COPY --from=builder /bin/usersvc /app/usersvc
EXPOSE 8081
ENTRYPOINT ["/app/usersvc"]
