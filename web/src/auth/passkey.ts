import { api, csrf, payload, Problem } from "../api/client";

export function supportsPasskeys() {
  return (
    window.isSecureContext &&
    typeof PublicKeyCredential !== "undefined" &&
    typeof PublicKeyCredential.parseRequestOptionsFromJSON === "function" &&
    typeof PublicKeyCredential.prototype.toJSON === "function"
  );
}

export async function passkey(token: string | undefined, signal: AbortSignal) {
  const data = payload(
    token
      ? await api.POST("/auth/attempt/passkey/challenge", { headers: csrf(token), signal })
      : await api.POST("/auth/passkey/challenge", { signal }),
  );
  const publicKey = PublicKeyCredential.parseRequestOptionsFromJSON(
    data.options as unknown as PublicKeyCredentialRequestOptionsJSON,
  );
  const credential = await navigator.credentials.get({ publicKey, signal });
  if (!(credential instanceof PublicKeyCredential)) throw new Problem(401, "passkey_refused");
  return api
    .POST("/auth/attempt/passkey", {
      body: { credential: { ...credential.toJSON() } },
      headers: csrf(data.csrf_token),
      signal,
    })
    .then(payload);
}

export async function createPasskey(name: string, headers: ReturnType<typeof csrf>, signal: AbortSignal) {
  const { options } = await api.POST("/me/passkeys/challenge", { headers, signal }).then(payload);
  const publicKey = PublicKeyCredential.parseCreationOptionsFromJSON(
    options as unknown as PublicKeyCredentialCreationOptionsJSON,
  );
  const credential = await navigator.credentials.create({ publicKey, signal }).catch((reason) => {
    if (reason instanceof DOMException && reason.name === "InvalidStateError")
      throw new Problem(409, "passkey_exists");
    return null;
  });
  if (!(credential instanceof PublicKeyCredential)) throw new Problem(400, "passkey_refused");
  return api.POST("/me/passkeys", {
    body: { name, credential: { ...credential.toJSON() } },
    headers,
    signal,
  });
}
