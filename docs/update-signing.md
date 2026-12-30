# Signing the card image's updates

A device installs an update only if its manifest (`argus-zero2w-update.json`, a release asset) is signed. Two keys:

| Key | Where its private half is | What it signs |
|---|---|---|
| Root | Offline, with the maintainer. Never in CI, in this repository, or on a machine an agent reads | The release key's certificate, once per release key |
| Release | The GitHub secret `ARGUS_RELEASE_KEY` | Each release's manifest, in `release.yml` |

The root's public half is in every image (`internal/slots/root.pub`), and the certificate is in the repository
(`deploy/zero2w/release-cert.json`). If the root key is lost or leaks, every card has to be flashed again: keep two copies.

## Once: make the keys

On your own computer, in a clone of this repository, in a terminal no agent reads. It needs Go.

```sh
mkdir -p cmd/argus/web/out && touch cmd/argus/web/out/index.html   # only if the web UI was never built here
go build -o ~/argus-sign ./cmd/argus
mkdir -m 700 ~/argus-keys && cd ~/argus-keys
~/argus-sign sign keygen root
~/argus-sign sign keygen release
~/argus-sign sign cert --epoch 1
gh secret set ARGUS_RELEASE_KEY -R ulm0/argus < release.key
```

1. Put `root.key` in your password manager, and a second copy offline.
2. Check the copy: download it and compare it with `cmp`.
3. Delete `root.key` and `release.key` from the computer.
4. Commit the public files: `root.pub` as `internal/slots/root.pub`, and `release-cert.json` as
   `deploy/zero2w/release-cert.json`.

## If the release key leaks

1. `keygen` another release key, and `sign cert` it with the root key and an `--epoch` one higher.
2. Set the secret, commit the new certificate, and publish a release.

A device that installs that release takes nothing signed with the old key again. One that has not installed it yet still
trusts the old key until its certificate expires, so publish soon.

## Every five years

The certificate expires. Certify the same release key again with the same epoch, commit it, and publish a release before
the date in it. After it, devices refuse updates until a release carries a new certificate.
