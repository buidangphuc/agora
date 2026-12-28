# Next.js 14 (output: standalone) — runs as a pod behind the ALB/ingress (SSR).
FROM node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e AS build
WORKDIR /repo
COPY package.json package-lock.json ./
COPY packages/web ./packages/web
COPY contracts/admin-units ./contracts/admin-units
COPY contracts/variant-options ./contracts/variant-options
COPY apps/buyer/package.json ./apps/buyer/
RUN npm ci --ignore-scripts -w buyer
COPY apps/buyer ./apps/buyer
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
RUN npm run build -w buyer

FROM node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e AS run
WORKDIR /app
ENV NODE_ENV=production PORT=3000 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
COPY --from=build --chown=node:node /repo/apps/buyer/.next/standalone ./
COPY --from=build --chown=node:node /repo/apps/buyer/.next/static ./apps/buyer/.next/static
COPY --from=build --chown=node:node /repo/apps/buyer/public ./apps/buyer/public
USER node
EXPOSE 3000
CMD ["node", "apps/buyer/server.js"]
