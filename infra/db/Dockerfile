# Official PostgreSQL 17 plus PostGIS from the same PGDG repository.
# postgis/postgis publishes no arm64 image, so it would run emulated on Apple silicon.
FROM postgres:17-bookworm
RUN apt-get update \
 && apt-get install -y --no-install-recommends postgresql-17-postgis-3 \
 && rm -rf /var/lib/apt/lists/*
COPY init.sql /docker-entrypoint-initdb.d/10-alter.sql
