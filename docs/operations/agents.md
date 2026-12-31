# The Linux agent

`ark-agent` gives a machine an identity of its own, reports that the machine is alive, and lists its file systems, databases and container runtimes. **It makes no backup yet.**

**No release of Ark enrolls a machine.** The gate [G3](https://github.com/LunarLabsLLC/Ark/blob/main/docs/security/threat-model.md#g3-agents-and-their-access) is closed, so Ark answers `gate_closed` to every step on this page, from a person and from a machine. The [drill](https://github.com/LunarLabsLLC/Ark/blob/main/tests/agent/run.sh) runs these steps with an approval that exists only in test executables.

## The certificate authority

Ark signs the certificates of the machines itself. The key is a file of the operator. It is not in the database and Ark never shows it.

1. Choose a path that does not exist yet, in a folder that only the user of `ark-server` can open.
2. Make the key:

```sh
ARK_AGENT_CA_KEY_FILE=/etc/ark/agent-ca.pem ark-server make-agent-ca
```

3. **Copy the file to a second place outside this machine,** for example to an encrypted drive in a safe. Keep it apart from the backup of the database and apart from `ARK_SECRET_KEY`.
4. Write the fingerprint that the command prints beside the copy. It says which key this is.

The command never replaces a file.

| What happened | What to do |
| --- | --- |
| The key is lost and there is no copy | Make a new one. **Every machine has to enroll again,** because the old agents do not trust it |
| Somebody else had the key | The same, at once. That person could pretend to be Ark or one of the machines |

## The port for agents

Ark ends TLS on this port itself, because it has to see the certificate of the machine.

| Setting | Meaning |
| --- | --- |
| `ARK_AGENT_ADDR` | Where `ark-server` listens. The default is `127.0.0.1:8443`, which no other machine can reach. In a container it has to be `:8443`, and the port has to be published |
| `ARK_AGENT_URL` | The address that the machines use, for example `https://ark.example.com:8443` |
| `ARK_AGENT_CA_KEY_FILE` | The file from above |

Set the last two together. Without them there is no port for agents, and Ark answers `agents_not_configured`.

**A reverse proxy has to pass this port through without opening it,** as plain TCP. When it opens TLS, no machine can connect. Behind such a proxy every machine has the address of the proxy, and all of them share its limit of 100 requests a second. An idle machine makes two or three requests a minute.

## Install the agent

The agent comes as an archive for Linux on amd64, with a checksum and **without a signature**. Signed packages are [#16](https://github.com/LunarLabsLLC/Ark/issues/16). It needs systemd. Run this as root:

```sh
sha256sum -c ark-agent-linux-amd64.tar.gz.sha256
tar -xzf ark-agent-linux-amd64.tar.gz -C /
systemd-sysusers
systemd-tmpfiles --create ark-agent.conf
systemctl daemon-reload
install -m 644 /usr/share/doc/ark-agent/agent.toml /etc/ark/agent.toml
```

`sha256sum -c /usr/share/doc/ark-agent/SHA256SUMS`, run in `/`, checks the installed files later.

The agent opens every connection itself. No port of the machine has to be open.

## Enroll a machine

You need the right "manage agents" in the project, and a sign-in that is not older than Ark asks for.

1. Create the machine in Ark: `POST /api/v1/orgs/{org}/projects/{project}/agents` with its name.
2. Make its token: `POST …/agents/{agent}/enrollments`. Ark shows it once. It works once, for this one machine and for one hour. A newer token ends it.
3. On the machine, run this as root and paste the token at the prompt. The prompt does not show what you type:

```sh
ark-agent enroll https://ark.example.com:8443
```

4. **Compare.** The machine prints its fingerprint. Send this value to Ark: `POST …/agents/{agent}/confirmation`. Ark never shows the value that it has. So read it on the machine, not in a message that somebody sent you.
5. Start the agent:

```sh
systemctl enable --now ark-engine-agent.socket ark-agent
```

Before step 4 the machine gets no order, and Ark counts only its heartbeat.

**Never write the token into the command.** Every user of the machine can read arguments. The agent refuses such a token, and you need a new one. A script gives it as a file or a descriptor:

```sh
ark-agent enroll https://ark.example.com:8443 --token-file /dev/fd/3 3<token
```

## What the machine allows

`/etc/ark/agent.toml` belongs to root. The agent refuses every order that is not in it and reports the refusal. **Ark shows the file and cannot change it.**

```toml
allowed_orders = ["inventory.scan"]
```

There is one kind of order so far. No order can carry a command. The agent allows nothing and says why when the file is missing (`policy_missing`), when somebody other than root can write it or its folder (`policy_open`), or when it has anything else in it (`policy_invalid`). A change counts from the next order.

## See how a machine is doing

`ark-agent status`, as root, shows the state on the machine itself, also without contact. `journalctl -u ark-agent` has the log.

| State | Meaning |
| --- | --- |
| `connected` | All is well |
| `waits for its confirmation in Ark` | Step 4 is missing |
| `unreachable` | Ark does not answer. The agent keeps its reports and tries again, after a random time of at most two minutes |
| `certificate expired` | The clock of the machine is wrong, or the machine was without contact for too long. The agent goes on trying, so a correct clock is enough. When Ark says it too, the service ends: enroll the machine again |
| `revoked` | Somebody revoked the machine in Ark. Create a new one |
| `stopped, because two holders have used its identity` | See below |
| `unknown to Ark` | The machine has enrolled again since, or the database of Ark is older than the machine. Enroll it again |

With the last three, and when Ark says that the certificate has expired, the service ends with exit code 78, and systemd does not start it again.

**Without contact** the agent keeps up to 1,000 reports or 16 MiB. Each one arrives once and in order when the contact is back. When the limit is reached or the disk is full, the agent takes no order and Ark shows `queue_full` or `disk_full`. When Ark refuses the content of a report, the order ends as failed with `report_refused`, the others go on, and `lost_reports` in the heartbeat counts it. A certificate lasts 30 days and is renewed after 10, so a machine can be away for at least 20 days.

## Two holders

With each request for orders the agent shows a value that it made for this one step. When a value comes that does not fit, somebody else has the identity too, and Ark stops it at once. That is a thief, or **a machine that was cloned or set back to an older snapshot.**

1. Find out which one it was. The audit log has `agent.stop` with the time.
2. Delete `/var/lib/ark-agent` on the clone, not on the original.
3. Enroll the original again, with a new token and a new comparison. It keeps its history.

If you cannot tell, revoke the machine and create a new one.

## When the database of Ark was set back

**Restoring an older database of Ark stops every machine that has asked for orders since that backup.** An idle machine asks about once a minute, so expect all of them. The same happens after a switch to a copy of the database that was behind. Ark cannot tell this from a stolen identity: each machine shows a value that this database does not know.

You see `stopped` for the machines, one `agent.stop` for each in the audit log, and services that ended with exit code 78.

Enroll each of them again, with a new token and a new comparison. This needs root on the machine. It keeps its history as far as the restored database has it.

There is no shorter way yet. Whether Ark gets one is an open decision of the owner, and [G3](https://github.com/LunarLabsLLC/Ark/blob/main/docs/security/threat-model.md#g3-agents-and-their-access) stays closed until it is made.

## Revoke a machine

`POST …/agents/{agent}/revocation`. A request that waits for orders ends at once, open orders are cancelled, and nothing brings this machine back. **Revoke first when a machine is lost or stolen,** and look into it afterwards.

To take the agent off a machine:

```sh
systemctl disable --now ark-agent ark-engine-agent.socket
rm -r /var/lib/ark-agent
```
