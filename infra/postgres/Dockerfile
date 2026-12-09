# Postgres 18 + pgvector + PostGIS。postgis/postgis 沒有 arm64 映像檔，所以以 pgvector 為基底再裝 PostGIS。
FROM pgvector/pgvector:1.0.0-pg18-trixie

RUN apt-get update \
 && apt-get install -y --no-install-recommends postgresql-18-postgis-3 \
 && rm -rf /var/lib/apt/lists/*
