# The Wi-Fi and Bluetooth firmware and the signed regulatory database: an init layer, so it lands in the root's /lib/firmware.
# Built with deploy/zero2w as the context (scripts/fetch.sh puts the firmware in dl/fw).
ARG ALPINE=alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
FROM $ALPINE AS regdb
RUN apk add --no-cache wireless-regdb
FROM scratch
COPY dl/fw/lib/ /lib/
COPY --from=regdb /lib/firmware/regulatory.db /lib/firmware/regulatory.db.p7s /lib/firmware/
