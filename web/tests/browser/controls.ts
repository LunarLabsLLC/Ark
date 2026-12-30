import { randomBytes } from "node:crypto";
import { expect, type Page } from "@playwright/test";

export const capture = process.env.ARK_SCREENS === "1";
export const dimensions = capture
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
export const claims = /\b(protected|verified|restore tested|immutable|proven)\b/i;
export const email = "ada@example.test";
export const button = (page: Page, name: string) => page.getByRole("button", { name, exact: true });
export const heading = (page: Page, name: string) => page.getByRole("heading", { name, exact: true });

export async function post(page: Page, path: string, body?: unknown) {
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

export async function checkPost(page: Page, path: string, send: () => Promise<void>, fields?: string[]) {
  const [request] = await Promise.all([page.waitForRequest(`**/api/v1${path}`), send()]);
  expect(request.method()).toBe("POST");
  expect(Boolean(request.headers()["x-csrf-token"])).toBe(true);
  if (fields) expect(Object.keys(request.postDataJSON()).sort()).toEqual(fields);
  else expect(request.postData() === null).toBe(true);
}

export function controls(page: Page, width: number) {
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
      const modal = page.locator(".react-aria-Modal").last();
      if (await modal.count()) {
        await expect(modal).toHaveCSS("opacity", "1");
        await expect(page.locator(".react-aria-ModalOverlay").last()).toHaveCSS("opacity", "1");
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
  return { check, administrator, click, field, wait, signIn, signOut, problems, password };
}

export async function virtualAuthenticator(page: Page) {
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
  return { cdp, authenticatorId };
}
