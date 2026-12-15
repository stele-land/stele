FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
RUN CGO_ENABLED=0 go build -o /fixtures .

FROM alpine:3
COPY --from=build /fixtures /usr/bin/fixtures
EXPOSE 8095
ENTRYPOINT ["/usr/bin/fixtures"]
