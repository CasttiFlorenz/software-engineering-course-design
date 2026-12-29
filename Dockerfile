FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY migrations ./migrations
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /db ./cmd/db
RUN CGO_ENABLED=0 go build -trimpath -o /server ./cmd/server

FROM alpine:3.23
COPY --from=build /server /usr/local/bin/server
COPY --from=build /db /usr/local/bin/db
RUN mkdir -p /data/files && chown 65532:65532 /data/files
USER 65532:65532
ENV HTTP_ADDR=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["sh", "-ec", "db migrate && exec server"]
