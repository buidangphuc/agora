FROM node:22-slim AS build
WORKDIR /repo
COPY package.json package-lock.json ./
COPY fe-platform ./fe-platform
COPY team-frontend-admin/package.json ./team-frontend-admin/
RUN npm ci --ignore-scripts -w team-frontend-admin
COPY team-frontend-admin ./team-frontend-admin
ENV NEXT_TELEMETRY_DISABLED=1
ARG NEXT_PUBLIC_APP_ENV=""
ENV NEXT_PUBLIC_APP_ENV=${NEXT_PUBLIC_APP_ENV}
ARG NEXT_PUBLIC_GATEWAY_URL=""
ENV NEXT_PUBLIC_GATEWAY_URL=${NEXT_PUBLIC_GATEWAY_URL}
RUN npm run build -w team-frontend-admin

FROM node:22-slim AS run
WORKDIR /app
ENV NODE_ENV=production PORT=3002 HOSTNAME=0.0.0.0 NEXT_TELEMETRY_DISABLED=1
COPY --from=build --chown=node:node /repo/team-frontend-admin/.next/standalone ./
COPY --from=build --chown=node:node /repo/team-frontend-admin/.next/static ./team-frontend-admin/.next/static
COPY --from=build --chown=node:node /repo/team-frontend-admin/public ./team-frontend-admin/public
USER node
EXPOSE 3002
CMD ["node", "team-frontend-admin/server.js"]
