# Example Dockerfile for gjfy. Build from the repository root:
#
#     docker build -f docker/Dockerfile -t gjfy .

FROM golang:1.27-alpine AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# CGO_ENABLED=0 gives a static binary that runs on alpine's musl libc
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X github.com/sstark/gjfy/cmd.Version=$VERSION" \
    -o /gjfy .

FROM alpine:3.25
RUN adduser -S -D -H gjfy \
    && mkdir -p /etc/gjfy /run/gjfy \
    && chown gjfy /run/gjfy
COPY --from=build /gjfy /usr/local/bin/gjfy
USER gjfy
EXPOSE 9154
ENTRYPOINT ["gjfy"]
CMD ["server", "--admin-socket", "/run/gjfy/admin.sock"]
