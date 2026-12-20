FROM node:24-bookworm-slim AS frontend
WORKDIR /build/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM golang:1.27.1-bookworm AS backend
WORKDIR /build/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/cmd ./cmd
COPY backend/internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /out/eat-together ./cmd/server

FROM debian:bookworm-slim
RUN groupadd --gid 10001 app && useradd --uid 10001 --gid app --no-create-home app \
    && mkdir -p /app/backend/data /app/frontend/dist \
    && chown -R app:app /app
COPY --from=backend /out/eat-together /app/backend/eat-together
COPY --from=frontend /build/frontend/dist/ /app/frontend/dist/
WORKDIR /app/backend
USER app
ENV PORT=8080
EXPOSE 8080
CMD ["./eat-together"]
