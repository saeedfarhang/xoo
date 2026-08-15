#!/bin/sh
# Sourced or executed by the official nginx image before nginx starts.

mkdir -p /etc/nginx/tls.d
echo "# keep this directory valid for include *.conf" > /etc/nginx/tls.d/00-keep.conf
rm -f /etc/nginx/tls.d/tls.conf

if [ -f /etc/nginx/certs/fullchain.pem ] && [ -f /etc/nginx/certs/privkey.pem ]; then
  cp /etc/nginx/templates/tls.conf /etc/nginx/tls.d/tls.conf
  echo "nginx: TLS enabled (certs found)"
else
  echo "nginx: HTTP only (add nginx/certs/fullchain.pem and privkey.pem for 443)"
fi
