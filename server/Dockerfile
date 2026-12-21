ARG GO_IMAGE=golang:1.26-alpine
ARG PYTHON_IMAGE=python:3.12-slim
FROM ${GO_IMAGE} AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/server ./cmd/server \
    && CGO_ENABLED=0 go build -trimpath -o /out/account ./cmd/account \
    && CGO_ENABLED=0 go build -trimpath -o /out/worker ./cmd/worker

FROM ${PYTHON_IMAGE}

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates ffmpeg \
    && rm -rf /var/lib/apt/lists/* \
    && pip install --no-cache-dir edge-tts
WORKDIR /app
COPY --from=build /out/server /usr/local/bin/forklane-server
COPY --from=build /out/account /usr/local/bin/forklane-account
COPY --from=build /out/worker /usr/local/bin/forklane-worker
USER 10001:10001
