import { Link } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { Button } from "react-aria-components";
import { Problem, type Schema } from "../api/client";
import { accountPath } from "../shell/pages";
import { Foreign } from "./Foreign";
import { Icon } from "./Icon";

export const missing = "This does not exist, or you do not have access to it.";
export const stopped = "Ark has stopped every request to this bucket until the operator decides.";
export const addressError = "Enter an HTTPS address without a path or credentials.";

export function refusalReason(reason: Schema["AuditEvent"]["reason"]) {
  switch (reason) {
    case "administrator_stays":
      return "Only an administrator can give up their own rights. Ask them to step down first.";
    case "last_owner":
      return "This organization needs an owner. Make someone else an owner first.";
    case "role_exceeds_your_own":
      return "This role includes a right you do not have. Choose a role within your permissions.";
    case "role_in_use":
      return "This role is still assigned. Move its members, invitations, service accounts and project access first.";
    case "built_in_role":
      return "Built-in roles cannot be changed.";
    case "already_member":
      return "This person already belongs to the organization.";
    case "last_sign_in_method":
      return "This is your only way to sign in. Add another method first.";
    case "password_changed_elsewhere":
      return "Your password changed in another session. Enter the current password.";
    case "passkey_exists":
      return "This passkey is already registered. Choose another passkey.";
    case "setup_stopped":
      return "Setup expired. Close this dialog and start again.";
    case "two_step_off":
      return "Add a passkey or authenticator app first.";
    case "two_step_required":
      return "This organization requires two-step sign-in. Add a passkey or an authenticator app to regain access.";
    case "administrator_without_two_step":
      return "Every administrator must add a passkey or an authenticator app before you can require two-step sign-in.";
    case "provider_exists":
      return "A provider with this issuer already exists.";
    case "provider_already_connected":
      return "This provider is already connected to your account.";
    case "provider_needed":
      return "At least one account depends on this provider. Ask those users to add a password or passkey before removing it.";
    case "proof_failed":
      return "The password, code or passkey was not accepted.";
    case "not_connected":
      return "No account in this Ark belongs to this sign-in. Ask for an invitation.";
    case "connected_elsewhere":
    case "provider_connected_elsewhere":
      return "This provider sign-in is linked to another Ark account. Try a different sign-in.";
    case "already_connected":
      return "Your Ark account is already linked to a different sign-in at this provider.";
    case "cancelled":
      return "Sign-in was cancelled. Try again or choose another method.";
    case "expired":
      return "This sign-in expired before it was completed.";
    case "email_unverified":
      return "Confirm your email address with the provider and try again.";
    case "provider_failed":
    case "connection_failed":
      return "Ark could not connect to the provider. Try again or choose another sign-in method.";
    case "signed_out":
      return "Your session ended. Sign in again.";
    case "email_taken":
      return "An account already uses this email address. Sign in to that account.";
    case "invitation_for_another_email":
      return "Sign in with the invited email address and open this invitation again.";
    case "invitation_invalid":
      return "This invitation no longer works.";
    case "invalid_credentials":
      return "This address and password do not match.";
    case "invalid_code":
      return "This code did not work. Enter a new code.";
    case "passkey_refused":
      return "That passkey did not work. Try again or choose another sign-in method.";
    case "passkeys_unavailable":
      return "No passkey was used. Try again or use another sign-in method.";
    case "setup_refused":
      return "Ark did not accept this setup secret. Check that the server has a setup secret of at least 32 characters in a file or secret store.";
    case "sign_in_stopped":
      return "Ark stopped this sign-in. Start again or choose another method.";
    case "csrf_token_invalid":
      return "Your sign-in has ended. Start again.";
    case "invalid_body":
      return "Ark could not read this request. Reload the page and try again.";
    case "https_required":
      return "Ark answers only over HTTPS.";
    case "bucket_unusable":
      return "This bucket cannot be used. Ask the operator of this Ark.";
    case "bucket_in_use":
      return "Another storage already uses this bucket. Check the bucket again.";
    case "slug_taken":
      return "That short name is already in use. Choose another short name.";
    case "name_taken":
      return "That name is already in use. Choose another name.";
    case "test_running":
      return "A test is running. Wait for it to finish.";
    case "storage_stopped":
      return stopped;
    case "storage_removed":
      return "This storage was removed. Its history is still available.";
    case "credential_missing":
      return "Replace the failed credential before testing again.";
    case "credential_ended":
      return "Replace the expired credential before testing again.";
    case "limit_reached":
      return "The limit is reached. Remove one you no longer need, then try again.";
    case "recent_sign_in_required":
      return "The change was not made. Sign in again and repeat the action.";
  }
}

function explain(error: unknown) {
  if (!(error instanceof Problem)) return "Ark cannot be reached. Check your connection and try again.";
  const reason = refusalReason(error.code);
  if (reason) return reason;
  if (error.status === 422 || error.code === "validation_failed") {
    const field = error.fields?.[0]?.field;
    if (field === "slug")
      return "Use 2–48 lowercase letters, digits or inner hyphens. A short name cannot be a UUID.";
    if (field === "role_id") return "Choose a role that grants access in this scope.";
    if (field === "name") return "Enter a name of 1 to 100 characters without control characters.";
    if (field === "current_password")
      return "Your current password did not match. Enter both passwords again.";
    if (field === "new_password") return "Use at least 12 characters and at most 256 bytes.";
    if (field === "actor" || field === "target") return "Enter the full actor or target ID from an event.";
    if (field === "scopes") return "Select at least one scope this key can use.";
    if (field === "issuer")
      return "Enter the provider’s HTTPS issuer address without credentials or a query.";
    if (field === "client_id" || field === "client_secret")
      return "Check the client ID and enter the client secret again.";
    if (field === "expires_at") return "Choose an end date within the next 366 days.";
    if (field === "password") return "Enter your password and try again.";
    if (field === "email") return "Enter a valid email address.";
    if (field === "code") return refusalReason("invalid_code");
    if (field === "credential") return "The passkey response was incomplete. Try again.";
    if (field === "provider")
      return "Use minio, versitygw or ceph, optionally followed by a hyphen and the operator’s name for this server.";
    if (field === "bucket") return "Use 3–63 lowercase letters, digits, dots or hyphens for the bucket.";
    if (field === "prefix")
      return "Use letters, digits, dots, underscores or hyphens between slashes. End the prefix with /.";
    if (field === "address") return addressError;
    if (field === "region") return "Use up to 50 lowercase letters, digits or hyphens for the region.";
    if (field === "addressing") return "Use path addressing for a bucket with a dot in its name.";
    if (field === "bypass_denied") return "Confirm that both policies deny bypassing a lock.";
    if (field) {
      const [identity, key] = field.split(".");
      const who =
        identity === "reader" ? "Reader" : identity === "maintenance" ? "Maintenance" : "Replacement";
      if (key === "access_key_id")
        return `${who} needs a valid access key ID. Reader and maintenance must use different keys.`;
      if (key === "secret_access_key") return `${who} needs a valid secret access key without spaces.`;
      if (key === "session_token")
        return `${who} needs a valid session token without spaces. Leave it empty for a permanent key.`;
      if (key === "expires_at") return `${who} needs an end date in the future.`;
    }
    return "A required value is missing or invalid. Check your entries and try again.";
  }
  if (error.status === 429) {
    const message =
      error.code === "too_many_storage_tests" ? "Too many storage tests." : "Too many attempts.";
    if (!error.retryAt) return `${message} Try again later.`;
    const date = error.retryAt.toLocaleDateString(undefined, { dateStyle: "medium" });
    const time = error.retryAt
      .toLocaleTimeString(undefined, { timeStyle: "long", hourCycle: "h23" })
      .replaceAll(" ", "\u00a0");
    return `${message} Try again on ${date} at ${time}.`;
  }
  if (error.status === 403) return "You need permission for this. Ask an administrator for access.";
  if (error.status === 404) return missing;
  return "Ark could not complete this request. Try again.";
}

export function Copy({ value, label }: { value: string; label: string }) {
  const [result, setResult] = useState("");
  useEffect(() => {
    if (!result) return;
    const timer = setTimeout(() => setResult(""), 2500);
    return () => clearTimeout(timer);
  }, [result]);
  return (
    <Button
      className="quiet"
      aria-label={`Copy ${label}`}
      onPress={async () => {
        try {
          await navigator.clipboard.writeText(value);
          setResult("Copied");
        } catch {
          setResult("Copy failed");
        }
      }}
    >
      <span aria-live="polite">{result || <Icon name="copy" />}</span>
    </Button>
  );
}

export function SecurityLink({ org }: { org?: string }) {
  return (
    <Link to={accountPath} search={{ org }} hash="security">
      Add a second step
    </Link>
  );
}

export function Failure({
  error,
  retry,
  partial,
  hint,
}: {
  error: unknown;
  retry?: () => void;
  partial?: string;
  hint?: string;
}) {
  const id = error instanceof Problem && error.id;
  return (
    <div role="alert" className={partial ? "failure partial" : "failure"}>
      <Icon
        name={partial ? "caution" : error instanceof Problem && error.status === 403 ? "denied" : "failed"}
      />
      <div>
        {partial && <strong>{partial} </strong>}
        {explain(error)}
        {error instanceof Problem && error.code === "two_step_required" && (
          <>
            {" "}
            <SecurityLink />
          </>
        )}
        {hint && ` ${hint}`}
        {id && (
          <div className="request">
            <code>
              <Foreign value={id} />
            </code>
            <Copy key={id} value={id} label="request ID" />
          </div>
        )}
        {retry && (
          <Button className="secondary" onPress={retry}>
            Try again
          </Button>
        )}
      </div>
    </div>
  );
}

export function Waiting({ retry }: { retry: () => void }) {
  const [slow, setSlow] = useState(false);
  useEffect(() => {
    const timer = setTimeout(() => setSlow(true), 10000);
    return () => clearTimeout(timer);
  }, []);
  return (
    <div className="waiting" role="status" aria-label="Loading">
      <title>Loading · Ark</title>
      {slow && (
        <>
          Still loading{" "}
          <Button className="secondary" onPress={retry}>
            Try again
          </Button>
        </>
      )}
    </div>
  );
}
