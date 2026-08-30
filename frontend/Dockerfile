FROM node:20-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
# VITE_* values are compiled into the static bundle by Vite.
# By default the frontend uses window.location.origin at runtime; VITE_HOST_IP
# or VITE_PUBLIC_ORIGIN keeps invite QR links usable when opened via localhost.
ARG VITE_API_BASE
ARG VITE_HOST_IP
ARG VITE_API_PORT
ARG VITE_PUBLIC_ORIGIN
ENV VITE_API_BASE=$VITE_API_BASE
ENV VITE_HOST_IP=$VITE_HOST_IP
ENV VITE_API_PORT=$VITE_API_PORT
ENV VITE_PUBLIC_ORIGIN=$VITE_PUBLIC_ORIGIN
RUN npm run build

FROM nginx:1.27-alpine
COPY --from=build /app/dist /usr/share/nginx/html
COPY nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 80
