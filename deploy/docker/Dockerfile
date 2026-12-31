FROM --platform=$BUILDPLATFORM golang:1.26.12-trixie@sha256:b2c8c53becd3d01a624909c470eb30447fd04bbdd6785b24dfc6ec9842f73045 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY backend backend
COPY packages/contracts packages/contracts
COPY packages/engine packages/engine
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$VERSION" -o /out/ark-server ./backend/cmd/ark-server
RUN mkdir -m 0700 /out/data

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
LABEL org.opencontainers.image.licenses="LicenseRef-LOSL-1.0"
COPY LICENSE /usr/share/doc/ark/LICENSE
COPY --from=build --chown=65532:65532 /out/data /var/lib/ark
COPY --from=build /out/ark-server /usr/local/bin/ark-server
ENV ARK_DATA_DIR=/var/lib/ark
ENV ARK_HTTP_ADDR=:8080
USER 65532:65532
VOLUME /var/lib/ark
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 CMD ["/usr/local/bin/ark-server", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/ark-server"]
CMD ["serve"]
