# smbd and nmbd (services). Argus starts and stops them with LinuxKit's service tool; smb.conf and Samba's state are
# on the data partition. The argus user (uid 1000) is the share's owner and Samba user, as in Argus's image.
ARG ALPINE=alpine:3.24.4@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf
FROM $ALPINE
RUN apk add --no-cache samba-server && adduser -D -H -u 1000 -s /sbin/nologin argus
