FROM golang:1.26.5-bookworm

WORKDIR /gruent
COPY . .
RUN go install github.com/air-verse/air@latest
CMD ["air", "-c", "/gruent/services/e2e/.air.toml"]
