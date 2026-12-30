import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { join } from "node:path";

export const compose = ["compose", "-f", "../deploy/compose/docker-compose.test.yml"];

export function startMinio(dir: string) {
  const id = execFileSync(
    "docker",
    [
      ...compose,
      "run",
      "-d",
      "--rm",
      "--no-deps",
      "--entrypoint",
      "sh",
      "minio",
      "-c",
      "until test -f /tmp/start; do sleep 0.1; done; exec minio server --certs-dir /tmp/certs /data",
    ],
    { encoding: "utf8" },
  ).trim();
  const stop = () => execFileSync("docker", ["stop", "-t", "2", id]);
  try {
    const ip = execFileSync(
      "docker",
      ["inspect", "-f", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", id],
      { encoding: "utf8" },
    ).trim();
    const target = `${ip}:9000`;
    const address = `https://${target}`;
    const cert = join(dir, "public.crt");
    const key = join(dir, "private.key");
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
        "/CN=MinIO",
        "-addext",
        `subjectAltName=IP:${ip}`,
      ],
      { stdio: "ignore" },
    );
    execFileSync(
      "docker",
      ["exec", "-i", id, "sh", "-c", "mkdir /tmp/certs && cat > /tmp/certs/private.key"],
      { input: readFileSync(key) },
    );
    execFileSync(
      "docker",
      ["exec", "-i", id, "sh", "-c", "cat > /tmp/certs/public.crt && touch /tmp/start"],
      { input: readFileSync(cert) },
    );
    const options = ["--silent", "--fail", "--cacert", cert, "--noproxy", "*"];
    execFileSync("curl", [
      ...options,
      "--retry",
      "8",
      "--retry-connrefused",
      "--retry-delay",
      "1",
      `${address}/minio/health/ready`,
    ]);
    function send(service: string, method: string, path: string, body: string) {
      const sum = createHash("md5").update(body).digest("base64");
      return execFileSync(
        "curl",
        [
          ...options,
          "--aws-sigv4",
          `aws:amz:us-east-1:${service}`,
          "--user",
          "ark:ark-at-test",
          "-X",
          method,
          "-H",
          `Content-MD5: ${sum}`,
          "--data-binary",
          "@-",
          address + path,
        ],
        { input: body, encoding: "utf8" },
      );
    }
    const bucket = "northwind-archive";
    send("s3", "PUT", `/${bucket}`, "");
    send(
      "s3",
      "PUT",
      `/${bucket}?versioning=`,
      '<VersioningConfiguration xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Status>Enabled</Status></VersioningConfiguration>',
    );
    function assume(policy: string) {
      const xml = send(
        "sts",
        "POST",
        "/",
        new URLSearchParams({
          Action: "AssumeRole",
          Version: "2011-06-15",
          DurationSeconds: "3600",
          Policy: policy,
        }).toString(),
      );
      function tag(name: string) {
        const value = xml.split(`<${name}>`)[1]?.split(`</${name}>`)[0];
        if (!value) throw new Error(`MinIO did not issue ${name}`);
        return value;
      }
      return { id: tag("AccessKeyId"), secret: tag("SecretAccessKey"), token: tag("SessionToken") };
    }
    return { address, bucket, assume, stop, env: { ARK_PRIVATE_TARGETS: target, SSL_CERT_FILE: cert } };
  } catch (error) {
    stop();
    throw error;
  }
}
