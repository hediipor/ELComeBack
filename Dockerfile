# One image: the Go backend, which also serves the built barber app.
FROM node:22-alpine AS app
WORKDIR /src
COPY barber-app/package.json barber-app/package-lock.json ./
RUN npm ci
COPY barber-app/ ./
RUN npm run build

FROM golang:1.26-alpine AS backend
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /raj3a .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=backend /raj3a /raj3a
COPY --from=app /src/dist /app
ENV BARBER_APP_DIR=/app
ENTRYPOINT ["/raj3a"]
