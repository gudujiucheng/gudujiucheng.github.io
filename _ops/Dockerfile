FROM scratch
WORKDIR /app
COPY --chown=65532:65532 hl-server /app/hl-server
COPY --chown=65532:65532 site /app/site
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/hl-server"]
