FROM node:22-slim AS build
WORKDIR /repo
COPY package.json package-lock.json ./
COPY fe-platform ./fe-platform
COPY team-frontend-seller/package.json ./team-frontend-seller/
RUN npm ci --ignore-scripts -w team-frontend-seller
COPY team-frontend-seller ./team-frontend-seller
ENV NEXT_TELEMETRY_DISABLED=1
ARG NEXT_PUBLIC_APP_ENV=""
ENV NEXT_PUBLIC_APP_ENV=${NEXT_PUBLIC_APP_ENV}
ARG NEXT_PUBLIC_GATEWAY_URL=""
ENV NEXT_PUBLIC_GATEWAY_URL=${NEXT_PUBLIC_GATEWAY_URL}
ARG NEXT_PUBLIC_MEDIA_BASE_URL=""
ENV NEXT_PUBLIC_MEDIA_BASE_URL=${NEXT_PUBLIC_MEDIA_BASE_URL}
ARG NEXT_PUBLIC_BUYER_APP_URL=""
ENV NEXT_PUBLIC_BUYER_APP_URL=${NEXT_PUBLIC_BUYER_APP_URL}
RUN npm run build -w team-frontend-seller

FROM node:22-slim AS run
WORKDIR /app
ENV NODE_ENV=production PORT=3001 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
COPY --from=build --chown=node:node /repo/team-frontend-seller/.next/standalone ./
COPY --from=build --chown=node:node /repo/team-frontend-seller/.next/static ./team-frontend-seller/.next/static
COPY --from=build --chown=node:node /repo/team-frontend-seller/public ./team-frontend-seller/public
USER node
EXPOSE 3001
CMD ["node", "team-frontend-seller/server.js"]
