# Next.js 14 (output: standalone) — runs as a pod behind the ALB/ingress (SSR).
FROM node:22-slim AS build
WORKDIR /repo
COPY package.json package-lock.json ./
COPY fe-platform ./fe-platform
COPY team-frontend/package.json ./team-frontend/
RUN npm ci --ignore-scripts -w team-frontend
COPY team-frontend ./team-frontend
ENV NEXT_TELEMETRY_DISABLED=1
# NEXT_PUBLIC_* values are inlined at build time. Empty (the default) keeps GTM disabled; the
# e2e stack sets a placeholder id so AnalyticsProvider initialises window.dataLayer.
ARG NEXT_PUBLIC_GTM_ID=""
ENV NEXT_PUBLIC_GTM_ID=${NEXT_PUBLIC_GTM_ID}
ARG NEXT_PUBLIC_APP_ENV=""
ENV NEXT_PUBLIC_APP_ENV=${NEXT_PUBLIC_APP_ENV}
ARG NEXT_PUBLIC_GATEWAY_URL=""
ENV NEXT_PUBLIC_GATEWAY_URL=${NEXT_PUBLIC_GATEWAY_URL}
ARG NEXT_PUBLIC_MEDIA_BASE_URL=""
ENV NEXT_PUBLIC_MEDIA_BASE_URL=${NEXT_PUBLIC_MEDIA_BASE_URL}
ARG NEXT_PUBLIC_SELLER_APP_URL=""
ENV NEXT_PUBLIC_SELLER_APP_URL=${NEXT_PUBLIC_SELLER_APP_URL}
ARG NEXT_PUBLIC_SITE_URL=""
ENV NEXT_PUBLIC_SITE_URL=${NEXT_PUBLIC_SITE_URL}
ARG NEXT_PUBLIC_LEGAL_TERMS_VERSION=2026-11
ENV NEXT_PUBLIC_LEGAL_TERMS_VERSION=${NEXT_PUBLIC_LEGAL_TERMS_VERSION}
ARG NEXT_PUBLIC_PRIVACY_POLICY_VERSION=2026-11
ENV NEXT_PUBLIC_PRIVACY_POLICY_VERSION=${NEXT_PUBLIC_PRIVACY_POLICY_VERSION}
RUN npm run build -w team-frontend

FROM node:22-slim AS run
WORKDIR /app
ENV NODE_ENV=production PORT=3000 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
COPY --from=build --chown=node:node /repo/team-frontend/.next/standalone ./
COPY --from=build --chown=node:node /repo/team-frontend/.next/static ./team-frontend/.next/static
COPY --from=build --chown=node:node /repo/team-frontend/public ./team-frontend/public
USER node
EXPOSE 3000
CMD ["node", "team-frontend/server.js"]
