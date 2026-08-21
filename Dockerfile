FROM golang:1.26 AS builder
ENV GOTOOLCHAIN=local
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /pathway ./cmd/pathway
RUN CGO_ENABLED=0 go build -o /pathwayctl ./cmd/pathwayctl

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
ENV PATHWAY_STORAGE_DATA_DIR=/tmp/pathway-data
COPY --from=builder /pathway /app/pathway
COPY --from=builder /pathwayctl /app/pathwayctl
EXPOSE 49660
ENTRYPOINT ["/app/pathway"]
