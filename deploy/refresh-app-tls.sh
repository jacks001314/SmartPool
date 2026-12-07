#!/usr/bin/env bash
set -Eeuo pipefail

source_pem=/var/lib/syntropy-update/data/acme/app.syntropy-lab.com
target_dir=/opt/syntropy-model-gateway-app/tls
container=syntropy-gateway-app-nginx-1
tmp_dir=$(mktemp -d)

cleanup() {
  rm -rf "$tmp_dir"
}
trap cleanup EXIT

umask 077
awk '/-----BEGIN CERTIFICATE-----/,/-----END CERTIFICATE-----/' "$source_pem" > "$tmp_dir/fullchain.pem"
awk '/-----BEGIN .*PRIVATE KEY-----/,/-----END .*PRIVATE KEY-----/' "$source_pem" > "$tmp_dir/privkey.pem"

cert_pub=$(openssl x509 -in "$tmp_dir/fullchain.pem" -pubkey -noout | sha256sum | awk '{print $1}')
key_pub=$(openssl pkey -in "$tmp_dir/privkey.pem" -pubout | sha256sum | awk '{print $1}')
if [[ -z "$cert_pub" || "$cert_pub" != "$key_pub" ]]; then
  echo 'certificate and private key do not match' >&2
  exit 1
fi
openssl x509 -in "$tmp_dir/fullchain.pem" -noout -checkhost app.syntropy-lab.com >/dev/null

install -d -m 0755 "$target_dir"
install -m 0644 "$tmp_dir/fullchain.pem" "$target_dir/fullchain.pem.new"
install -m 0600 "$tmp_dir/privkey.pem" "$target_dir/privkey.pem.new"
mv "$target_dir/fullchain.pem.new" "$target_dir/fullchain.pem"
mv "$target_dir/privkey.pem.new" "$target_dir/privkey.pem"

if docker ps --format '{{.Names}}' | grep -qx "$container"; then
  docker exec "$container" nginx -t
  docker exec "$container" nginx -s reload
fi
