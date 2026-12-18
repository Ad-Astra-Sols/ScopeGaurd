FROM node:24-alpine AS frontend
WORKDIR /app/ui
COPY ui/package*.json ./
RUN npm ci
COPY ui/ .
RUN npm run build
FROM golang:1.27-alpine AS build
WORKDIR /app
COPY go.* ./
RUN go mod download
COPY cmd cmd
COPY internal internal
COPY --from=frontend /app/cmd/server/dist cmd/server/dist
RUN CGO_ENABLED=0 go build -trimpath -o /scopegaurd ./cmd/server && mkdir /data && chown 65532:65532 /data
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /scopegaurd /
COPY --from=build --chown=65532:65532 /data /data
USER 65532:65532
ENV DATA_DIR=/data LISTEN=0.0.0.0:8791 APP_URL=http://127.0.0.1:8791
EXPOSE 8791
ENTRYPOINT ["/scopegaurd"]
