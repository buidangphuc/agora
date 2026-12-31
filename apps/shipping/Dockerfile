FROM node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e AS build
WORKDIR /repo
COPY package.json package-lock.json ./
COPY packages/web ./packages/web
COPY contracts/admin-units ./contracts/admin-units
COPY apps/shipping/package.json ./apps/shipping/
RUN npm ci --ignore-scripts -w shipping
COPY apps/shipping ./apps/shipping
ENV NEXT_TELEMETRY_DISABLED=1
ARG NEXT_PUBLIC_GATEWAY_URL=""
ENV NEXT_PUBLIC_GATEWAY_URL=${NEXT_PUBLIC_GATEWAY_URL}
RUN npm run build -w shipping

FROM node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e AS run
WORKDIR /app
ENV NODE_ENV=production PORT=3004 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
COPY --from=build --chown=node:node /repo/apps/shipping/.next/standalone ./
COPY --from=build --chown=node:node /repo/apps/shipping/.next/static ./apps/shipping/.next/static
COPY --from=build --chown=node:node /repo/apps/shipping/public ./apps/shipping/public
USER node
EXPOSE 3004
CMD ["node", "apps/shipping/server.js"]
