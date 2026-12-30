# syntax=docker/dockerfile:1
# The Go demos' server: one static binary, no shell, not root. Built from the root of the
# repository, because demos/go.mod replaces ../go/brainkit by path:
#   docker build -f demos/go.Dockerfile --build-arg GO_DIR=demos --build-arg MAIN=./cmd/brains-go .
FROM docker.io/library/golang:1.26-bookworm AS build
ARG GO_DIR=demos
ARG MAIN=./cmd/brains-go
WORKDIR /src
COPY . .
WORKDIR /src/${GO_DIR}
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /brains "${MAIN}"

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /brains /brains
# Last, so a new commit does not rebuild anything above. brains-deploy refuses an
# image without it.
ARG GIT_SHA
ENV VOQALIZE_GIT_SHA=${GIT_SHA}
EXPOSE 8080
ENTRYPOINT ["/brains"]
