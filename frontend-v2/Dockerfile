FROM node:22-alpine AS build

# Change this value to invalidate Docker layer cache when UI sources change.
ARG UI_BUILD_ID=phase2-config-editor-files-20260722
RUN echo "UI build: ${UI_BUILD_ID}"

WORKDIR /app

COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund

COPY . .
RUN npm run build && chmod -R a+rX dist

FROM nginx:1.27-alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html

EXPOSE 80
