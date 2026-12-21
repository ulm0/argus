# dbus-daemon (the system bus) and bluetoothd: two services, one image. The kernel attaches the chip (hci_uart over
# serdev), so no btattach.
ARG ALPINE=alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
FROM $ALPINE
RUN apk add --no-cache dbus bluez && mkdir -p /run/dbus /var/lib/bluetooth
