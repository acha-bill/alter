#!/bin/sh
# A top-level directory is a bucket. Buckets are private unless a policy says otherwise.
set -eu
mkdir -p "/data/${S3_BUCKET:?}"
exec minio server /data --address :9000 --console-address 127.0.0.1:9001
