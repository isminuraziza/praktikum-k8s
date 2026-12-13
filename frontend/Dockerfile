# ---------- Tahap 1: build aplikasi Svelte ----------
FROM node:22-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# ---------- Tahap 2: sajikan file statis dengan nginx ----------
FROM nginx:1.27-alpine
# Alamat Service backend di dalam cluster (bisa diganti lewat env)
ENV BACKEND_URL=http://backend:8080
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
EXPOSE 80
