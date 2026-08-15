FROM golang:1.26-alpine AS build
WORKDIR /src
RUN echo "https://mirror.arvancloud.ir/alpine/v3.20/main" > /etc/apk/repositories
RUN echo "https://mirror.arvancloud.ir/alpine/v3.20/community" >> /etc/apk/repositories

RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/xoo-api ./cmd/server

FROM alpine:3.20
RUN echo "https://mirror.arvancloud.ir/alpine/v3.20/main" > /etc/apk/repositories
RUN echo "https://mirror.arvancloud.ir/alpine/v3.20/community" >> /etc/apk/repositories

RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /out/xoo-api /app/xoo-api
EXPOSE 8080
ENTRYPOINT ["/app/xoo-api"]
