FROM golang:1.27 AS deps
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

# Used by `make test`: the tests run in a container of this stage. The large
# dependencies are compiled in their own layer, so only the first run pays for
# them; vet uses -race to share that build cache with the tests.
FROM deps AS test
RUN go build -race github.com/anthropics/anthropic-sdk-go/v2 github.com/jackc/pgx/v5/pgxpool github.com/prometheus/client_golang/prometheus/promhttp
COPY . .
CMD ["sh", "-c", "test -z \"$(gofmt -l . | tee /dev/stderr)\" && go vet -race ./... && go test -race ./..."]

FROM deps AS build
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/...

FROM alpine:3.22
COPY --from=build /out/ /usr/local/bin/
USER nobody
CMD ["api"]
