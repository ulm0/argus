# The Wi-Fi and Bluetooth firmware and the signed regulatory database: an init layer, so it lands in the root's /lib/firmware.
# Built with deploy/zero2w as the context (scripts/fetch.sh puts the firmware in dl/fw).
ARG ALPINE=alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
FROM $ALPINE AS regdb
RUN apk add --no-cache wireless-regdb
FROM scratch
COPY dl/fw/lib/ /lib/
COPY --from=regdb /lib/firmware/regulatory.db /lib/firmware/regulatory.db.p7s /lib/firmware/
