import { execFileSync, spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { once } from "node:events";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { request } from "node:http";
import { createServer } from "node:https";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { setTimeout as delay } from "node:timers/promises";
import { test as base } from "@playwright/test";
import { compose, startMinio } from "./minio";

type Instance = {
  url: string;
  secret: string;
  sql: (statement: string) => void;
  operate: (...args: string[]) => void;
  minio?: ReturnType<typeof startMinio>;
};

export const test = base.extend<{ ark: Instance; storage: boolean }>({
  storage: false,
  ark: async ({ page, storage }, use) => {
    page.setDefaultTimeout(7000);
    const dir = mkdtempSync(join(tmpdir(), "ark-web-"));
    const db = `web_${randomBytes(8).toString("hex")}`;
    const role = `${db}_app`;
    const sql = (statement: string, database = db) => {
      execFileSync(
        "docker",
        [...compose, "exec", "-T", "postgres", "psql", "-v", "ON_ERROR_STOP=1", "-U", "ark", "-d", database],
        { input: statement },
      );
    };
    const file = (name: string, value: string) => {
      const path = join(dir, name);
      writeFileSync(path, value, { mode: 0o600 });
      return path;
    };
    const key = join(dir, "server.key");
    const cert = join(dir, "server.crt");
    execFileSync(
      "openssl",
      [
        "req",
        "-x509",
        "-newkey",
        "rsa:2048",
        "-nodes",
        "-days",
        "1",
        "-keyout",
        key,
        "-out",
        cert,
        "-subj",
        "/CN=ark.localhost",
      ],
      { stdio: "ignore" },
    );
    const proxy = createServer({ key: readFileSync(key), cert: readFileSync(cert) }, (req, res) => {
      const upstream = request(
        {
          hostname: "127.0.0.1",
          port: 18080,
          path: req.url,
          method: req.method,
          headers: { ...req.headers, "x-forwarded-proto": "https" },
        },
        (answer) => {
          res.writeHead(answer.statusCode ?? 502, answer.headers);
          answer.pipe(res);
        },
      );
      upstream.on("error", () => res.writeHead(502).end());
      req.pipe(upstream);
    });
    const url = "https://ark.localhost:18443";
    const secret = randomBytes(32).toString("hex");
    const minio = storage ? startMinio(dir) : undefined;
    const env = {
      ...minio?.env,
      ARK_PUBLIC_URL: url,
      ARK_DATA_DIR: join(dir, "data"),
      ARK_TRUSTED_PROXIES: "127.0.0.1",
      ARK_HTTP_ADDR: "127.0.0.1:18080",
      ARK_METRICS_ADDR: "127.0.0.1:19090",
      ARK_SECRET_KEY_FILE: file("key", randomBytes(32).toString("hex")),
      ARK_SETUP_SECRET_FILE: file("setup", secret),
      ARK_DATABASE_URL_FILE: file("database", `postgres://${role}:ark@127.0.0.1:15432/${db}?sslmode=disable`),
    };
    const binary = "../bin/ark-server";
    sql(`CREATE DATABASE ${db}; CREATE ROLE ${role} LOGIN PASSWORD 'ark';`, "ark");
    try {
      const operate = (...args: string[]) => {
        execFileSync(binary, args, {
          env: {
            ...env,
            ARK_MIGRATION_DATABASE_URL_FILE: file(
              "migration",
              `postgres://ark:ark@127.0.0.1:15432/${db}?sslmode=disable`,
            ),
          },
        });
      };
      operate("migrate");
      const server = spawn(binary, ["serve"], { env, stdio: ["ignore", "ignore", "inherit"] });
      try {
        proxy.listen(18443, "127.0.0.1");
        await once(proxy, "listening");
        for (let i = 0; i < 100; i++) {
          if (server.exitCode !== null) throw new Error("ark-server stopped");
          const ready = await fetch("http://127.0.0.1:18080/readyz").catch(() => null);
          if (ready?.ok) break;
          await delay(50);
        }
        await use({ url, secret, sql, operate, minio });
      } finally {
        proxy.close();
        proxy.closeAllConnections();
        if (server.exitCode === null) {
          server.kill();
          await once(server, "exit");
        }
      }
    } finally {
      minio?.stop();
      sql(`DROP DATABASE ${db}; DROP ROLE ${role};`, "ark");
      rmSync(dir, { recursive: true, force: true });
    }
  },
});
