# syntax=docker/dockerfile:1

FROM node:26-alpine AS build
WORKDIR /app
RUN npm install --global pnpm@12.30.1
COPY package.json pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY . .
RUN pnpm run build

# The built files on nginx, running as a non-root user (101) on port 8080.
FROM nginxinc/nginx-unprivileged:1.29-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY index.html /usr/share/nginx/html/
COPY --from=build /app/dist /usr/share/nginx/html/dist
EXPOSE 8080
