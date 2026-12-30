import { randomBytes } from "node:crypto";
import { expect, type Page } from "@playwright/test";
import { TOTP } from "otpauth";
import { test } from "../server/fixture";
import { button, capture, controls, dimensions, post, virtualAuthenticator } from "./controls";

function access(page: Page, width: number) {
  const ui = controls(page, width);
  const { click, field, wait } = ui;
  const dialog = page.getByRole("dialog").last();
  const submit = (name: string) => dialog.getByRole("button", { name, exact: true }).click();
  const messages: string[] = [];
  page.on("console", (message) => messages.push(message.text()));
  page.on("request", (request) => messages.push(request.url()));
  async function visit(name: string) {
    if (name === "Account settings") {
      await click("Account");
      await click(name);
      return wait("Settings");
    }
    if (width < 768) await click("Open navigation");
    await page.getByRole("link", { name, exact: true }).press("Enter");
    await wait(name);
  }
  async function section(name: string) {
    if (width < 1024)
      await page
        .getByRole("combobox", { name: /administration$|Organization settings/ })
        .selectOption({ label: name });
    else await page.getByRole("link", { name, exact: true }).press("Enter");
    await wait(name === "Audit log" ? "Instance audit log" : name);
  }
  async function issued(name: string, path: string) {
    const response = page.waitForResponse(
      (res) => res.request().method() === "POST" && res.url().endsWith(path),
    );
    await submit(name);
    expect((await response).headers()["cache-control"]).toContain("no-store");
    if (path.endsWith("/confirm")) await wait("Recovery codes");
    const value = await page.locator(".one-time code").innerText();
    expect(value.length).toBeGreaterThan(12);
    return value;
  }
  async function erased(value: string) {
    await expect(page.locator(".one-time")).toHaveCount(0);
    const values = value.split("\n");
    expect(
      await page.evaluate((values) => {
        const sources = [
          location.href,
          JSON.stringify(localStorage),
          JSON.stringify(sessionStorage),
          document.body.textContent ?? "",
        ];
        return values.some((item) => sources.some((source) => source.includes(item)));
      }, values),
    ).toBe(false);
    expect(messages.some((line) => values.some((item) => line.includes(item)))).toBe(false);
  }
  async function key(screenshot = "key-editor") {
    await click("Create API key");
    await field("Key name").fill("Inventory");
    await page.getByRole("combobox", { name: "Access", exact: true }).selectOption("all");
    await ui.check(screenshot);
    await page.getByText("View the organization", { exact: true }).click();
    const secret = await issued("Create key", "/api-keys");
    await page.keyboard.press("Escape");
    await wait("Close? This cannot be shown again.");
    await submit("Keep open");
    await submit("I have stored it");
    await expect(page.getByText("Inventory", { exact: true })).toBeVisible();
    await erased(secret);
    await click("Revoke key");
    await submit("Revoke key");
    await expect(page.getByText(/^Revoked /)).toBeVisible();
  }
  const focusWindow = () => page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
  return { ...ui, visit, section, submit, issued, erased, key, focusWindow };
}

for (const [width, height] of dimensions.filter(([w]) => [1440, 834, 390].includes(w))) {
  test.describe(`Access ${width}px`, () => {
    test.use({
      ignoreHTTPSErrors: true,
      viewport: { width, height },
      hasTouch: width < 1024,
      timezoneId: "UTC",
    });
    test.describe.configure({ timeout: capture ? 150000 : 90000 });
    let ui: ReturnType<typeof access>;
    test.beforeEach(async ({ page, ark }) => {
      ui = access(page, width);
      const { administrator, field, click, wait } = ui;
      await page.goto(ark.url);
      await administrator(ark.secret);
      await wait("Create organization");
      await field("Organization name").fill("Northwind");
      await click("Create organization");
      await wait("Overview");
    });

    test("general, project access, security and section bookmarks", async ({ page, ark }) => {
      const { visit, section, check, click, field, submit, wait } = ui;
      const base = page.url().replace(/overview$/, "");
      await visit("Settings");
      await expect(page).toHaveURL(`${base}settings/general`);
      await expect(page).toHaveTitle("General · Northwind · Ark");
      await expect(button(page, "Rename organization")).toBeVisible();
      await check("general");
      await click("Rename organization");
      await field("Organization name").fill("Workshop");
      await check("rename-organization");
      await submit("Save name");
      await expect(page).toHaveTitle("General · Workshop · Ark");
      await expect(page.getByRole("button", { name: "Switch organization, Workshop" })).toBeVisible();
      await section("Projects");
      await expect(page).toHaveURL(`${base}settings/projects`);
      await expect(page.getByText(/holds access/)).toBeVisible();
      await check("projects-empty");
      await click("Create project");
      await field("Name").fill("Facilities");
      await field("Description (optional)").fill("Access for the operations team");
      await field("Short name").fill("facilities");
      await check("project-editor");
      await submit("Create project");
      await click("Edit project");
      await field("Name").fill("Operations");
      await submit("Save changes");
      await expect(page.getByText("Operations", { exact: true })).toBeVisible();
      await click("View access");
      await expect(page.getByText(/No roles assigned/)).toBeVisible();
      await click("Grant access");
      await page
        .getByRole("combobox", { name: "Member, team or service account" })
        .selectOption({ label: "Ada Vale · ada@example.test" });
      await page.getByRole("combobox", { name: "Role", exact: true }).selectOption({ label: "Viewer" });
      await expect(page.locator('select[name="role"] option', { hasText: "Owner" })).toHaveCount(0);
      await check("project-grant");
      await submit("Grant access");
      const roster = page.locator(".roster");
      await expect(roster).toContainText("Member · Viewer");
      await check("projects");
      await click("Change role");
      await page.getByRole("combobox", { name: "Role", exact: true }).selectOption({ label: "Operator" });
      await submit("Change role");
      await expect(roster).toContainText("Member · Operator");
      ark.sql("UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'project-member')");
      await page.reload();
      await expect(page.getByText("Operations", { exact: true })).toBeVisible();
      await expect(button(page, "Create project")).toHaveCount(0);
      await expect(button(page, "Edit project")).toHaveCount(0);
      await expect(button(page, "View access")).toHaveCount(0);
      await check("project-only");
      ark.sql("UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'owner')");
      await page.reload();
      await click("View access");
      await click("Remove access");
      await check("project-remove");
      await submit("Remove access");
      await expect(roster).toContainText("No roles assigned");
      await section("Security");
      await expect(page).toHaveURL(`${base}settings/security`);
      await page.reload();
      await expect(page).toHaveTitle("Security · Workshop · Ark");
      await expect(page.getByText("No second step", { exact: true })).toBeVisible();
      await check("security");
      await page.goBack();
      await wait("Projects");
      await expect(page.getByText("Operations", { exact: true })).toBeVisible();
      await page.goto(`${base}administration?section=services`);
      await expect(page).toHaveURL(`${base}settings/service-accounts`);
      await wait("Service accounts");
      await page.goto(`${base}administration?section=users`);
      await expect(page).toHaveURL(`${ark.url}/#/admin/users`);
      await wait("Users");
    });

    test("settings keep previous rows on a failed refresh and close on lost permission", async ({
      page,
      ark,
    }) => {
      const { visit, section, check, click } = ui;
      await visit("Settings");
      await section("Security");
      await expect(page.getByText("No second step", { exact: true })).toBeVisible();
      await page.route("**/members?**", (route) => route.abort(), { times: 1 });
      await click("Refresh");
      await expect(page.getByRole("alert")).toContainText("Only previously loaded rows");
      await check("security-partial");
      await click("Try again");
      await expect(page.getByRole("alert")).toHaveCount(0);
      ark.sql("UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'project-member')");
      await click("Refresh");
      await expect(page.getByRole("alert")).toContainText("permission");
      await expect(page.getByText("No second step", { exact: true })).toHaveCount(0);
      await check("security-denied");
      await section("General");
      await expect(page.locator(".access-row")).toContainText(["Northwind", "Project Member"]);
      await expect(button(page, "Rename organization")).toHaveCount(0);
    });

    test("project rights control editing, grants and confirmed deletion after sign-in", async ({ page, ark }) => {
      const { visit, section, click, submit, check, wait, signIn } = ui;
      const org = page.url().split("/").at(-2);
      const path = `/orgs/${org}`;
      await post(page, `${path}/roles`, {
        name: "Project lead",
        description: "",
        permissions: ["org:read", "project:read", "project:grant", "project:update", "project:delete"],
      });
      const project = await post(page, `${path}/projects`, { slug: "web", name: "Web", description: "" });
      await post(page, `${path}/projects`, { slug: "mail", name: "Mail", description: "" });
      await post(page, `${path}/api-keys`, {
        name: "Web inventory",
        project_id: project.id,
        scopes: ["project:read"],
        expires_at: new Date(Date.now() + 86400000).toISOString(),
      });
      ark.sql(`INSERT INTO project_access (organization_id, project_id, user_id, role_id)
        SELECT p.organization_id, p.id, u.id, r.id FROM projects p CROSS JOIN users u CROSS JOIN roles r
        WHERE p.slug = 'web' AND r.name = 'Project lead';
        UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'operator');
        INSERT INTO users (name, email) VALUES ('Morgan Lee', 'morgan@example.test');
        INSERT INTO memberships (organization_id, user_id, role_id)
        SELECT o.id, u.id, r.id FROM users u CROSS JOIN organizations o CROSS JOIN roles r
        WHERE r.key = 'owner' AND u.name = 'Morgan Lee'`);
      await visit("Settings");
      await section("Projects");
      const mail = page.locator(".team").filter({ hasText: "Mail" });
      await expect(mail).toBeVisible();
      await expect(mail.getByRole("button")).toHaveCount(0);
      await expect(button(page, "Edit project")).toBeVisible();
      await click("View access");
      await expect(button(page, "Change role")).toBeVisible();
      await check("project-rights");
      await click("Delete project");
      const dialog = page.getByRole("dialog");
      await expect(dialog).toContainText("All access to this project ends");
      await expect(dialog).toContainText("API keys limited to it stop working");
      await expect(dialog).toContainText("Project role assignments · 1");
      await expect(dialog).toContainText("Active project keys · 1");
      await check("project-delete");
      await submit("Cancel");
      ark.sql("UPDATE sessions SET authenticated_at = now() - interval '61 minutes'");
      await click("Delete project");
      await submit("Delete project");
      await wait("Sign in again");
      await signIn();
      await expect(dialog).toHaveCount(1);
      await expect(dialog).toContainText("Review the form");
      await submit("Delete project");
      await expect(page.locator(".team")).toHaveCount(1);
      await expect(mail).toBeVisible();
      await page.reload();
      await expect(page.locator(".team")).toHaveCount(1);
    });

    test("two-step policy checks administrators, requires sign-in and links back to security", async ({
      page,
      ark,
    }) => {
      const { visit, section, check, click, submit, wait, field } = ui;
      const base = page.url().replace(/overview$/, "");
      const toggle = page.getByRole("switch", { name: "Require two-step sign-in" });
      const setup = page.getByRole("link", { name: "Add a second step" });
      await visit("Settings");
      await section("Security");
      await expect(toggle).toBeDisabled();
      await expect(page.getByText(/Every administrator/)).toBeVisible();
      await check("security-blocked");
      await setup.click();
      await wait("Sign-in methods");
      await virtualAuthenticator(page);
      await click("Add passkey");
      await field("Passkey name").fill("Laptop");
      await submit("Continue");
      await wait("Recovery codes");
      await submit("I have stored it");
      await expect(button(page, "Remove passkey")).toBeVisible();
      ark.sql(`INSERT INTO users (name, email) VALUES ('Morgan Lee', 'morgan@example.test');
        INSERT INTO memberships (organization_id, user_id, role_id)
        SELECT o.id, u.id, r.id FROM users u CROSS JOIN organizations o CROSS JOIN roles r
        WHERE r.key = 'viewer' AND u.name = 'Morgan Lee'`);
      await page.goto(`${base}settings/security`);
      await expect(toggle).toBeEnabled();
      await toggle.press("Space");
      await expect(page.getByRole("dialog")).toContainText("1 member has no second step");
      await check("security-require");
      ark.sql(`UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'admin')
        WHERE user_id = (SELECT id FROM users WHERE name = 'Morgan Lee')`);
      await submit("Require two-step sign-in");
      await expect(page.getByRole("alert")).toContainText("Every administrator");
      await submit("Cancel");
      await expect(toggle).toBeDisabled();
      await expect(page.locator(".access-row").filter({ hasText: "Morgan Lee" })).toContainText("Administrator");
      ark.sql(`UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'viewer')
        WHERE user_id = (SELECT id FROM users WHERE name = 'Morgan Lee');
        UPDATE sessions SET authenticated_at = now() - interval '61 minutes'`);
      await click("Refresh");
      await expect(toggle).toBeEnabled();
      await toggle.press("Space");
      await submit("Require two-step sign-in");
      await wait("Sign in again");
      await click("Use a passkey");
      await expect(page.getByRole("dialog")).toHaveCount(1);
      await expect(page.getByRole("dialog")).toContainText("Review the form");
      await submit("Require two-step sign-in");
      await expect(toggle).toBeChecked();
      await check("security-required");
      await page.getByText("Require two-step sign-in", { exact: true }).click();
      await submit("Stop requiring");
      await expect(toggle).not.toBeChecked();
      await toggle.press("Space");
      await submit("Require two-step sign-in");
      await expect(toggle).toBeChecked();
      await visit("Account settings");
      await click("Remove passkey");
      await expect(page.getByRole("dialog")).toContainText("last second step");
      await check("last-passkey");
      await submit("Remove passkey");
      await expect(button(page, "Remove passkey")).toHaveCount(0);
      await page.goto(`${base}storages/new`);
      await expect(page.getByText(/This organization requires two-step sign-in/)).toBeVisible();
      await expect(page.getByRole("link", { name: "Storage", exact: true })).toHaveCount(0);
      await check("security-locked");
      await setup.click();
      await wait("Sign-in methods");
      await expect(button(page, "Set up app")).toBeVisible();
      await check("security-enroll");
    });

    test("an invitation opens without persisting its token and grants only the selected role", async ({
      page,
      ark,
    }) => {
      const { visit, section, check, click, field, submit, issued, erased, signOut, wait } = ui;
      const org = page.url().split("/").at(-2);
      await post(page, `/orgs/${org}/roles`, {
        name: "Team creator",
        description: "",
        permissions: ["org:read", "team:manage", "project:create"],
      });
      await visit("Settings");
      await section("Members");
      await click("Invite member");
      await field("Email address").fill("viewer@example.test");
      await page.getByRole("combobox", { name: "Role", exact: true }).selectOption({ label: "Viewer" });
      const link = await issued("Create invitation", "/invitations");
      await submit("I have stored it");
      await signOut();
      await page.evaluate((url) => location.assign(url), link);
      await wait("Join Northwind");
      expect(page.url() === `${ark.url}/invite`).toBe(true);
      await erased(link.split("#")[1]);
      await check("recipient");
      await field("Name").fill("Taylor");
      await field("Password").fill(randomBytes(24).toString("hex"));
      await click("Create account and join");
      await wait("Overview");
      await visit("Settings");
      await section("Members");
      await expect(page.getByText("Taylor (you)", { exact: true })).toBeVisible();
      await expect(button(page, "Invite member")).toHaveCount(0);
      await expect(page.getByRole("link", { name: "Organizations" })).toHaveCount(0);
      await expect(page.locator("option[value=organizations]")).toHaveCount(0);
      await check("read-only");
      await section("Security");
      await wait("Two-step sign-in optional");
      await expect(page.getByRole("switch")).toHaveCount(0);
      await section("Members");
      ark.sql(
        "UPDATE memberships SET role_id = (SELECT id FROM roles WHERE name = 'Team creator') WHERE user_id = (SELECT id FROM users WHERE name = 'Taylor')",
      );
      await page.reload();
      await expect(page.getByRole("alert")).toContainText("permission");
      await section("Teams");
      await expect(button(page, "Create team")).toBeVisible();
      await expect(page.getByText("You do not have permission to list teams.")).toBeVisible();
      await check("create-only");
      await section("Projects");
      await expect(button(page, "Create project")).toBeVisible();
      await expect(page.getByText("You do not have permission to list projects.")).toBeVisible();
      await check("project-create-only");
      await page.evaluate((url) => location.assign(url), link);
      await wait("This invitation no longer works.");
      await check("spent");
      ark.sql(
        "UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'viewer') WHERE user_id = (SELECT id FROM users WHERE name = 'Taylor')",
      );
      await page.getByRole("link", { name: "Return to Ark" }).click();
      await wait("Overview");
      await visit("Settings");
      await section("Members");
      await click("Leave organization");
      await submit("Leave organization");
      await wait("No organization");
    });

    test("an invitation for someone else signs out and a second link replaces the open one", async ({
      page,
      ark,
    }) => {
      const { check, click, field, wait } = ui;
      const org = page.url().split("/").at(-2);
      const roles = await page.request.get(`${ark.url}/api/v1/orgs/${org}/roles`);
      const viewer = (await roles.json()).data.find((role: { key: string }) => role.key === "viewer");
      const { link } = await post(page, `/orgs/${org}/invitations`, {
        email: "viewer@example.test",
        role_id: viewer.id,
      });
      const open = async () => {
        await page.evaluate((url) => location.assign(url), link);
        await wait("Join Northwind");
        expect(page.url() === `${ark.url}/invite`).toBe(true);
      };
      await page.goto(`${ark.url}/invite#spent`);
      await wait("This invitation no longer works.");
      await open();
      await expect(page.getByText("You’re signed in as ada@example.test")).toBeVisible();
      await check("wrong-account");
      await click("Sign out");
      await wait("Sign in to Ark");
      await open();
      await field("Name").fill(" ");
      await field("Password").fill(randomBytes(24).toString("hex"));
      await click("Create account and join");
      await expect(page.getByRole("alert")).toContainText("Enter a name");
      expect((await field("Password").inputValue()).length).toBe(0);
      if (width >= 1024) await expect(field("Password")).toBeFocused();
    });

    test("an expired session clears the open invitation and reports a lost one", async ({ page, ark }) => {
      const { visit, section, click, field, submit, issued, erased, signIn, wait, focusWindow } = ui;
      const expire = async () => {
        ark.sql("UPDATE sessions SET expires_at = clock_timestamp()");
        await focusWindow();
      };
      await visit("Settings");
      await section("Members");
      await click("Invite member");
      await field("Email address").fill("other@example.test");
      await page.getByRole("combobox", { name: "Role", exact: true }).selectOption({ label: "Viewer" });
      const link = await issued("Create invitation", "/invitations");
      await expire();
      await wait("Session expired");
      await erased(link.split("#")[1]);
      await signIn();
      await expect(page.getByText(/secret was cleared for sign-in/)).toBeVisible();
      await erased(link.split("#")[1]);
      await click("Close");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await page.route("**/invitations", async (route) => {
        const response = await route.fetch();
        await expire();
        await wait("Session expired");
        await route.fulfill({ response });
      });
      await click("Invite member");
      await field("Email address").fill("lost@example.test");
      await page.getByRole("combobox", { name: "Role", exact: true }).selectOption({ label: "Viewer" });
      await submit("Create invitation");
      await expect(
        page.getByText(/cleared for sign-in.+ If you lose the link, make a new one/),
      ).toBeVisible();
      await expect(page.locator(".one-time")).toHaveCount(0);
      await signIn();
      await click("Close");
      await section("Invitations");
      const lost = page.locator(".access-row").filter({ hasText: "lost@example.test" });
      await lost.getByRole("button", { name: "Revoke invitation" }).click();
      ark.sql("DELETE FROM invitations WHERE email = 'lost@example.test'");
      await submit("Revoke invitation");
      await expect(page.getByRole("alert")).toContainText("This does not exist");
      await submit("Cancel");
      await expect(lost).toHaveCount(0);
      await expect(page.getByText("other@example.test")).toBeVisible();
    });

    test("administration, membership, invitations, roles, teams and service accounts", async ({
      page,
      ark,
    }) => {
      const { visit, section, check, click, field, submit, issued, erased, key, focusWindow } = ui;
      ark.sql(`INSERT INTO users (name, email) VALUES ('Morgan Lee', 'morgan@example.test'), ('Sam Wu', 'sam@example.test');
        INSERT INTO memberships (organization_id, user_id, role_id)
        SELECT o.id, u.id, r.id FROM users u CROSS JOIN organizations o CROSS JOIN roles r WHERE r.key =
          CASE WHEN u.name = 'Morgan Lee' THEN 'admin' ELSE 'viewer' END AND u.name <> 'Ada Vale'`);
      await visit("Settings");
      await section("Members");
      await expect(page.getByText(/This organization needs an owner/)).toBeVisible();
      const morgan = page.locator(".access-row").filter({ hasText: "Morgan Lee" });
      await expect(morgan).toContainText("Only this person");
      await expect(morgan.getByRole("button", { name: "Remove member" })).toHaveCount(0);
      await check("members");
      const sam = page.locator(".access-row").filter({ hasText: "Sam Wu" });
      await sam.getByRole("button", { name: "Change role" }).click();
      await page.getByRole("combobox", { name: "Role", exact: true }).selectOption({ label: "Operator" });
      await submit("Change role");
      await expect(sam).toContainText("Operator");
      await sam.getByRole("button", { name: "Remove member" }).click();
      ark.sql(
        "UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'admin') WHERE user_id = (SELECT id FROM users WHERE name = 'Sam Wu')",
      );
      await submit("Remove member");
      await expect(page.getByRole("alert")).toContainText(
        "Only an administrator can give up their own rights",
      );
      await submit("Cancel");
      await expect(sam.getByRole("button", { name: "Remove member" })).toHaveCount(0);
      await click("Invite member");
      await field("Email address").fill("casey@example.test");
      await page.getByRole("combobox", { name: "Role", exact: true }).selectOption({ label: "Viewer" });
      await check("invite");
      const link = await issued("Create invitation", "/invitations");
      expect(link.startsWith(`${ark.url}/invite#`)).toBe(true);
      await submit("I have stored it");
      await section("Invitations");
      await expect(page.getByText("casey@example.test")).toBeVisible();
      await erased(link.split("#")[1]);
      await check("invitations");
      await click("Make a new link");
      const fresh = await issued("Create invitation", "/invitations");
      expect(link !== fresh).toBe(true);
      ark.sql("UPDATE invitations SET role_id = (SELECT id FROM roles WHERE key = 'operator')");
      await page.route("**/roles", (route) => route.abort(), { times: 1 });
      await focusWindow();
      await expect(page.getByText("Role options could not be loaded.")).toBeVisible();
      await expect(page.getByText("Operator · Invited by")).toBeVisible();
      expect((await page.locator(".one-time code").innerText()) === fresh).toBe(true);
      await submit("I have stored it");
      await click("Revoke invitation");
      await submit("Revoke invitation");
      await expect(page.getByText("No open invitations.")).toBeVisible();
      await section("Roles");
      await click("Create role");
      await field("Name").fill("Audit reader");
      await expect(page.getByRole("checkbox", { name: "Delete projects" })).toBeEnabled();
      await check("role-editor");
      await page.getByText("Read audit events", { exact: true }).last().click();
      await submit("Create role");
      await expect(page.getByText("Audit reader", { exact: true })).toBeVisible();
      await check("roles");
      await section("Teams");
      await click("Create team");
      await field("Name").fill("Operators");
      await submit("Create team");
      await click("View members");
      await click("Add member");
      await page
        .getByRole("combobox", { name: "Member", exact: true })
        .selectOption({ label: "Sam Wu · sam@example.test" });
      await submit("Add member");
      await expect(page.getByText("Sam Wu", { exact: true })).toBeVisible();
      await check("teams");
      await click("Remove from team");
      await submit("Remove from team");
      await expect(page.getByText(/Nobody belongs/)).toBeVisible();
      await section("Service accounts");
      await click("Create service account");
      await field("Name").fill("Reports");
      await page.getByRole("combobox", { name: "Role", exact: true }).selectOption({ label: "Audit reader" });
      await submit("Create account");
      await key("service-key-editor");
      await check("services");
      await click("Delete account");
      await submit("Delete account");
      await expect(page.getByText("No service accounts.")).toBeVisible();
      await expect(page.getByRole("heading", { name: "Settings", exact: true })).toBeFocused();
      await section("Roles");
      await click("Delete role");
      await submit("Delete role");
      await expect(page.getByText("Audit reader", { exact: true })).toHaveCount(0);
    });

    test("instance organizations, users, system, audit and provider lifecycle", async ({ page, ark }) => {
      const { visit, section, check, click, field, submit, erased } = ui;
      await visit("Administration");
      await section("Organizations");
      await click("Create organization");
      await field("Organization name").fill("Southwind");
      await submit("Create organization");
      await expect(page.getByText("Southwind", { exact: true })).toBeVisible();
      await check("organizations");
      await section("Users");
      await expect(page.getByText("Instance administrator")).toBeVisible();
      await expect(page.locator(".access-row")).toContainText("Organizations (2) · Northwind, Southwind");
      await expect(page.locator(".access-row")).toContainText("Password · No second step");
      await expect(page.locator(".access-row")).toContainText("Last active");
      await check("users");
      ark.sql(`INSERT INTO users (name, email) VALUES ('Morgan Lee', 'morgan@example.test');
        INSERT INTO organizations (slug, name) SELECT 'team-' || i, 'Team ' || i FROM generate_series(1, 101) i;
        INSERT INTO memberships (organization_id, user_id, role_id)
        SELECT o.id, u.id, r.id FROM users u CROSS JOIN organizations o CROSS JOIN roles r
        WHERE r.key = 'owner' AND u.name = 'Morgan Lee' AND o.slug LIKE 'team-%'`);
      await click("Refresh");
      const morgan = page.locator(".access-row").filter({ hasText: "Morgan Lee" });
      await expect(morgan).toContainText("No session activity");
      await morgan.getByText("101 organizations").click();
      await expect(morgan).toContainText("+1 more");
      await section("System");
      await expect(page.getByText("Database", { exact: true })).toBeVisible();
      await expect(page.locator(".access-row").filter({ hasText: "Secret key source" })).toContainText("File");
      await check("system");
      await section("Sign-in providers");
      await click("Add provider");
      await field("Provider name").fill("Northwind ID");
      await field("Issuer URL").fill("https://identity.invalid");
      await field("Client ID").fill("ark");
      await check("provider-editor");
      const secret = randomBytes(24).toString("hex");
      await field("Client secret").fill(secret);
      await submit("Add provider");
      await expect(page.getByText("Disabled", { exact: true })).toBeVisible();
      await expect(page.getByText("Registration by invitation only")).toBeVisible();
      await erased(secret);
      await check("providers");
      await click("Edit provider");
      expect((await field("New client secret (optional)").inputValue()).length).toBe(0);
      await field("Provider name").fill("Staff");
      await submit("Save changes");
      await expect(page.getByText("Staff", { exact: true })).toBeVisible();
      await click("Test connection");
      await submit("Test connection");
      await expect(page.getByRole("alert")).toContainText("Ark could not connect");
      await click("Cancel");
      await click("Enable provider");
      await submit("Enable provider");
      await expect(page.getByText("Enabled", { exact: true })).toBeVisible();
      await click("Remove provider");
      await submit("Remove provider");
      await expect(page.getByText("No sign-in providers.")).toBeVisible();
      await section("Audit log");
      await expect(button(page, "sign_in_provider.create")).toBeVisible();
      await erased(secret);
      await check("instance-audit");
    });

    test("activity filters, details, pagination, retry and lost permission", async ({ page, ark }) => {
      const { visit, check, field, click } = ui;
      const org = page.url().split("/").at(-2);
      const me = await (await page.request.get(`${ark.url}/api/v1/me`)).json();
      await post(page, `/orgs/${org}/teams`, { name: "Operators", description: "" });
      const endpoint = "**/audit-events?**";
      await page.route(
        endpoint,
        async (route) => {
          const url = new URL(route.request().url());
          url.searchParams.set("limit", "1");
          await route.continue({ url: url.href });
        },
        { times: 1 },
      );
      await visit("Activity");
      await expect(button(page, "team.create")).toBeVisible();
      await page.route(endpoint, (route) => route.abort(), { times: 1 });
      await click("Load more");
      await expect(page.getByRole("alert")).toContainText("previously loaded");
      await check("events-partial");
      await click("Try again");
      await expect(button(page, "organization.create")).toBeVisible();
      await check("events");
      await click("team.create");
      await expect(button(page, "Copy Actor ID")).toBeVisible();
      await check("event");
      await page.keyboard.press("Escape");
      await expect(button(page, "team.create")).toBeFocused();
      await field("Actor ID").fill(me.id);
      await field("Action").fill("organization.create");
      await field("Target ID").fill(String(org));
      await page.getByRole("combobox", { name: "Result", exact: true }).selectOption({ label: "Allowed" });
      const response = page.waitForResponse(endpoint);
      await click("Apply filters");
      const url = new URL((await response).url());
      expect(Object.fromEntries(url.searchParams)).toMatchObject({
        actor: me.id,
        target: org,
        result: "done",
        action: "organization.create",
      });
      await expect(button(page, "team.create")).toHaveCount(0);
      await expect(button(page, "organization.create")).toBeVisible();
      await page.getByRole("combobox", { name: "Result", exact: true }).selectOption({ label: "Refused" });
      await click("Apply filters");
      await expect(page.getByText("No events for these filters.")).toBeVisible();
      await check("events-empty");
      await click("Clear");
      await expect(button(page, "team.create")).toBeVisible();
      ark.sql("UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'viewer')");
      await field("Action").fill("team.create");
      await click("Apply filters");
      await expect(page.getByRole("heading", { name: "Page not found" })).toBeVisible();
      await click("Go back");
      if (width < 768) await click("Open navigation");
      await expect(page.getByRole("link", { name: "Activity" })).toHaveCount(0);
    });

    test("a provider that refuses a connection returns to settings with the reason", async ({
      page,
      ark,
    }) => {
      const { check, visit, wait } = ui;
      await post(page, "/admin/sign-in-providers", {
        name: "Northwind ID",
        issuer: "https://identity.invalid",
        client_id: "ark",
        client_secret: randomBytes(24).toString("hex"),
      });
      await post(page, "/auth/passkey/challenge");
      ark.sql(`UPDATE identity_providers SET enabled = true;
        UPDATE sign_in_attempts SET stage = 'refused', connecting = true, reason = 'connected_elsewhere',
          session_id = (SELECT id FROM sessions), provider_id = (SELECT id FROM identity_providers)`);
      await page.goto(`${ark.url}/account`);
      await wait("Settings");
      expect(new URL(page.url()).pathname).toBe("/");
      await expect(page.getByRole("alert")).toContainText("linked to another Ark account");
      await expect(button(page, "Connect")).toBeVisible();
      await check("provider-refused");
      await visit("Overview");
      await visit("Account settings");
      await expect(button(page, "Connect")).toBeVisible();
      await expect(page.getByRole("alert")).toHaveCount(0);
    });

    test("settings, reauthentication, password, sessions, one-time codes and personal keys", async ({
      page,
      ark,
    }) => {
      const { visit, check, click, field, wait, submit, password, signIn, issued, erased, key } = ui;
      ark.sql(`INSERT INTO sessions (token_hash, user_id, authenticated_at, expires_at, browser)
        SELECT decode(repeat('aa', 32), 'hex'), id, now(), now() + interval '1 day',
          '<em>Browser</em>' || chr(8238) || repeat('x', 220) FROM users`);
      await visit("Account settings");
      await expect(button(page, "Sign out everywhere else")).toBeVisible();
      const browser = page.locator("details").filter({ hasText: "<em>Browser</em>[U+202E]" });
      const whole = browser.getByText(`<em>Browser</em>[U+202E]${"x".repeat(220)}`, { exact: true });
      await expect(browser.locator("summary")).toHaveText(`<em>Browser</em>…${"x".repeat(31)}`);
      await expect(browser.locator("em")).toHaveCount(0);
      await expect(whole).toBeHidden();
      await check("account-settings");
      await browser.locator("summary").click();
      await expect(whole).toBeVisible();
      await check("session-browser");
      await click("Sign out everywhere else");
      await submit("Sign out everywhere else");
      await expect(page.getByText("No other sessions.")).toBeVisible();
      await key();
      ark.sql("UPDATE sessions SET authenticated_at = now() - interval '61 minutes'");
      await page.reload();
      const saved: string[] = [];
      page.on("request", (request) => request.method() === "PATCH" && saved.push(request.url()));
      await click("Edit name");
      await submit("Save name");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      expect(saved).toEqual([]);
      await click("Edit name");
      await field("Name").fill("Ada Vale-Moreau");
      await submit("Save name");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await expect(page.getByText("Ada Vale-Moreau", { exact: true }).first()).toBeVisible();
      const next = randomBytes(24).toString("hex");
      await click("Change password");
      await check("password");
      await field("Current password").fill(password);
      await field("New password").fill(next);
      await submit("Save password");
      await wait("Sign in again");
      await signIn();
      await expect(page.getByRole("dialog")).toHaveCount(1);
      for (const name of ["Current password", "New password"])
        expect((await field(name).inputValue()).length).toBe(0);
      await field("Current password").fill(password);
      await field("New password").fill(next);
      await submit("Save password");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await click("Set up app");
      await check("authenticator");
      const secret = await issued("Show setup code", "/authenticator-app");
      await expect
        .poll(() =>
          page
            .locator("canvas")
            .evaluate(
              (canvas: HTMLCanvasElement) => canvas.getContext("2d")?.getImageData(0, 0, 1, 1).data[3],
            ),
        )
        .toBe(255);
      await field("Authenticator code").fill("x");
      await submit("Confirm app");
      await expect(page.getByRole("alert")).toContainText("This code did not work");
      await field("Authenticator code").fill(new TOTP({ secret }).generate());
      const codes = await issued("Confirm app", "/authenticator-app/confirm");
      expect(codes.split("\n").length).toBe(10);
      await submit("I have stored it");
      await erased(secret);
      await erased(codes);
      await expect(page.getByText("10 of 10 left")).toBeVisible();
      await click("Replace codes");
      const replacement = await issued("Replace codes", "/recovery-codes");
      expect(replacement !== codes).toBe(true);
      await submit("I have stored it");
      await erased(replacement);
      await virtualAuthenticator(page);
      await click("Add passkey");
      await field("Passkey name").fill("Work laptop");
      await submit("Continue");
      await expect(page.getByText("Work laptop", { exact: true })).toBeVisible();
      await check("methods");
      await click("Add passkey");
      await field("Passkey name").fill("Again");
      await submit("Continue");
      await expect(page.getByRole("alert")).toContainText("already registered");
      await submit("Cancel");
      await click("Rename");
      await field("Passkey name").fill("Office");
      await submit("Save name");
      await expect(page.locator(".access-row").getByText("Office", { exact: true })).toBeVisible();
      ark.sql("UPDATE organizations SET two_step_required = true");
      await page.reload();
      await click("Remove passkey");
      await expect(page.getByRole("dialog")).not.toContainText("last second step");
      await submit("Remove passkey");
      await expect(button(page, "Remove passkey")).toHaveCount(0);
      await click("Remove app");
      await expect(page.getByRole("dialog")).toContainText("last second step");
      await check("last-app");
      await submit("Remove app");
      await expect(button(page, "Set up app")).toBeVisible();
      await page.reload();
      await wait("Settings");
      await erased(secret);
    });
  });
}
