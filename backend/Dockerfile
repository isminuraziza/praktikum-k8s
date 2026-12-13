# ---------- Tahap 1: build ----------
FROM golang:1.24-alpine AS build
WORKDIR /src

# VERSION menentukan label versi yang tampil di aplikasi (v1 / v2)
ARG VERSION=v1

COPY go.mod ./
COPY main.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/backend .

# ---------- Tahap 2: image akhir yang sangat kecil ----------
FROM scratch
COPY --from=build /out/backend /backend
ENV TZ=Asia/Jakarta
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/backend"]
