# Stage 1: build
FROM golang:1.26-alpine AS builder

WORKDIR /app
COPY go.mod ./
RUN go mod download
COPY *.go ./
RUN go build -o t-minus .

# Stage 2: run
FROM alpine:latest
WORKDIR /app
COPY --from=builder /app/t-minus .
RUN apk add --no-cache tzdata
ENV TZ America/New_York

EXPOSE 8080
CMD ["./t-minus"]
