FROM golang:1.26.5-bookworm AS builder

WORKDIR /gruent
COPY . .
RUN CGO_ENABLED=0 go build -buildvcs=false -ldflags="-s -w" -o /out/e2e ./services/e2e

FROM debian:stable-slim
ARG GIT_BRANCH
ARG GIT_COMMIT
ARG GIT_DIRTY
ARG BUILD_CREATOR
LABEL branch=${GIT_BRANCH} \
    commit=${GIT_COMMIT} \
    dirty=${GIT_DIRTY} \
    build-creator=${BUILD_CREATOR}

RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid=1000 gruent \
    && useradd --system --gid=gruent --uid=1000 --create-home --shell=/sbin/nologin gruent
COPY --from=builder /out/e2e /e2e
USER gruent
EXPOSE 9004
ENTRYPOINT ["/e2e"]
