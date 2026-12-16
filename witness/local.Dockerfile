FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /localnet ./cmd/localnet

FROM alpine:3
COPY --from=build /localnet /usr/bin/localnet
RUN mkdir /data && chown nobody /data
USER nobody
ENTRYPOINT ["/usr/bin/localnet"]
