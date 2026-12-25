FROM golang:1.27 AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

# Used by `make test`: the tests run in a container of this stage.
FROM source AS test
CMD ["sh", "-c", "test -z \"$(gofmt -l . | tee /dev/stderr)\" && go vet ./... && go test -race ./..."]

FROM source AS build
RUN CGO_ENABLED=0 go build -trimpath -o /out/ ./cmd/...

FROM alpine:3.22
COPY --from=build /out/ /usr/local/bin/
USER nobody
CMD ["api"]
