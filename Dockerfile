FROM alpine:latest AS certs
RUN apk add --no-cache ca-certificates tzdata

FROM scratch
COPY --from=certs /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=certs /usr/share/zoneinfo /usr/share/zoneinfo
COPY helpdesk /usr/local/bin/helpdesk
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/helpdesk"]
