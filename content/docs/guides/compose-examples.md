---
title: MariaDB and Loki with Compose
weight: 47
---

Compose files for services that a Sphere application often runs beside. They are examples for a single server: copy the file into a directory of its own there, set the variables in `.env`, and run `docker compose up -d`.

Both publish their ports on `127.0.0.1` only. Docker writes its own firewall rules, so a port published on all addresses is open to the network even when `ufw` blocks it. An application that runs under systemd, or in a container with `network_mode: host` as in the `compose-*` deploy modes of the templates, reaches them at `127.0.0.1`.

## MariaDB

`docker-compose.yaml`:

```yaml
services:
  mariadb:
    image: mariadb:11.8
    restart: always
    environment:
      MARIADB_DATABASE: sphere
      MARIADB_USER: api
      MARIADB_PASSWORD: "${MARIADB_PASSWORD:?set it in .env}"
      MARIADB_RANDOM_ROOT_PASSWORD: "yes"
    command:
      - --character-set-server=utf8mb4
      - --collation-server=utf8mb4_unicode_ci
    ports:
      - "127.0.0.1:3306:3306"
    volumes:
      - data:/var/lib/mysql
    healthcheck:
      test: ["CMD", "healthcheck.sh", "--connect", "--innodb_initialized"]
      interval: 5s
      timeout: 5s
      retries: 5
      start_period: 30s
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"

volumes:
  data:
```

`.env`:

```shell
MARIADB_PASSWORD=change-me
```

MariaDB reads the password only when it creates the database. Changing it in `.env` later has no effect on an existing volume.

`sphere-layout` and `sphere-telegram-layout` contain the MySQL driver. Set the database in `config.json`:

```json
{
  "database": {
    "type": "mysql",
    "path": "api:change-me@tcp(127.0.0.1:3306)/sphere?charset=utf8mb4&parseTime=true"
  }
}
```

`parseTime=true` is required: without it, the driver returns times as bytes. The application creates its tables at the first start.

Back up the database with:

```shell
docker compose exec -T mariadb sh -c 'mariadb-dump --single-transaction -u"$MARIADB_USER" -p"$MARIADB_PASSWORD" "$MARIADB_DATABASE"' > backup.sql
```

## Loki and Grafana

The templates write JSON logs to `var/log/sphere.log` and rotate them. [Grafana Alloy](https://grafana.com/docs/alloy/latest/) reads that file and sends it to Loki, and Grafana shows it. Alloy replaces Promtail, which has reached its end of life.

`docker-compose.yaml`, with the configuration of all three services:

```yaml
x-logging: &logging
  driver: json-file
  options:
    max-size: "10m"
    max-file: "3"

services:
  loki:
    image: grafana/loki:3.6.24
    command: -config.file=/etc/loki/config.yaml
    restart: always
    configs:
      - source: loki
        target: /etc/loki/config.yaml
    volumes:
      - loki:/loki
    logging: *logging

  alloy:
    image: grafana/alloy:v1.23.0
    command: run --storage.path=/var/lib/alloy/data /etc/alloy/config.alloy
    restart: always
    depends_on: [loki]
    configs:
      - source: alloy
        target: /etc/alloy/config.alloy
    volumes:
      - "${SPHERE_LOG_DIR:?set it in .env}:/logs:ro"
      - alloy:/var/lib/alloy/data
    logging: *logging

  grafana:
    image: grafana/grafana:13.4.1
    restart: always
    depends_on: [loki]
    environment:
      GF_SECURITY_ADMIN_PASSWORD: "${GRAFANA_PASSWORD:?set it in .env}"
    ports:
      - "127.0.0.1:3000:3000"
    configs:
      - source: datasource
        target: /etc/grafana/provisioning/datasources/loki.yaml
    volumes:
      - grafana:/var/lib/grafana
    logging: *logging

configs:
  loki:
    content: |
      auth_enabled: false
      server:
        http_listen_port: 3100
      common:
        path_prefix: /loki
        replication_factor: 1
        ring:
          kvstore:
            store: inmemory
        storage:
          filesystem:
            chunks_directory: /loki/chunks
            rules_directory: /loki/rules
      schema_config:
        configs:
          - from: "2024-01-01"
            store: tsdb
            object_store: filesystem
            schema: v13
            index:
              prefix: index_
              period: 24h
      limits_config:
        retention_period: 720h
      compactor:
        working_directory: /loki/compactor
        retention_enabled: true
        delete_request_store: filesystem
      analytics:
        reporting_enabled: false

  alloy:
    content: |
      loki.source.file "sphere" {
        // Only the current file. A rotated file has a new name, and its lines
        // would be sent a second time.
        targets    = [{ __path__ = "/logs/sphere.log", job = "sphere" }]
        forward_to = [loki.process.sphere.receiver]
      }
      loki.process "sphere" {
        stage.json {
          expressions = { level = "", timestamp = "" }
        }
        stage.labels {
          values = { level = "" }
        }
        stage.timestamp {
          source = "timestamp"
          format = "2006-01-02T15:04:05.000Z0700"
        }
        forward_to = [loki.write.local.receiver]
      }
      loki.write "local" {
        endpoint {
          url = "http://loki:3100/loki/api/v1/push"
        }
      }

  datasource:
    content: |
      apiVersion: 1
      datasources:
        - name: Loki
          type: loki
          access: proxy
          url: http://loki:3100
          isDefault: true

volumes:
  loki:
  alloy:
  grafana:
```

`.env`, with the absolute path of the log directory on the server:

```shell
SPHERE_LOG_DIR=/home/me/sphere/var/log
GRAFANA_PASSWORD=change-me
```

The configuration is in `configs.content`, which needs Docker Compose 2.23.1 or newer.

Grafana listens on the server only. Open a tunnel, then log in at <http://localhost:3000> as `admin`:

```shell
ssh -L 3000:127.0.0.1:3000 my-server
```

In Explore, query the log by level, and by the fields of the JSON:

```text
{job="sphere", level="error"}
{job="sphere"} | json | request_id="..."
```

Only `job` and `level` are labels. Do not make a label of a field with many values, such as `request_id`: Loki keeps a separate stream for each value.

Loki deletes logs after 30 days, set by `retention_period`. For several applications, add a `loki.source.file` block with another `job` and a volume for each.

## Related

- [Logging](/docs/guides/logging) — what the application writes, and how it rotates the file
- [Customizing the Stack](/docs/guides/customizing-stack) — replacing the database or the deployment
