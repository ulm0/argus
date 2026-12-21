# The onboot step that mounts the data and boot partitions (data.sh).
ARG ALPINE=alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
FROM $ALPINE
RUN apk add --no-cache sfdisk partx e2fsprogs e2fsprogs-extra
COPY data.sh /usr/local/bin/
