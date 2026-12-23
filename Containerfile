# syntax=docker/dockerfile:1
ARG NODE_IMAGE=registry.access.redhat.com/ubi9/nodejs-24@sha256:0067c15398ece743e462637c8581b1b31027a7a2d3112e610ad700bde3b03f1b
ARG NGINX_IMAGE=registry.access.redhat.com/ubi9/nginx-126@sha256:a9948e4d1f7a5cd6e70e30e6c3a9746c6b5521eec93c41f1312fb083d3f7a677

FROM ${NODE_IMAGE} AS build
USER 0
WORKDIR /app
COPY --chown=1001:0 package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY --chown=1001:0 . .
RUN npm run build && npm cache clean --force

FROM ${NGINX_IMAGE}
USER 0
LABEL name="software-factory" \
      com.redhat.component="software-factory-ui" \
      version="0.1.0" \
      summary="Software Factory UI" \
      description="PatternFly 6 UI for Open Factory Spec factories with Pipeline DAG visualization." \
      vendor="Red Hat"
COPY --from=build --chown=1001:0 /app/dist /usr/share/nginx/html
RUN mkdir -p /etc/nginx/ca && chmod -R a+rX /usr/share/nginx/html
USER 1001
EXPOSE 8080
# nginx config is provided via ConfigMap in deploy/base/configmap-nginx.yaml
CMD ["nginx", "-g", "daemon off;"]
