FROM node:22-slim AS build
WORKDIR /repo
COPY package.json package-lock.json ./
COPY packages/web ./packages/web
COPY contracts/variant-options ./contracts/variant-options
COPY apps/seller/package.json ./apps/seller/
RUN npm ci --ignore-scripts -w seller
COPY apps/seller ./apps/seller
ENV NEXT_TELEMETRY_DISABLED=1
ARG NEXT_PUBLIC_APP_ENV=""
ENV NEXT_PUBLIC_APP_ENV=${NEXT_PUBLIC_APP_ENV}
ARG NEXT_PUBLIC_GATEWAY_URL=""
ENV NEXT_PUBLIC_GATEWAY_URL=${NEXT_PUBLIC_GATEWAY_URL}
ARG NEXT_PUBLIC_MEDIA_BASE_URL=""
ENV NEXT_PUBLIC_MEDIA_BASE_URL=${NEXT_PUBLIC_MEDIA_BASE_URL}
ARG NEXT_PUBLIC_BUYER_APP_URL=""
ENV NEXT_PUBLIC_BUYER_APP_URL=${NEXT_PUBLIC_BUYER_APP_URL}
RUN npm run build -w seller

FROM node:22-slim AS run
WORKDIR /app
ENV NODE_ENV=production PORT=3001 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
COPY --from=build --chown=node:node /repo/apps/seller/.next/standalone ./
COPY --from=build --chown=node:node /repo/apps/seller/.next/static ./apps/seller/.next/static
COPY --from=build --chown=node:node /repo/apps/seller/public ./apps/seller/public
USER node
EXPOSE 3001
CMD ["node", "apps/seller/server.js"]
