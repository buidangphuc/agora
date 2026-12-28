FROM node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e AS build
WORKDIR /repo
COPY package.json package-lock.json ./
COPY packages/web ./packages/web
COPY contracts/admin-units ./contracts/admin-units
COPY contracts/variant-options ./contracts/variant-options
COPY apps/seller/package.json ./apps/seller/
RUN npm ci --ignore-scripts -w seller
COPY apps/seller ./apps/seller
ENV NEXT_TELEMETRY_DISABLED=1
ARG NEXT_PUBLIC_GATEWAY_URL=""
ENV NEXT_PUBLIC_GATEWAY_URL=${NEXT_PUBLIC_GATEWAY_URL}
ARG NEXT_PUBLIC_MEDIA_BASE_URL=""
ENV NEXT_PUBLIC_MEDIA_BASE_URL=${NEXT_PUBLIC_MEDIA_BASE_URL}
ARG NEXT_PUBLIC_BUYER_APP_URL=""
ENV NEXT_PUBLIC_BUYER_APP_URL=${NEXT_PUBLIC_BUYER_APP_URL}
RUN npm run build -w seller

FROM node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e AS run
WORKDIR /app
ENV NODE_ENV=production PORT=3001 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
COPY --from=build --chown=node:node /repo/apps/seller/.next/standalone ./
COPY --from=build --chown=node:node /repo/apps/seller/.next/static ./apps/seller/.next/static
COPY --from=build --chown=node:node /repo/apps/seller/public ./apps/seller/public
USER node
EXPOSE 3001
CMD ["node", "apps/seller/server.js"]
