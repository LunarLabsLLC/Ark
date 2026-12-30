import { randomBytes } from "node:crypto";
import { expect } from "@playwright/test";
import { test } from "../server/fixture";
import { button, capture, checkPost, controls, dimensions, heading, post } from "./controls";

for (const [width, height] of dimensions.filter(([w]) => [1440, 834, 390].includes(w))) {
  test.describe(`Storage ${width}px`, () => {
    test.describe.configure({ timeout: capture ? 150000 : 90000 });
    test.use({
      storage: true,
      ignoreHTTPSErrors: true,
      timezoneId: "UTC",
      viewport: { width, height },
      hasTouch: width < 1024,
    });
    test("register MinIO, test, replace a key, inspect history and remove", async ({ page, ark }) => {
      if (!ark.minio) throw new Error("MinIO required");
      const { minio } = ark;
      const { administrator, signIn, click, field, wait, check } = controls(page, width);
      const tab = (name: string) => page.getByRole("tab", { name, exact: true });
      const main = page.locator("main");
      const alert = page.getByRole("alert");
      await page.goto(ark.url);
      await administrator(ark.secret);
      await field("Organization name").fill("Northwind");
      await click("Create organization");
      await wait("No storage yet");
      const org = page.url().split("/").at(-2);
      const list = `${ark.url}/#/o/${org}/storages`;
      await check("overview-empty");
      await page.goto(list);
      await wait("Registered storages");
      await wait("No storage yet");
      await check("storage-empty");
      await click("Removed");
      await wait("No removed storages");
      await click("Removed");
      await click("Add storage");
      await wait("Add storage");
      async function where() {
        await field("Storage name").fill("Nightly archive");
        await field("Address").fill(minio.address);
        await field("Bucket").fill(minio.bucket);
        await field("Prefix (optional)").fill("snapshots/");
      }
      await where();
      await check("where");
      await field("Address").fill("https://name@example.test/");
      await click("Check owner");
      await expect(main).toContainText("without a path or credentials");
      await field("Address").fill(minio.address);
      await click("Check owner");
      await expect(alert).toContainText("This bucket cannot be used.");
      await expect(alert.locator("code")).not.toBeEmpty();
      await expect(main.locator('input[type="password"]')).toHaveCount(0);
      await expect(main.locator(".command")).toHaveCount(3);
      await check("owner-refused");
      ark.operate("record-address", minio.address, "minio");
      ark.operate("record-bucket", "minio", minio.bucket, "northwind");
      ark.operate("record-no-pbs-buckets");
      const checked = page.waitForResponse("**/bucket-check?**");
      await click("Check again");
      const { policies } = await (await checked).json();
      await expect(button(page, "Continue to credentials")).toBeVisible();
      await check("owner-allowed");
      await click("Continue to credentials");
      await wait("Add credentials");
      await check("credentials");
      await page.getByText("Reader policy", { exact: true }).click();
      await expect(page.locator("pre").first()).toContainText("s3:DeleteObjectVersion");
      await check("policies");
      await page.getByText("Reader policy", { exact: true }).click();
      async function fillKey(role: "Reader" | "Maintenance", policy: string) {
        const fields = page.getByRole("group", { name: role, exact: true });
        const key = minio.assume(policy);
        await fields.getByLabel("Access key ID").fill(key.id);
        await fields.getByLabel("Secret access key").fill(key.secret);
        await fields.getByLabel("Session token (optional)").fill(key.token);
      }
      async function keys() {
        await fillKey("Reader", policies.reader);
        await fillKey("Maintenance", policies.maintenance);
      }
      await keys();
      await click("Register storage");
      await expect(main).toContainText("Confirm that both policies deny this.");
      await check("consent-missing");
      await page.locator(".consent").click();
      await expect(main).not.toContainText("Confirm that both policies deny this.");
      ark.sql("UPDATE sessions SET authenticated_at = now() - interval '61 minutes'");
      await click("Register storage");
      await wait("Sign in again");
      await signIn();
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await expect(main.locator('input[type="password"]').first()).toHaveValue("");
      await keys();
      await page.locator('[name="reader.session_token"]').fill("token with spaces");
      await click("Register storage");
      await expect(alert).toContainText("Reader needs a valid session token");
      await expect(main.locator('input[type="password"]')).toHaveCount(6);
      for (const input of await main.locator('input[type="password"]').all())
        await expect(input).toHaveValue("");
      await check("credentials-invalid");
      await keys();
      const registered = page.waitForResponse(
        (response) => response.request().method() === "POST" && response.url().endsWith("/storages"),
      );
      await click("Register storage");
      const result = await registered;
      expect(result.status()).toBe(201);
      const storage = await result.json();
      expect(storage.state).toBe("not_tested");
      expect(storage.last_test).toBeNull();
      const path = `/orgs/${org}/storages/${storage.id}`;
      await wait("Test storage");
      await check("test-start");
      await checkPost(page, `${path}/tests`, () => click("Start test"));
      await expect(heading(page, "Test storage")).toBeFocused();
      await wait("Passed");
      await check("test-passed");
      await click("View summary");
      await wait("Test summary");
      await expect(main).toContainText("Delete marker");
      await expect(main).toContainText("Not tested by Ark");
      await expect(main.locator(".remains code")).toHaveCount(4);
      await check("summary");
      await page.getByRole("link", { name: "Done" }).press("Enter");
      await wait("Nightly archive");
      await expect(page.locator(".remains code")).toHaveCount(4);
      await check("detail");
      await tab("Summary").focus();
      await page.keyboard.press("ArrowRight");
      await expect(button(page, "Replace reader")).toBeVisible();
      await expect(page.locator(".key-record")).toHaveCount(2);
      await expect(page).toHaveURL(`${list}/${storage.id}/credentials`);
      await expect(page).toHaveTitle("Credentials · Northwind · Ark");
      await check("keys");
      await click("Replace reader");
      await expect(heading(page, "Replace reader")).toBeFocused();
      await check("replace");
      await click("Cancel");
      await expect(button(page, "Replace reader")).toBeFocused();
      await click("Replace reader");
      await fillKey("Reader", policies.maintenance);
      await page.locator(".consent").click();
      await checkPost(page, `${path}/credentials`, () => click("Save replacement"), [
        "bypass_denied",
        "identity",
        "key",
      ]);
      await expect(main).toContainText("waiting for a test");
      await expect(tab("Summary")).toBeFocused();
      await page.route(`**/api/v1${path}`, (route) => route.abort(), { times: 1 });
      await click("Test again");
      await expect(button(page, "Test again")).toBeFocused();
      await expect(main).toContainText("A reader must not be able to write.");
      await expect(alert).toHaveCount(0);
      await expect(main).toContainText("Replacement · Test failed");
      await check("failed");
      await tab("Credentials").click();
      await expect(page.locator(".key-record")).toHaveCount(3);
      await expect(page.locator(".key-record").getByText("Current", { exact: true })).toHaveCount(2);
      await check("keys-failed");
      await click("Replace reader");
      await fillKey("Reader", policies.reader);
      await page.locator(".consent").click();
      await click("Save replacement");
      await expect(main).toContainText("waiting for a test");
      await click("Test again");
      await wait("Passed");
      await tab("Credentials").click();
      await expect(main).toContainText("Previous");
      await check("keys-previous");
      await tab("History").click();
      const outcomes = ["Allowed", "Allowed", "Failed", "Allowed", "Allowed", "Allowed"];
      await expect(page.locator(".entry .status")).toHaveText(outcomes);
      await expect(page.locator(".entry").getByText("Requested")).toHaveCount(3);
      await expect(main).toContainText("Delete marker");
      await expect(page).toHaveURL(`${list}/${storage.id}/history`);
      await page.reload();
      await expect(tab("History")).toHaveAttribute("aria-selected", "true");
      await expect(page.locator(".entry .status")).toHaveText(outcomes);
      await check("history");
      await page.goBack();
      await expect(tab("Credentials")).toHaveAttribute("aria-selected", "true");
      await page.goForward();
      await expect(tab("History")).toHaveAttribute("aria-selected", "true");
      await click("Change");
      await field("Name").fill("Offsite archive");
      await check("change");
      await click("Save changes");
      await wait("Offsite archive");
      await tab("Credentials").click();
      ark.sql("UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'viewer')");
      await click("Refresh");
      await expect(tab("Credentials")).toHaveCount(0);
      await expect(tab("Summary")).toHaveAttribute("aria-selected", "true");
      await expect(button(page, "Test again")).toHaveCount(0);
      await tab("History").click();
      await expect(main).toContainText("audit:read");
      await check("read-only");
      await page.goto(`${list}/new`);
      await wait("Page not found");
      ark.sql("UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'project-member')");
      await page.goto(list);
      await page.reload();
      await wait("Page not found");
      ark.sql("UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'owner')");
      await page.reload();
      await page.goto(list);
      const row = page.getByRole("link", { name: /Offsite archive/ });
      await expect(row).toBeVisible();
      await check("registered");
      await page.route("**/storages?**", (route) => route.abort(), { times: 1 });
      await click("Refresh");
      await expect(alert).toContainText("Only previously loaded rows are shown.");
      await expect(row).toBeVisible();
      await check("list-partial");
      await click("Try again");
      await expect(alert).toHaveCount(0);
      await row.press("Enter");
      await wait("Offsite archive");
      await page.goto(list);
      await click("Add storage");
      await where();
      const gateway = "https://gateway.example.test";
      ark.operate("record-address", gateway, "versitygw");
      ark.operate("record-bucket", "versitygw", minio.bucket, "northwind");
      await page.getByText("VersityGW", { exact: true }).click();
      await field("Address").fill(gateway);
      await click("Check owner");
      await click("Continue to credentials");
      await expect(main).toContainText("Principal");
      await check("versitygw");
      await click("Where");
      await page.getByText("MinIO", { exact: true }).click();
      await field("Address").fill(minio.address);
      await click("Check owner");
      await expect(main).toContainText("already uses this bucket");
      await check("bucket-in-use");
      await page.getByRole("link", { name: "Offsite archive" }).click();
      await wait("Offsite archive");
      const offline = minio.address.replace(":9000", ":9001");
      ark.operate("record-address", offline, "minio");
      await click("Change");
      await field("Address").fill(offline);
      await click("Save changes");
      await expect(main).toContainText("No test at this address.");
      await click("Test storage");
      await expect(main).toContainText("Ark could not connect to this address.");
      await expect(main.locator(".request code")).not.toBeEmpty();
      await expect(main.locator(".remains").first()).toContainText("Unknown");
      await check("no-answer");
      if (width === 1440) {
        for (let i = 4; i < 10; i++) {
          await post(page, `${path}/tests`);
          await expect
            .poll(async () => (await (await page.request.get(`${ark.url}/api/v1${path}`)).json()).state)
            .toBe("test_failed");
        }
        await click("Test again");
        await expect(alert).toContainText(/Too many storage tests.*\d{4} at \d\d:\d\d:\d\d\sUTC/);
        await page.reload();
        await wait("Offsite archive");
      }
      ark.operate("record-pbs-bucket", "minio", minio.bucket);
      await click("Refresh");
      await expect(main).toContainText("until the operator decides");
      await expect(button(page, "Test again")).toHaveCount(0);
      await check("stopped");
      await click("Remove");
      await expect(page.getByRole("dialog").locator(".primary, .icon")).toHaveCount(0);
      await check("remove");
      await click("Remove storage");
      await expect(main).toContainText("Ark no longer uses this storage");
      await check("removed");
      await page.goto(list);
      await wait("No storage yet");
      await click("Removed");
      await expect(main).toContainText("Offsite archive");
      await check("removed-list");
    });
  });

  test.describe(`Storage session ${width}px`, () => {
    test.use({ ignoreHTTPSErrors: true, viewport: { width, height }, hasTouch: width < 1024 });
    test("a link opens once, and an ended session keeps the page", async ({ page, ark }) => {
      const { administrator, signIn, click, field, wait, check } = controls(page, width);
      const main = page.locator("main");
      await page.goto(ark.url);
      await administrator(ark.secret);
      await field("Organization name").fill("Northwind");
      await click("Create organization");
      await wait("No storage yet");
      const org = page.url().split("/").at(-2);
      const place = { provider: "minio", address: "https://s3.example.test", bucket: "northwind-archive" };
      ark.operate("record-address", place.address, place.provider);
      ark.operate("record-bucket", place.provider, place.bucket, "northwind");
      ark.operate("record-no-pbs-buckets");
      const key = () => ({
        access_key_id: randomBytes(8).toString("hex"),
        secret_access_key: randomBytes(16).toString("hex"),
        session_token: null,
        expires_at: null,
      });
      await post(page, `/orgs/${org}/storages`, {
        ...place,
        name: "Nightly archive",
        prefix: "",
        region: "us-east-1",
        addressing: "path",
        reader: key(),
        maintenance: key(),
        bypass_denied: true,
      });
      const list = `${ark.url}/#/o/${org}/storages`;
      await page.goto(list);
      const link = page.getByRole("link", { name: /Nightly archive/ });
      for (const open of [() => link.click(), () => link.press("Enter")]) {
        await open();
        await wait("Nightly archive");
        await page.goBack();
        await expect(page).toHaveURL(list);
      }
      const opened = page.context().waitForEvent("page");
      await link.click({ modifiers: ["ControlOrMeta"] });
      await (await opened).close();
      await expect(page).toHaveURL(list);
      await link.click();
      await click("Change");
      await field("Name").fill("Offsite archive");
      await page.context().clearCookies();
      await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
      await wait("Session expired");
      await expect(page.getByRole("alert")).toHaveCount(0);
      await expect(page.locator(".failure")).toHaveCount(0);
      await check("change-expired");
      await signIn();
      await expect(field("Name")).toHaveValue("Offsite archive");
      await click("Save changes");
      await wait("Offsite archive");
      let requests = 0;
      page.on("request", (request) => {
        if (request.method() === "PATCH") requests++;
      });
      await click("Change");
      await click("Save changes");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      expect(requests).toBe(0);
      ark.sql(`INSERT INTO audit_events (organization_id, action, result, actor_type, actor_id, actor_name,
          target_type, target_id, target_name, details, request_id, created_at)
        SELECT s.organization_id, e.action, e.result, e.actor, CASE e.actor WHEN 'user' THEN u.id END,
          CASE e.actor WHEN 'user' THEN u.name ELSE '' END, 'storage', s.id, s.name, e.details::jsonb, 'lost',
          now() - e.age::interval
        FROM storages s CROSS JOIN users u CROSS JOIN (VALUES
          ('storage.test', 'intent', 'user', '{"test":"1","object":"ark-test-1/object"}', '2 hours'),
          ('storage.test_result', 'unknown', 'unknown',
            '{"test":"1","object":"ark-test-1/object","left":[{"kind":"version","id":null}]}', '90 minutes'),
          ('storage.test', 'intent', 'user', '{"test":"2","object":"ark-test-2/object"}', '1 hour')
        ) e (action, result, actor, details, age)`);
      const tab = (name: string) => page.getByRole("tab", { name, exact: true });
      await tab("History").click();
      await expect(page.locator(".entry .status")).toHaveText(["Allowed", "Allowed", "Unknown", "Unknown"]);
      await expect(page.locator(".audit")).toContainText(Array(4).fill("Ada Vale"));
      await expect(main.getByText("Ark does not repeat a test by itself.")).toHaveCount(2);
      await check("history-unknown");
      await page.getByRole("tabpanel", { name: "History" }).evaluate((panel) => {
        panel.animate([{ opacity: 1 }, { opacity: 1 }], 5000);
      });
      await tab("Summary").click();
      ark.sql("UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'viewer')");
      const audit = page.waitForResponse("**/audit-events?**");
      await tab("History").click();
      expect((await audit).status()).toBe(403);
      await expect(main).toContainText("Ask an organization owner for audit:read");
      await expect(button(page, "Change")).toHaveCount(0);
    });
  });
}
