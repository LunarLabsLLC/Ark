import { randomBytes } from "node:crypto";
import { readdirSync, readFileSync } from "node:fs";
import { expect, type Page } from "@playwright/test";
import { TOTP } from "otpauth";
import { paths } from "../../src/shell/pages";
import { refusalReason } from "../../src/ui/Feedback";
import { test } from "../server/fixture";

const capture = process.env.ARK_SCREENS === "1";
const dimensions = capture
  ? [
      [1440, 900],
      [1024, 768],
      [834, 1112],
      [768, 1024],
      [390, 844],
    ]
  : [
      [1440, 900],
      [390, 844],
    ];
const claims = /\b(protected|verified|restore tested|immutable|proven)\b/i;
const email = "ada@example.test";
const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
const heading = (page: Page, name: string) => page.getByRole("heading", { name, exact: true });

async function post(page: Page, path: string, body?: unknown) {
  const response = await page.evaluate(
    async ({ path, body }) => {
      const me = await (await fetch("/api/v1/me")).json();
      const res = await fetch(`/api/v1${path}`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Csrf-Token": me.csrf_token },
        body: JSON.stringify(body),
      });
      if (!res.ok) throw new Error(`${path} returned ${res.status}`);
      return res.json();
    },
    { path, body },
  );
  return response;
}

async function beginPasskey(page: Page, url: string) {
  const challenge = await page.request.post(`${url}/api/v1/auth/passkey/challenge`, {
    headers: { Origin: url },
  });
  expect(challenge.status()).toBe(200);
}

async function checkPost(page: Page, path: string, send: () => Promise<void>, fields?: string[]) {
  const [request] = await Promise.all([page.waitForRequest(`**/api/v1${path}`), send()]);
  expect(request.method()).toBe("POST");
  expect(Boolean(request.headers()["x-csrf-token"])).toBe(true);
  if (fields) expect(Object.keys(request.postDataJSON()).sort()).toEqual(fields);
  else expect(request.postData() === null).toBe(true);
}

function controls(page: Page, width: number) {
  const problems: string[] = [];
  page.on("pageerror", (error) => problems.push(error.message));
  page.on("console", (msg) => {
    if (/content security policy/i.test(msg.text())) problems.push(msg.text());
  });
  const password = randomBytes(24).toString("hex");
  const field = (name: string) => page.getByLabel(name, { exact: true });
  const click = (name: string) => button(page, name).click();
  const wait = (title: string) => expect(heading(page, title)).toBeVisible();
  async function check(name: string) {
    await expect(page.locator("body")).not.toContainText(claims);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    expect(problems).toEqual([]);
    if (!capture) return;
    for (const colorScheme of ["light", "dark"] as const) {
      await page.emulateMedia({ colorScheme });
      await expect(page.locator("html")).toHaveAttribute("data-theme", colorScheme);
      await page.evaluate(() => document.fonts.ready);
      await expect(page.locator("[data-exiting]")).toHaveCount(0);
      const modal = page.locator(".react-aria-Modal");
      if (await modal.count()) {
        await expect(modal).toHaveCSS("opacity", "1");
        await expect(page.locator(".react-aria-ModalOverlay")).toHaveCSS("opacity", "1");
      }
      await page.screenshot({
        path: `.screens/${width}-${name}-${colorScheme}.png`,
        animations: "disabled",
        fullPage: !(await modal.count()),
      });
    }
  }
  async function signOut() {
    await click("Account");
    await click("Sign out");
    await wait("Sign in to Ark");
  }
  async function signIn() {
    await field("Email address").fill(email);
    await field("Password").fill(password);
    await field("Password").press("Enter");
  }
  async function administrator(secret: string) {
    await field("Setup secret").fill(secret);
    await field("Email address").fill(email);
    await field("Name").fill("Ada Vale");
    await field("Password").fill(password);
    await click("Create administrator");
  }
  return { check, administrator, click, field, wait, signIn, signOut, problems };
}

for (const [width, height] of dimensions) {
  test.describe(`${width}px`, () => {
    test.describe.configure({ timeout: capture ? 120000 : 60000 });
    test.use({ ignoreHTTPSErrors: true, viewport: { width, height }, hasTouch: width < 1024 });
    test("setup, session, navigation, web-hostile-names and web-no-claims", async ({ page, ark }) => {
      const { check, administrator, click, field, wait, signIn, signOut, problems } = controls(page, width);
      await page.goto("http://127.0.0.1:18080/");
      await wait("HTTPS required");
      await expect(page.locator("input,form")).toHaveCount(0);
      await check("http");
      let resume = () => {};
      const pause = new Promise<void>((resolve) => {
        resume = resolve;
      });
      await page.route(
        "**/api/v1/auth/config",
        async (route) => {
          await pause;
          await route.continue();
        },
        { times: 1 },
      );
      const response = await page.goto(ark.url);
      await expect(page.getByRole("status", { name: "Loading" })).toBeAttached();
      await check("loading");
      resume();
      expect(response?.headers()["content-security-policy"]).toContain("script-src 'self'; style-src 'self'");
      await wait("Create administrator");
      await check("setup");
      await administrator("wrong");
      await expect(page.getByRole("alert")).toContainText("Ark did not accept");
      await expect(field("Setup secret")).toHaveValue("");
      await expect(field("Password")).toHaveValue("");
      await expect(field("Email address")).toHaveValue(email);
      await expect(field("Name")).toHaveValue("Ada Vale");
      await check("setup-error");
      await administrator(ark.secret);
      await wait("Create organization");
      await check("organization");
      await page.route(
        "**/api/v1/me",
        async (route) => {
          const response = await route.fetch();
          await route.fulfill({ response, json: { ...(await response.json()), instance_admin: false } });
        },
        { times: 1 },
      );
      await page.reload();
      await wait("No organization");
      await check("empty");
      await page.reload();
      await wait("Create organization");
      await field("Organization name").fill("Northwind");
      ark.sql("UPDATE sessions SET authenticated_at = now() - interval '61 minutes'");
      await page.route(
        "**/api/v1/admin/organizations",
        async (route) => {
          const response = await page.request.post(`${ark.url}/api/v1/me/passkeys/challenge`, {
            headers: { Origin: ark.url, "X-Csrf-Token": route.request().headers()["x-csrf-token"] },
          });
          expect(response.status()).toBe(403);
          expect((await response.json()).code).toBe("recent_sign_in_required");
          await route.fulfill({ response });
        },
        { times: 1 },
      );
      await click("Create organization");
      await wait("Sign in again");
      await expect(page.locator(".stage")).toHaveJSProperty("scrollTop", 0);
      await check("recent");
      await post(page, "/auth/passkey/challenge");
      await checkPost(page, "/auth/sign-in", signIn, ["email", "password"]);
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await expect(field("Organization name")).toHaveValue("Northwind");
      await click("Create organization");
      await wait("Overview");
      const first = page.url();
      expect(first).toMatch(/#\/o\/[\da-f-]+\/overview$/);
      await page.reload();
      await wait("Overview");
      await post(page, "/admin/organizations", { name: "Southwind" });
      await click("Refresh");
      await expect(button(page, "Refresh")).not.toHaveAttribute("data-pending", "");
      await page.getByRole("button", { name: /Switch organization/ }).click();
      await expect(page.getByRole("option", { name: "Southwind" })).toBeVisible();
      await check("switcher");
      await page.getByRole("option", { name: "Southwind" }).click();
      await expect(page).not.toHaveURL(first);
      async function visitPages(name: string, capturePages: boolean) {
        for (const title of ["Overview", "Storage", "Activity", "Settings", "Administration"]) {
          if (width < 768) await click("Open navigation");
          if (capturePages && title === "Storage" && width < 768) await check("navigation");
          await page.getByRole("link", { name: title, exact: true }).press("Enter");
          if (width < 768) await expect(page.locator(".drawer")).toHaveCount(0);
          await wait(title);
          await expect(page).toHaveTitle(`${title} · Ark`);
          if (title !== "Administration") await expect(page.locator("main")).toContainText(name);
          if (capturePages) await check(title.toLowerCase());
        }
      }
      await visitPages("Southwind", true);
      await page.keyboard.press("Control+k");
      await expect(page.getByRole("searchbox")).toBeVisible();
      await check("palette");
      await page.getByRole("searchbox").fill("over");
      await page.keyboard.press("Tab");
      await page.keyboard.press("Enter");
      await wait("Overview");
      await page.goto(`${ark.url}/#/o/00000000-0000-0000-0000-000000000000/overview`);
      await wait("Page not found");
      await check("missing");
      await click("Go back");
      await wait("Overview");
      const list = "**/api/v1/orgs?**";
      await page.route(
        list,
        async (route) => {
          const url = new URL(route.request().url());
          if (url.searchParams.has("cursor")) return route.abort();
          url.searchParams.set("limit", "1");
          await route.continue({ url: url.href });
        },
        { times: 2 },
      );
      await click("Refresh");
      await expect(page.getByRole("alert")).toContainText("Only some organizations loaded.");
      await check("partial");
      await click("Try again");
      await expect(page.getByRole("alert")).toHaveCount(0);
      await page.route(list, (route) => route.fulfill({ status: 403, json: { code: "forbidden" } }), {
        times: 1,
      });
      await click("Refresh");
      await expect(page.getByRole("alert")).toContainText("Ask an administrator");
      await check("denied");
      await click("Try again");
      await wait("Overview");
      await click("Account");
      await check("account");
      await page.keyboard.press("Escape");
      await post(page, "/admin/organizations", { name: "<script>bad()</script>\u2028\u202e" });
      await click("Refresh");
      await expect(button(page, "Refresh")).not.toHaveAttribute("data-pending", "");
      await page.getByRole("button", { name: /Switch organization/ }).click();
      await page.getByRole("option", { name: /U\+202E/ }).click();
      const hostile = "<script>bad()</script>[U+2028][U+202E]";
      await expect(page.locator("main")).toContainText(hostile);
      await visitPages(hostile, false);
      await page.getByRole("button", { name: /Switch organization/ }).click();
      await expect(page.getByRole("option", { name: /U\+202E/ })).toContainText(hostile);
      await page.keyboard.press("Escape");
      await page.goto(first);
      await expect(page.locator("main")).toContainText("Northwind");
      await expect(button(page, "Refresh")).not.toHaveAttribute("data-pending", "");
      await page.context().clearCookies();
      await click("Refresh");
      await wait("Session expired");
      await check("expired");
      await signIn();
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await wait("Overview");
      await signOut();
      await check("sign-in");
      await page.goto(`${ark.url}/#/setup`);
      await wait("Already set up");
      await check("closed");
      await page.getByRole("link", { name: "Sign in" }).click();
      await field("Email address").fill(email);
      await field("Password").fill("not-the-password");
      await click("Sign in");
      await expect(page.getByRole("alert")).toContainText("This address and password do not match.");
      await expect(field("Password")).toHaveValue("");
      await check("invalid");
      await signIn();
      await wait("Overview");
      expect(problems).toEqual([]);
    });

    test("sign-in with an existing attempt, validation and provider return", async ({ page, ark }) => {
      const { check, administrator, click, field, wait, signIn, signOut, problems } = controls(page, width);
      await page.goto(ark.url);
      await beginPasskey(page, ark.url);
      await checkPost(page, "/setup", () => administrator(ark.secret), [
        "email",
        "name",
        "password",
        "secret",
      ]);
      await wait("Create organization");
      const org = await post(page, "/admin/organizations", { name: "Northwind" });
      const roles = await page.request.get(`${ark.url}/api/v1/orgs/${org.id}/roles`);
      const viewer = (await roles.json()).data.find((role: { key: string }) => role.key === "viewer");
      await post(page, `/orgs/${org.id}/invitations`, { email: "sam@example.test", role_id: viewer.id });
      const provider = await post(page, "/admin/sign-in-providers", {
        name: "Northwind ID",
        issuer: "https://identity.invalid",
        client_id: "ark",
        client_secret: randomBytes(24).toString("hex"),
      });
      ark.sql("UPDATE identity_providers SET enabled = true");
      await post(page, "/auth/passkey/challenge");
      await page.goto(`${ark.url}/sign-in`);
      const start = "/auth/providers/*/start";
      const startProvider = () => click("Continue with Northwind ID");
      await checkPost(page, start, startProvider, []);
      await expect(page.getByRole("alert")).toContainText("Ark could not connect");
      await page.getByRole("link", { name: "Return to Ark" }).click();
      await wait("Overview");
      await signOut();
      await check("provider");
      await page.route(
        `**/api/v1${start}`,
        (route) => route.fulfill({ status: 409, json: { code: "sign_in_stopped" } }),
        { times: 1 },
      );
      await startProvider();
      await expect(page.getByRole("alert")).toContainText("Ark stopped this sign-in");
      await check("provider-stopped");
      await checkPost(page, start, startProvider, []);
      await expect(page.getByRole("alert")).toContainText("Ark could not connect");
      await check("provider-error");
      ark.sql("UPDATE sign_in_guesses SET guesses = 300, ends_at = now() + interval '24 hours'");
      const starts = [`/auth/providers/${provider.id}/start`, "/auth/passkey/challenge"];
      let requests = 0;
      page.on("request", (request) => {
        if (starts.some((path) => request.url().endsWith(path))) requests++;
      });
      await page.reload();
      await wait("Sign in to Ark");
      expect(requests).toBe(0);
      for (const [path, name, send] of [
        [starts[0], "provider-limit", startProvider],
        [starts[1], "passkey-limit", () => click("Use a passkey")],
      ] as const) {
        const [response] = await Promise.all([page.waitForResponse(`**/api/v1${path}`), send()]);
        expect(response.status()).toBe(429);
        const delay = Number(response.headers()["retry-after"]);
        expect(delay).toBeGreaterThan(86000);
        const date = await page.evaluate(
          (seconds) =>
            new Date(Date.now() + seconds * 1000).toLocaleDateString(undefined, { dateStyle: "medium" }),
          delay,
        );
        const alert = page.getByRole("alert");
        await expect(alert).toContainText(date);
        await expect(alert).toContainText(/at \d{2}:\d{2}:\d{2}\s+\S+/);
        await expect(alert).toContainText("try your password instead");
        await expect(field("Password")).toBeEnabled();
        await check(name);
      }
      expect(requests).toBe(2);
      const invalid = "Ark could not read this request";
      for (const [postData, status, message, name] of [
        [JSON.stringify({ email }), 422, "Enter your password", "missing-password"],
        ['{"email":null,"password":"unused"}', 422, "Enter a valid email address", "null-email"],
        ['{"email":"a","password":"unused","other":true}', 400, invalid, "unknown-field"],
        ['{"email":"a","email":"b","password":"unused"}', 400, invalid, "repeated-field"],
        ['{"Email":"a","password":"unused"}', 400, invalid, "misnamed-field"],
      ] as const) {
        await page.route("**/api/v1/auth/sign-in", (route) => route.continue({ postData }), { times: 1 });
        const response = page.waitForResponse("**/api/v1/auth/sign-in");
        await signIn();
        const result = await response;
        expect(result.status()).toBe(status);
        expect((await result.json()).code).toBe(status === 400 ? "invalid_body" : "validation_failed");
        await expect(page.getByRole("alert")).toContainText(message);
        await expect(field("Password")).toHaveValue("");
        await check(name);
      }
      await checkPost(page, "/auth/sign-in", signIn, ["email", "password"]);
      await wait("Overview");
      expect(requests).toBe(2);
      ark.sql("UPDATE sign_in_guesses SET ends_at = now()");
      await page.goto(`${ark.url}/sign-in`);
      const address = "https://identity.invalid/sign-in";
      await page.route(`**/api/v1${start}`, (route) => route.fulfill({ json: { address } }), { times: 1 });
      await page.route(address, (route) => route.fulfill({ contentType: "text/html", body: "" }));
      await checkPost(page, start, startProvider, []);
      await page.waitForURL(address);
      ark.sql("UPDATE sessions SET expires_at = clock_timestamp()");
      const callback = `${ark.url}/api/v1/auth/providers/${provider.id}/callback`;
      const afterCallback = page.waitForResponse("**/api/v1/auth/attempt");
      await page.goto(callback);
      expect((await (await afterCallback).json()).step).toBe("none");
      await wait("Sign in to Ark");
      await expect(page.getByRole("alert")).toHaveCount(0);
      await expect(page.getByRole("status")).toHaveText("Your session ended. Sign in again.");
      await expect(page.getByRole("link", { name: "Return to Ark" })).toHaveCount(0);
      await check("provider-session-ended");
      await signIn();
      await wait("Overview");
      await signOut();
      await page.goto(`${callback}?error=access_denied`);
      await wait("Sign in to Ark");
      await expect(page.getByRole("alert")).toHaveCount(0);
      await expect(page.getByRole("status")).toHaveCount(0);
      await check("provider-ended");
      await beginPasskey(page, ark.url);
      for (const [reason, message] of [
        ["not_connected", "Ask for an invitation"],
        ["connected_elsewhere", "linked to another Ark account"],
        ["already_connected", "already linked to a different sign-in"],
      ]) {
        ark.sql(`UPDATE sign_in_attempts SET stage = 'refused', reason = '${reason}',
          provider_id = (SELECT id FROM identity_providers)`);
        await page.reload();
        await expect(page.getByRole("alert")).toContainText(message);
        await check(reason);
      }
      ark.sql(`INSERT INTO user_identities (provider_id, subject, user_id, email)
        SELECT p.id, 'taken', u.id, u.email FROM identity_providers p CROSS JOIN users u`);
      async function registration() {
        ark.sql(`UPDATE sign_in_attempts SET stage = 'register', reason = NULL, subject = 'sam',
          provider_id = (SELECT id FROM identity_providers), name = 'Sam', email = 'sam@example.test',
          invitation_hash = (SELECT token_hash FROM invitations), authenticated_at = now()`);
        await page.reload();
        await wait("Create account");
      }
      const register = "/auth/attempt/register";
      const create = () => click("Create account");
      for (const [change, code, message] of [
        ["email = 'ada@example.test'", "email_taken", "An account already uses this email address"],
        ["invitation_hash = ''::bytea", "invitation_invalid", "This invitation no longer works"],
        ["subject = 'taken'", "provider_connected_elsewhere", "linked to another Ark account"],
      ]) {
        await registration();
        ark.sql(`UPDATE sign_in_attempts SET ${change} WHERE stage = 'register'`);
        await field("Name").fill("Sam");
        const [result] = await Promise.all([page.waitForResponse(`**/api/v1${register}`), create()]);
        expect((await result.json()).code).toBe(code);
        await wait("Sign in to Ark");
        await expect(page.getByRole("alert")).toContainText(message);
        await expect(field("Name")).toHaveCount(0);
        await check(code);
        await beginPasskey(page, ark.url);
      }
      await registration();
      await check("provider-register");
      await field("Name").fill(" ");
      await create();
      await expect(page.getByRole("alert")).toContainText("Enter a name");
      await check("registration-invalid");
      await field("Name").fill("Sam");
      await page.route(
        `**/api/v1${register}`,
        (route) =>
          route.fulfill({ status: 429, headers: { "Retry-After": "60" }, json: { code: "rate_limited" } }),
        { times: 1 },
      );
      await create();
      await expect(page.getByRole("alert")).toContainText("Too many attempts");
      await expect(page.getByRole("alert")).not.toContainText("password");
      await expect(field("Name")).toHaveValue("Sam");
      await check("registration-limit");
      await checkPost(page, register, create, ["name"]);
      await wait("Overview");
      await expect(page.locator("main")).toContainText("Viewer");
      expect(problems).toEqual([]);
    });

    test("authenticator, recovery, passkey and theme persistence", async ({ page, ark }) => {
      const { check, administrator, click, field, wait, signIn, signOut, problems } = controls(page, width);
      await page.goto(ark.url);
      await administrator(ark.secret);
      await wait("Create organization");
      await field("Organization name").fill("Northwind");
      await click("Create organization");
      await wait("Overview");
      const setup = await post(page, "/me/authenticator-app");
      const totp = new TOTP({ secret: setup.secret });
      const confirmed = await post(page, "/me/authenticator-app/confirm", {
        code: totp.generate({ timestamp: Date.now() - 30000 }),
      });
      await signOut();
      await signIn();
      await wait("Second step");
      await check("totp");
      await click("Use a recovery code");
      await check("recovery");
      await field("Recovery code").fill(confirmed.recovery_codes[0]);
      await click("Continue");
      await wait("Overview");
      await signOut();
      await signIn();
      await wait("Second step");
      await page.reload();
      await field("Authenticator code").fill("invalid");
      await click("Continue");
      await expect(page.getByRole("alert")).toContainText("This code did not work");
      await expect(field("Authenticator code")).toHaveValue("");
      await check("code-error");
      await field("Authenticator code").fill(totp.generate());
      await click("Continue");
      await wait("Overview");
      const cdp = await page.context().newCDPSession(page);
      await cdp.send("WebAuthn.enable");
      const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", {
        options: {
          protocol: "ctap2",
          transport: "internal",
          hasResidentKey: true,
          hasUserVerification: true,
          isUserVerified: true,
          automaticPresenceSimulation: true,
        },
      });
      const { options } = await post(page, "/me/passkeys/challenge");
      const credential = await page.evaluate(async (value) => {
        const key = await navigator.credentials.create({
          publicKey: PublicKeyCredential.parseCreationOptionsFromJSON(value),
        });
        if (!(key instanceof PublicKeyCredential)) throw new Error("Missing passkey");
        return key.toJSON();
      }, options);
      await post(page, "/me/passkeys", { name: "Work laptop", credential });
      async function refusedPasskey(step: "none" | "second_step", expired = false) {
        await cdp.send("WebAuthn.setResponseOverrideBits", { authenticatorId, isBogusSignature: true });
        const challenge = step === "none" ? "/auth/passkey/challenge" : "/auth/attempt/passkey/challenge";
        const finish = "**/api/v1/auth/attempt/passkey";
        if (expired)
          await page.route(
            finish,
            (route) => {
              ark.sql("UPDATE sign_in_attempts SET expires_at = clock_timestamp()");
              return route.continue();
            },
            { times: 1 },
          );
        const response = page.waitForResponse(finish);
        await checkPost(page, challenge, () => click("Use a passkey"));
        const denial = await response;
        expect(denial.status()).toBe(expired ? 409 : 401);
        expect((await denial.json()).code).toBe(expired ? "sign_in_stopped" : "passkey_refused");
        await expect(page.getByRole("alert")).toContainText(
          expired ? "Ark stopped this sign-in" : "That passkey did not work",
        );
        const attempt = await page.request.get(`${ark.url}/api/v1/auth/attempt`);
        const next = expired ? "none" : step;
        expect((await attempt.json()).step).toBe(next);
        await wait(next === "none" ? "Sign in to Ark" : "Second step");
        await check(expired ? "passkey-expired" : `passkey-refused-${step}`);
        await cdp.send("WebAuthn.setResponseOverrideBits", { authenticatorId, isBogusSignature: false });
      }
      await post(page, "/auth/passkey/challenge");
      await page.goto(`${ark.url}/sign-in`);
      await checkPost(page, "/auth/passkey/challenge", () => click("Use a passkey"));
      await wait("Overview");
      await signOut();
      await beginPasskey(page, ark.url);
      await refusedPasskey("none");
      await click("Use a passkey");
      await wait("Overview");
      await signOut();
      await signIn();
      await wait("Second step");
      await refusedPasskey("second_step", true);
      await signIn();
      await wait("Second step");
      await refusedPasskey("second_step");
      await checkPost(page, "/auth/attempt/passkey/challenge", () => click("Use a passkey"));
      await wait("Overview");
      await click("Account");
      const theme = await page.locator("html").getAttribute("data-theme");
      await click("Switch theme");
      await expect(page.locator("html")).not.toHaveAttribute("data-theme", theme ?? "");
      await page.reload();
      await wait("Overview");
      await expect(page.locator("html")).not.toHaveAttribute("data-theme", theme ?? "");
      expect(problems).toEqual([]);
    });
  });
}

test("provider conflicts and sign-in audit reasons have distinct explanations", () => {
  expect(refusalReason("provider_needed")).toContain("before removing it");
  expect(refusalReason("proof_failed")).toContain("password, code or passkey");
  expect(refusalReason("cancelled")).toContain("Sign-in was cancelled");
  expect(refusalReason("expired")).toContain("sign-in expired");
});

test("Phase 1 web surface and build language", () => {
  expect(paths).toEqual([
    "/",
    "/setup",
    "/sign-in",
    "/o/$org/overview",
    "/o/$org/storages",
    "/o/$org/activity/audit",
    "/o/$org/settings/general",
    "/admin/organizations",
  ]);
  const assets = "../backend/internal/webapp/bundle/dist/assets";
  for (const name of readdirSync(assets).filter((item) => item.endsWith(".js"))) {
    expect(readFileSync(`${assets}/${name}`, "utf8").match(claims)?.[0]).toBeUndefined();
  }
});
