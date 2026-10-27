# The console's Node server. Build from the repository root:
#   docker build -f apps/web/Dockerfile -t tanvo-web .
ARG NODE=docker.io/library/node:26.11.1-alpine

FROM ${NODE} AS build
RUN npm install -g pnpm@12.11.2
WORKDIR /src
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json apps/web/
COPY libs/design/package.json libs/design/
COPY libs/proto/package.json libs/proto/
COPY libs/ui/package.json libs/ui/
RUN pnpm install --frozen-lockfile --filter @tanvo/web...
COPY libs/design libs/design
COPY libs/proto libs/proto
COPY libs/ui libs/ui
COPY apps/web apps/web
RUN pnpm --filter @tanvo/web build \
 && pnpm --filter @tanvo/web deploy --prod --legacy /out \
 && cp -r apps/web/dist /out/dist

FROM ${NODE}
ENV NODE_ENV=production PORT=3000
WORKDIR /app
COPY --from=build /out .
USER node
EXPOSE 3000
CMD ["node", "server.mjs"]
