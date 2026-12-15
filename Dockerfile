FROM golang:1.26-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
ARG GIT_COMMIT=dev
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X github.com/Mujadid2001/wa-deal-pulse/internal/httpx.Version=${GIT_COMMIT}" \
    -o /app ./cmd/app

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /app /app
USER nonroot:nonroot
EXPOSE 8080
ENV PORT=8080
ENTRYPOINT ["/app", "serve"]
