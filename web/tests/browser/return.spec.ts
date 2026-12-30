import { randomBytes } from "node:crypto";
import { expect, type Page } from "@playwright/test";
import { test } from "../server/fixture";
import { button, controls, dimensions, email, post, virtualAuthenticator } from "./controls";

const provider = "https://identity.invalid/authorize";
const token = () => randomBytes(20).toString("hex");

async function leave(page: Page) {
  await page.route("**/api/v1/auth/providers/*/start", (route) =>
    route.fulfill({ json: { address: provider } }),
  );
  await page.route(provider, (route) => route.fulfill({ contentType: "text/html", body: "" }));
  await button(page, "Continue with Northwind ID").click();
  await page.waitForURL(provider);
}

async function expire(page: Page) {
  await page.context().clearCookies();
  await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
  await expect(page.getByRole("heading", { name: "Session expired" })).toBeVisible();
}

async function signInForCallback(page: Page, url: string, password: string) {
  const attempt = await page.request.get(`${url}/api/v1/auth/attempt`);
  const response = await page.request.post(`${url}/api/v1/auth/sign-in`, {
    headers: { Origin: url, "X-Csrf-Token": (await attempt.json()).csrf_token },
    data: { email, password },
  });
  expect(response.ok()).toBe(true);
}

for (const [width, height] of dimensions.filter(([w]) => [1440, 834, 390].includes(w))) {
  test.describe(`Return ${width}px`, () => {
    test.use({ ignoreHTTPSErrors: true, viewport: { width, height }, hasTouch: width < 1024 });
    let ui: ReturnType<typeof controls>;
    let base: string;
    test.beforeEach(async ({ page, ark }) => {
      ui = controls(page, width);
      await page.goto(ark.url);
      await ui.administrator(ark.secret);
      await ui.field("Organization name").fill("Northwind");
      await ui.click("Create organization");
      await ui.wait("Overview");
      base = page.url().replace(/overview$/, "");
      await post(page, "/admin/sign-in-providers", {
        name: "Northwind ID",
        issuer: "https://identity.invalid",
        client_id: "ark",
        client_secret: token(),
      });
      ark.sql("UPDATE identity_providers SET enabled = true");
    });

    test("password sign-in returns to the same editor without resubmitting", async ({ page, ark }) => {
      const { field, click, wait, password, check } = ui;
      const path = `${base}settings/members`;
      await page.goto(path);
      await click("Invite member");
      await field("Email address").fill("taylor@example.test");
      const role = page.getByRole("combobox", { name: "Role", exact: true });
      await role.selectOption({ label: "Viewer" });
      ark.sql("UPDATE sessions SET authenticated_at = now() - interval '61 minutes'");
      await click("Create invitation");
      await wait("Sign in again");
      await field("Password").fill(password);
      await field("Password").press("Enter");
      await expect(page.getByRole("dialog")).toHaveCount(1);
      await expect(page).toHaveURL(path);
      await expect(field("Email address")).toHaveValue("taylor@example.test");
      await expect(role.locator("option:checked")).toHaveText("Viewer");
      await expect(page.locator(".one-time")).toHaveCount(0);
      await check("password-return");
    });

    test("expired sign-in with a passkey keeps an unfinished storage form", async ({ page }) => {
      const { field, click, wait, check } = ui;
      await virtualAuthenticator(page);
      await click("Account");
      await click("Account settings");
      await click("Add passkey");
      await field("Passkey name").fill("Laptop");
      await click("Continue");
      await wait("Recovery codes");
      await click("I have stored it");
      await page.goto(`${base}storages/new`);
      await field("Storage name").fill("Offsite archive");
      await field("Bucket").fill("nightly");
      await expire(page);
      await click("Use a passkey");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await expect(page).toHaveURL(`${base}storages/new`);
      await expect(field("Storage name")).toHaveValue("Offsite archive");
      await expect(field("Bucket")).toHaveValue("nightly");
      await check("passkey-return");
    });

    test("provider return restores the wizard without any key material", async ({ page, ark }) => {
      const { field, click, wait, check } = ui;
      const address = "https://s3.example.test";
      const bucket = "northwind-archive";
      ark.operate("record-address", address, "minio");
      ark.operate("record-bucket", "minio", bucket, "northwind");
      ark.operate("record-no-pbs-buckets");
      await page.goto(`${base}storages/new`);
      await field("Storage name").fill("Offsite archive");
      await field("Address").fill(address);
      await field("Bucket").fill(bucket);
      await field("Prefix (optional)").fill("nightly/");
      await click("Check owner");
      await click("Continue to credentials");
      await wait("Add credentials");
      const marker = token();
      const inputs = page.locator('main input[type="password"]');
      await expect(inputs).toHaveCount(6);
      for (const input of await inputs.all()) await input.fill(marker);
      const end = page.locator('[name="reader.expires_at"]');
      await end.fill("2035-04-12T13:45");
      await page.locator(".consent").click();
      ark.sql("UPDATE sessions SET authenticated_at = now() - interval '61 minutes'");
      await click("Register storage");
      await wait("Sign in again");
      for (const input of await inputs.all()) expect((await input.inputValue()).length).toBe(0);
      await check("provider-prompt");
      await page.addInitScript((secret) => {
        if (location.hostname !== "ark.localhost") return;
        const draft = sessionStorage.getItem("ark.return") ?? "";
        if (draft.includes(secret) || /access_key|session_token|csrf_token/.test(draft))
          sessionStorage.setItem("unsafe", "true");
      }, marker);
      await leave(page);
      await page.goto(ark.url);
      expect(await page.evaluate(() => sessionStorage.getItem("unsafe"))).toBeNull();
      await wait("Add credentials");
      await expect(page).toHaveURL(`${base}storages/new`);
      await expect(inputs).toHaveCount(6);
      for (const input of await inputs.all()) expect((await input.inputValue()).length).toBe(0);
      await expect(button(page, "Register storage")).toBeFocused();
      await expect(end).toHaveValue("2035-04-12T13:45");
      await expect(page.getByRole("checkbox")).toBeChecked();
      await expect(page.locator("main")).toContainText(`${bucket}/nightly/`);
      await check("provider-return");
      await click("Where");
      await expect(field("Storage name")).toHaveValue("Offsite archive");
      await expect(field("Address")).toHaveValue(address);
      expect(await page.evaluate(() => sessionStorage.getItem("ark.return"))).toBeNull();
    });

    test("provider return restores an expired editor only for its original account", async ({
      page,
      ark,
    }) => {
      const { field, click, wait, check, password } = ui;
      const path = `${base}settings/projects`;
      await page.goto(path);
      await click("Create project");
      await field("Name").fill("Field research");
      await field("Short name").fill("field");
      await expire(page);
      await leave(page);
      await signInForCallback(page, ark.url, password);
      await page.goto(ark.url);
      await wait("Projects");
      await expect(page).toHaveURL(path);
      await expect(field("Name")).toHaveValue("Field research");
      await expect(field("Short name")).toHaveValue("field");
      await check("editor-return");
      await page.getByRole("dialog").getByRole("button", { name: "Create project" }).click();
      await expect(page.getByText("Field research", { exact: true })).toBeVisible();
      await click("Create project");
      await field("Name").fill("Private draft");
      await expire(page);
      await leave(page);
      await signInForCallback(page, ark.url, password);
      await page.route("**/api/v1/me", async (route) => {
        const response = await route.fetch();
        await route.fulfill({ response, json: { ...(await response.json()), id: "another-user" } });
      });
      await page.goto(ark.url);
      await wait("Overview");
      await page.goto(path);
      await wait("Projects");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      expect(await page.evaluate(() => sessionStorage.getItem("ark.return"))).toBeNull();
    });

    test("a choice that is no longer offered comes back empty, never as another one", async ({
      page,
      ark,
    }) => {
      const { field, click, wait } = ui;
      const org = base.split("/").at(-2);
      const project = await post(page, `/orgs/${org}/projects`, { slug: "web", name: "Web", description: "" });
      const role = await post(page, `/orgs/${org}/roles`, {
        name: "Helper",
        description: "",
        permissions: ["org:read"],
      });
      const choice = (name: string) => page.locator("form").getByRole("combobox", { name, exact: true });
      const projects = `**/orgs/${org}/projects?**`;
      await page.goto(`${ark.url}/#/account?org=${org}`);
      await click("Create API key");
      await field("Key name").fill("Nightly");
      await choice("Access").selectOption(project.id);
      await page.getByText("View the organization", { exact: true }).click();
      ark.sql("UPDATE sessions SET authenticated_at = now() - interval '61 minutes'");
      await click("Create key");
      await wait("Sign in again");
      await leave(page);
      let release = () => {};
      const held = new Promise<void>((resolve) => {
        release = resolve;
      });
      await page.route(projects, async (route) => {
        await held;
        await route.continue();
      });
      await page.goto(ark.url);
      await expect(field("Key name")).toHaveValue("Nightly");
      await expect(choice("Access")).toHaveValue("");
      release();
      await expect(choice("Access")).toHaveValue(project.id);
      await click("Create key");
      await wait("Sign in again");
      await leave(page);
      ark.sql("DELETE FROM projects");
      await Promise.all([page.waitForResponse(projects), page.goto(ark.url)]);
      await expect(field("Key name")).toHaveValue("Nightly");
      await expect(choice("Access")).toHaveValue("");
      await page.goto(`${base}settings/invitations`);
      await click("Invite member");
      await field("Email address").fill("taylor@example.test");
      await choice("Role").selectOption(role.id);
      await click("Create invitation");
      await wait("Sign in again");
      await leave(page);
      ark.sql("DELETE FROM roles WHERE name = 'Helper'");
      await page.goto(ark.url);
      await expect(field("Email address")).toHaveValue("taylor@example.test");
      await expect(choice("Role")).toHaveValue("");
    });

    test("going back from the provider keeps the entries, and only for the same person", async ({
      page,
      ark,
    }) => {
      const { field, click, wait, password, signIn } = ui;
      const path = `${base}settings/projects`;
      const back = async () => {
        await page.goto(path);
        await click("Create project");
        await field("Name").fill("Field research");
        await expire(page);
        await leave(page);
        await page.goBack();
        await wait("Sign in to Ark");
        await expect(page).toHaveURL(path);
      };
      await back();
      await signIn();
      await expect(field("Name")).toHaveValue("Field research");
      await page.reload();
      await wait("Projects");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      ark.sql(`INSERT INTO users (name, email, password_hash, password_changed_at)
        SELECT 'Morgan Lee', 'morgan@example.test', password_hash, now() FROM users;
        INSERT INTO memberships (organization_id, user_id, role_id)
        SELECT organization_id, (SELECT id FROM users WHERE name = 'Morgan Lee'), role_id FROM memberships`);
      await back();
      await field("Email address").fill("morgan@example.test");
      await field("Password").fill(password);
      await field("Password").press("Enter");
      await wait("Projects");
      await expect(button(page, "Create project")).toBeVisible();
      await expect(page.getByRole("dialog")).toHaveCount(0);
    });

    test("a bookmark opened while signed out survives the provider", async ({ page, ark }) => {
      const { wait, password } = ui;
      const path = `${base}settings/security`;
      await page.context().clearCookies();
      await page.goto(path);
      await page.reload();
      await wait("Sign in to Ark");
      await leave(page);
      await signInForCallback(page, ark.url, password);
      await page.goto(ark.url);
      await wait("Security");
      await expect(page).toHaveURL(path);
    });

    test("filters of the audit log come back applied", async ({ page, ark }) => {
      const { field, click, wait, password } = ui;
      const none = page.getByText("No events for these filters.");
      await page.goto(`${base}activity/audit`);
      await field("Action").fill("nothing.happened");
      await click("Apply filters");
      await expect(none).toBeVisible();
      await expire(page);
      await leave(page);
      await signInForCallback(page, ark.url, password);
      await page.goto(ark.url);
      await wait("Audit log");
      await expect(field("Action")).toHaveValue("nothing.happened");
      await expect(none).toBeVisible();
    });
  });
}
