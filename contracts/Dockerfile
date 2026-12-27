# Generates the code of both sides from openapi.yaml. The context is the repository.
#   make contracts        writes the generated files
#   make test-contracts   fails if the committed ones are out of date
FROM golang:1.27 AS go
RUN go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0
WORKDIR /src
COPY contracts/openapi.yaml contracts/go.yaml ./
RUN oapi-codegen -config go.yaml openapi.yaml && gofmt -w contract.gen.go

FROM node:24-alpine AS ts
RUN npm install --global --no-audit --no-fund openapi-typescript@7.13.0 typescript@5.9
WORKDIR /src
COPY contracts/openapi.yaml ./
RUN openapi-typescript openapi.yaml --output contract.gen.ts

FROM scratch AS out
COPY --from=go /src/contract.gen.go /backend/internal/contract/
COPY --from=ts /src/contract.gen.ts /web/src/

FROM alpine:3.22 AS check
COPY --from=out / /want
COPY backend/internal/contract/contract.gen.go /have/backend/internal/contract/
COPY web/src/contract.gen.ts /have/web/src/
RUN diff -r /want /have || { echo "The generated code does not match contracts/openapi.yaml. Run: make contracts" >&2; exit 1; }
