import { format, type Values } from "../../i18n";

// The agent traffic section of "Search and agents" (ADR 0085): a catalog of its own, loaded with it.
export const en = {
  "agents.title": "Agent traffic",
  "agents.intro":
    "Some agents sign their requests, so the site can tell who they are. Whatever the policy, an agent never reaches more than any visitor does: a policy only slows an agent down or turns it away.",
  "agents.unchecked":
    "Signatures are not checked: the server has no public address (RUBREL_SITE_URL). Policies by User-Agent still apply.",
  "agents.period": "Period",
  "agents.period.1": "Last day",
  "agents.period.7": "Last 7 days",
  "agents.period.30": "Last 30 days",
  "agents.period.90": "Last 90 days",
  "agents.visits": "Visits",
  "agents.visits.empty": "No visit of an agent in this period.",
  "agents.agent": "Agent",
  "agents.class": "Kind",
  "agents.class.verified": "Verified",
  "agents.class.claimed": "Unverified",
  "agents.class.human": "Visitors",
  "agents.served": "Served",
  "agents.throttled": "Slowed",
  "agents.blocked": "Refused",
  "agents.seen": "Last seen",
  "agents.why": "Why not verified",
  "agents.unnamed": "(no name)",
  "agents.other": "(other agents)",
  "agents.reason.not-checked": "no signature sent",
  "agents.reason.malformed": "malformed signature",
  "agents.reason.unsupported": "unsupported signature",
  "agents.reason.expired": "expired",
  "agents.reason.not-yet-valid": "created in the future",
  "agents.reason.lifetime-too-long": "valid for too long",
  "agents.reason.no-nonce": "no nonce",
  "agents.reason.not-covered": "the address of the site or of the agent is not signed",
  "agents.reason.unknown-key": "key not in its directory",
  "agents.reason.directory-unavailable": "directory not available",
  "agents.reason.bad-signature": "signature does not match",
  "agents.reason.replay": "sent twice",
  "agents.rules": "Policies",
  "agents.rules.help":
    "Verified agents are matched by the origin of their key directory. A User-Agent token only restricts: it applies to anyone who claims the name, since a claim proves nothing.",
  "agents.rules.empty": "No policy yet. Verified agents have the default policy.",
  "agents.name": "Name",
  "agents.matches": "Matches",
  "agents.policy": "Policy",
  "agents.policy.allow": "Allow",
  "agents.policy.limit": "Limit",
  "agents.policy.block": "Block",
  "agents.policy.limit.rate": "Limit, {n} a minute",
  "agents.actions": "Actions",
  "agents.add": "Add a policy",
  "agents.edit": "Edit policy",
  "agents.change": "Edit",
  "agents.change.label": "Edit the policy of {name}",
  "agents.delete": "Delete",
  "agents.delete.label": "Delete the policy of {name}",
  "agents.delete.confirm": "Delete the policy of {name}?",
  "agents.set": "Set a policy",
  "agents.set.label": "Set a policy for {name}",
  "agents.field.name": "Name",
  "agents.field.origin": "Directory origin",
  "agents.field.origin.help":
    "The https address that publishes the agent's keys, such as https://bot.example.",
  "agents.field.token": "User-Agent token",
  "agents.field.token.help":
    "The name in its User-Agent, such as GPTBot. A block is also written in robots.txt under this name.",
  "agents.field.policy": "Policy",
  "agents.field.rate": "Requests a minute",
  "agents.save": "Save policy",
  "agents.cancel": "Cancel",
  "agents.defaults": "Defaults",
  "agents.defaults.policy": "Verified agents without a policy",
  "agents.defaults.rate": "Requests a minute, when limited",
  "agents.defaults.retention": "Keep the visits for (days)",
  "agents.defaults.retention.help": "Only counts are kept: no address, no User-Agent, no page.",
  "agents.defaults.save": "Save defaults",
  "agents.defaults.saved": "Defaults saved.",
};

export type AgentKey = keyof typeof en;

export const m = (key: AgentKey, values?: Values) => format(en[key], values);

// The reasons come from the server: one it does not know here shows as it is.
export const reason = (code: string) =>
  `agents.reason.${code}` in en ? m(`agents.reason.${code}` as AgentKey) : code;
